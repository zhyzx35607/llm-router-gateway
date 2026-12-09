package gateway

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/gateway/key_usage"
)

func TestLoadConfigMigratesCustomLegacyKeyUsagePathIdempotently(t *testing.T) {
	dir := t.TempDir()
	legacyPath := filepath.Join(dir, "legacy-requests.jsonl")
	legacy, err := key_usage.Open(legacyPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, request := range []key_usage.Request{
		{ID: "shared-request", CreatedAt: time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC), APIKey: "alpha-test-key", Model: "alpha", StatusCode: 200},
		{ID: "legacy-only", CreatedAt: time.Date(2026, 12, 8, 11, 0, 0, 0, time.UTC), APIKey: "beta-test-key", Model: "alpha", StatusCode: 200},
	} {
		if err := legacy.Record(request); err != nil {
			t.Fatal(err)
		}
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}

	configPath := filepath.Join(dir, "gateway.yaml")
	configText := fmt.Sprintf(`server:
  address: ":0"
providers:
  - name: test
    base_url: http://127.0.0.1:1/v1
    api_key: provider-test-key
    models:
      - alias: alpha
        model: upstream-alpha
usage_costs: usage-data.json
key_usage: %q
`, legacyPath)
	if err := os.WriteFile(configPath, []byte(configText), 0o600); err != nil {
		t.Fatal(err)
	}

	keyID := key_usage.IDFromKey("alpha-test-key")
	for attempt := 0; attempt < 2; attempt++ {
		config, err := LoadConfig(configPath)
		if err != nil {
			t.Fatal(err)
		}
		byKey, err := config.UsageCostsStore.KeyUsage(keyID, "2026-12-08", "2026-12-08")
		if err != nil || byKey.Requests != 1 || len(byKey.Records) != 1 || byKey.Records[0].ID != "shared-request" {
			_ = config.UsageCostsStore.Close()
			t.Fatalf("legacy key request should survive migration once: result=%+v err=%v", byKey, err)
		}
		all, err := config.UsageCostsStore.KeyUsage("", "2026-12-08", "2026-12-08")
		if err != nil || all.Requests != 2 || len(all.Records) != 2 {
			_ = config.UsageCostsStore.Close()
			t.Fatalf("configured custom legacy path should import each request once: result=%+v err=%v", all, err)
		}
		if err := config.UsageCostsStore.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
