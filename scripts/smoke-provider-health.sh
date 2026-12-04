#!/usr/bin/env bash
set -euo pipefail

workspace_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$workspace_root"

tmpdir="$(mktemp -d "$workspace_root/.provider-health.XXXXXX")"
provider_pid=
gateway_pid=
cleanup() {
  for process_id in "$gateway_pid" "$provider_pid"; do
    if [[ -n "$process_id" ]]; then
      kill "$process_id" 2>/dev/null || true
    fi
  done
  for process_id in "$gateway_pid" "$provider_pid"; do
    if [[ -n "$process_id" ]]; then
      wait "$process_id" 2>/dev/null || true
    fi
  done
  rm -rf "$tmpdir"
}
trap cleanup EXIT

go build -o "$tmpdir/gateway" ./cmd/llm-router
python3 scripts/demo_provider.py --name public --port 9011 --latency-ms 40 &
provider_pid=$!
"$tmpdir/gateway" --config examples/config.json &
gateway_pid=$!

ready=0
for _ in $(seq 1 80); do
  if curl --silent --fail http://127.0.0.1:9011/v1/models >/dev/null && \
    curl --silent --fail http://127.0.0.1:8080/ >/dev/null; then
    ready=1
    break
  fi
  sleep 0.1
done
if [[ "$ready" != 1 ]]; then
  echo "Demo provider or gateway did not start" >&2
  exit 1
fi

echo '$ go run ./cmd/gateway providers check --config examples/config.json'
go run ./cmd/gateway providers check --config examples/config.json | tee "$tmpdir/cli.txt"
python3 - "$tmpdir/cli.txt" <<'PY'
from pathlib import Path
import sys

output = Path(sys.argv[1]).read_text()
for expected in ("public-demo: healthy", "budget (demo-budget-model): healthy", "— text", "vision-tools (demo-vision-tools-model): healthy", "text, vision, tools"):
    assert expected in output, f"CLI output did not include {expected!r}:\n{output}"
PY

curl --fail --silent --show-error http://127.0.0.1:8080/ > "$tmpdir/dashboard.html"
curl --fail --silent --show-error http://127.0.0.1:8080/dashboard.js > "$tmpdir/dashboard.js"
python3 - "$tmpdir/dashboard.html" "$tmpdir/dashboard.js" <<'PY'
from pathlib import Path
import sys

html, script = (Path(path).read_text() for path in sys.argv[1:])
for expected in ('Provider health', 'data-value="healthy"', 'data-value="degraded"', 'data-value="unavailable"', 'data-value="text"', 'data-value="vision"', 'data-value="tools"', 'id="refresh-provider-health"'):
    assert expected in html, f"Dashboard is missing {expected!r}"
assert "YOUR_API_KEY" not in script, "Copy request still contains an unusable API key placeholder"
assert "/v1/chat/completions" in script, "Dashboard copy request has no chat completions endpoint"
PY

node - "$tmpdir/dashboard.js" "$tmpdir/copied-request.sh" <<'JS'
const fs = require('node:fs');
const vm = require('node:vm');
const [sourcePath, outputPath] = process.argv.slice(2);
const source = fs.readFileSync(sourcePath, 'utf8');
const start = source.indexOf('function requestExample(model) {');
const end = source.indexOf('\nasync function copyHealthRequest', start);
if (start < 0 || end < 0) throw new Error('Dashboard request-copy function was not found');
const context = { window: { location: { origin: 'http://127.0.0.1:8080' } } };
vm.runInNewContext(source.slice(start, end), context);
fs.writeFileSync(outputPath, `${context.requestExample({ alias: 'budget' })}\n`, { mode: 0o700 });
const filtersStart = source.indexOf('function healthStatus(value) {');
const filtersEnd = source.indexOf('\nfunction requestExample(model) {', filtersStart);
if (filtersStart < 0 || filtersEnd < 0) throw new Error('Dashboard model filters were not found');
const filters = { healthFilters: { status: 'healthy', capability: 'vision' } };
vm.runInNewContext(source.slice(filtersStart, filtersEnd), filters);
const models = [
  { alias: 'vision', status: 'healthy', capabilities: { text: true, vision: true } },
  { alias: 'text', status: 'healthy', capabilities: { text: true } },
  { alias: 'missing', status: 'unavailable', capabilities: { vision: true, tools: true } },
  { alias: 'slow-tools', status: 'degraded', capabilities: { tools: true } },
];
let visible = filters.filteredHealthModels({ models }).map((model) => model.alias);
if (visible.join() !== 'vision') throw new Error(`Healthy vision filter returned ${visible}`);
filters.healthFilters = { status: 'unavailable', capability: 'all' };
visible = filters.filteredHealthModels({ models }).map((model) => model.alias);
if (visible.join() !== 'missing') throw new Error(`Unavailable status filter returned ${visible}`);
filters.healthFilters = { status: 'degraded', capability: 'tools' };
visible = filters.filteredHealthModels({ models }).map((model) => model.alias);
if (visible.join() !== 'slow-tools') throw new Error(`Degraded tools filter returned ${visible}`);
JS

curl --fail --silent --show-error http://127.0.0.1:8080/dashboard/api/provider-health > "$tmpdir/health-before.json"
curl --fail --silent --show-error -X POST http://127.0.0.1:8080/dashboard/api/provider-health/check > "$tmpdir/health-refresh.json"
curl --fail --silent --show-error http://127.0.0.1:8080/dashboard/api/provider-health > "$tmpdir/health-after.json"
python3 - "$tmpdir/health-before.json" "$tmpdir/health-refresh.json" "$tmpdir/health-after.json" <<'PY'
import json
from pathlib import Path
import sys

before, refreshed, after = (json.loads(Path(path).read_text()) for path in sys.argv[1:])
assert refreshed["checked_at"] and after["checked_at"] == refreshed["checked_at"]
assert before["checked_at"] != refreshed["checked_at"], "Refresh did not update the board check timestamp"
provider = after["providers"][0]
assert provider["name"] == "public-demo" and provider["status"] == "healthy"
models = {model["alias"]: model for model in provider["models"]}
assert models["budget"]["status"] == "healthy" and models["budget"]["capabilities"]["text"]
assert models["vision-tools"]["capabilities"]["vision"] and models["vision-tools"]["capabilities"]["tools"]
print("Dashboard health API returned refreshed provider/model status and capabilities")
PY

bash "$tmpdir/copied-request.sh" > "$tmpdir/chat.json"
python3 - "$tmpdir/chat.json" <<'PY'
import json
from pathlib import Path
import sys

response = json.loads(Path(sys.argv[1]).read_text())
content = response["choices"][0]["message"]["content"]
assert content == "public served demo-budget-model", content
print("Copied OpenAI-compatible request succeeded through the gateway")
PY
