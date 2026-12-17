package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zhyzx35607/llm-router-gateway/gateway/route_journey"
	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
)

func TestRunModelHealthReportsInclusiveDateRangeAndLatencyMetrics(t *testing.T) {
	directory := t.TempDir()
	configPath := writeModelHealthConfig(t, directory)
	store, err := usage_costs.Open(filepath.Join(directory, "usage-costs.json"))
	if err != nil {
		t.Fatalf("open usage store: %v", err)
	}
	for _, record := range []usage_costs.Record{
		{
			ID: "first", CreatedAt: "2026-12-15T00:00:00Z", Model: "alias",
			Attempts: []route_journey.Attempt{
				{Model: "alias", UpstreamModel: "upstream-a", Provider: "alpha", Outcome: "completed", StatusCode: 200, LatencyMS: 10},
			},
		},
		{
			ID: "middle", CreatedAt: "2026-12-16T12:00:00Z", Model: "alias",
			Attempts: []route_journey.Attempt{
				{Model: "alias", UpstreamModel: "upstream-a", Provider: "alpha", Outcome: "failed", StatusCode: 502, LatencyMS: 20},
			},
		},
		{
			ID: "last", CreatedAt: "2026-12-16T23:59:59Z", Model: "alias",
			Attempts: []route_journey.Attempt{
				{Model: "alias", UpstreamModel: "upstream-a", Provider: "alpha", Outcome: "completed", StatusCode: 200, LatencyMS: 90},
			},
		},
		{
			ID: "outside", CreatedAt: "2026-12-17T00:00:00Z", Model: "alias",
			Attempts: []route_journey.Attempt{
				{Model: "alias", UpstreamModel: "outside-model", Provider: "outside", Outcome: "completed", StatusCode: 200, LatencyMS: 5},
			},
		},
	} {
		if err := store.Append(record); err != nil {
			t.Fatalf("append usage record %q: %v", record.ID, err)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close usage store: %v", err)
	}

	var output bytes.Buffer
	if err := runModelHealth([]string{"--config", configPath, "--from", "2026-12-15", "--to", "2026-12-16"}, &output); err != nil {
		t.Fatalf("runModelHealth() error = %v; output: %s", err, output.String())
	}
	normalized := strings.Join(strings.Fields(output.String()), " ")
	for _, expected := range []string{
		"统计范围（UTC，含首尾日期）：2026-12-15 至 2026-12-16",
		"服务商 上游模型 请求次数 成功率 平均延迟（毫秒） 中位延迟（毫秒）",
		"alpha upstream-a 3 66.67% 40.00 20.00",
	} {
		if !strings.Contains(normalized, expected) {
			t.Errorf("model health output does not contain %q: %s", expected, output.String())
		}
	}
	if strings.Contains(output.String(), "outside-model") {
		t.Errorf("model health output includes an out-of-range attempt: %s", output.String())
	}
}

func TestRunModelHealthPrintsExplicitNoRecordStatusAndHelp(t *testing.T) {
	configPath := writeModelHealthConfig(t, t.TempDir())
	var output bytes.Buffer
	if err := runModelHealth([]string{"--config", configPath, "--from", "2026-12-15", "--to", "2026-12-16"}, &output); err != nil {
		t.Fatalf("runModelHealth() on empty range error = %v; output: %s", err, output.String())
	}
	if !strings.Contains(output.String(), "所选日期范围内没有模型健康记录。") {
		t.Errorf("empty range has no explicit status: %s", output.String())
	}

	output.Reset()
	if err := runModelHealth([]string{"--help"}, &output); err != nil {
		t.Fatalf("runModelHealth(--help) error = %v", err)
	}
	for _, expected := range []string{"用法：llm-router model-health", "中位延迟", "UTC", "网关 YAML 配置文件"} {
		if !strings.Contains(output.String(), expected) {
			t.Errorf("help output does not contain %q: %s", expected, output.String())
		}
	}
}

func TestRunModelHealthValidatesArguments(t *testing.T) {
	var output bytes.Buffer
	if err := runModelHealth(nil, &output); err == nil || !strings.Contains(err.Error(), "需要 --config") {
		t.Errorf("missing config error = %v", err)
	}
	configPath := writeModelHealthConfig(t, t.TempDir())
	if err := runModelHealth([]string{"--config", configPath, "--from", "2026-12-17", "--to", "2026-12-16"}, &output); err == nil || !strings.Contains(err.Error(), "日期范围无效") {
		t.Errorf("invalid date range error = %v", err)
	}
	if err := runModelHealth([]string{"--config", configPath, "extra"}, &output); err == nil || !strings.Contains(err.Error(), "不接受位置参数") {
		t.Errorf("positional argument error = %v", err)
	}
}

func writeModelHealthConfig(t *testing.T, directory string) string {
	t.Helper()
	path := filepath.Join(directory, "gateway.yaml")
	config := `providers:
  - name: alpha
    base_url: http://127.0.0.1:1/v1
    models:
      - alias: chat-alias
        model: upstream-a
usage_costs: usage-costs.json
`
	if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}
