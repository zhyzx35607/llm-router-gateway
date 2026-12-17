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

func TestRunUsageReportReadsPersistedAttemptsAndFiltersDates(t *testing.T) {
	directory := t.TempDir()
	configPath := writeUsageReportConfig(t, directory)
	store, err := usage_costs.Open(filepath.Join(directory, "usage-costs.json"))
	if err != nil {
		t.Fatalf("open usage store: %v", err)
	}
	for _, record := range []usage_costs.Record{
		{
			ID: "fallback-request", CreatedAt: "2026-12-15T08:00:00Z", Model: "chat-alias",
			Attempts: []route_journey.Attempt{
				{Model: "chat-alias", Provider: "alpha", UpstreamModel: "upstream-a", Outcome: "failed", StatusCode: 502, LatencyMS: 20},
				{Model: "chat-alias", Provider: "beta", UpstreamModel: "upstream-b", Outcome: "completed", StatusCode: 200, LatencyMS: 40},
			},
		},
		{
			ID: "second-beta", CreatedAt: "2026-12-16T08:00:00Z", Model: "chat-alias",
			Attempts: []route_journey.Attempt{
				{Model: "chat-alias", Provider: "beta", UpstreamModel: "upstream-b", Outcome: "completed", StatusCode: 200, LatencyMS: 60},
			},
		},
		{
			ID: "outside-range", CreatedAt: "2026-12-14T08:00:00Z", Model: "chat-alias",
			Attempts: []route_journey.Attempt{
				{Model: "chat-alias", Provider: "outside", UpstreamModel: "outside-model", Outcome: "completed", StatusCode: 200, LatencyMS: 10},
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
	if err := runUsageReport([]string{"--config", configPath, "--from", "2026-12-15", "--to", "2026-12-16"}, &output); err != nil {
		t.Fatalf("runUsageReport() error = %v; output: %s", err, output.String())
	}
	text := output.String()
	normalized := strings.Join(strings.Fields(text), " ")
	for _, expected := range []string{
		"统计范围（UTC，含首尾日期）：2026-12-15 至 2026-12-16",
		"alpha  upstream-a  1  0.00%  20.00",
		"beta  upstream-b  2  100.00%  50.00",
	} {
		if !strings.Contains(normalized, strings.Join(strings.Fields(expected), " ")) {
			t.Errorf("report does not contain %q: %s", expected, text)
		}
	}
	if strings.Contains(text, "outside-model") {
		t.Errorf("report includes an out-of-range attempt: %s", text)
	}
}

func TestRunUsageReportValidatesArgumentsAndPrintsChineseHelp(t *testing.T) {
	configPath := writeUsageReportConfig(t, t.TempDir())
	var output bytes.Buffer
	if err := runUsageReport([]string{"--help"}, &output); err != nil {
		t.Fatalf("runUsageReport(--help) error = %v", err)
	}
	for _, expected := range []string{"用法：llm-router usage-report", "上游模型", "UTC", "网关 YAML 配置文件"} {
		if !strings.Contains(output.String(), expected) {
			t.Errorf("help output does not contain %q: %s", expected, output.String())
		}
	}

	if err := runUsageReport(nil, &output); err == nil || !strings.Contains(err.Error(), "需要 --config") {
		t.Errorf("missing config error = %v", err)
	}
	if err := runUsageReport([]string{"--config", configPath, "--from", "not-a-date"}, &output); err == nil || !strings.Contains(err.Error(), "日期范围无效") {
		t.Errorf("invalid date error = %v", err)
	}
	if err := runUsageReport([]string{"--config", configPath, "extra"}, &output); err == nil || !strings.Contains(err.Error(), "不接受位置参数") {
		t.Errorf("positional argument error = %v", err)
	}
}

func writeUsageReportConfig(t *testing.T, directory string) string {
	t.Helper()
	path := filepath.Join(directory, "gateway.yaml")
	config := `providers:
  - name: alpha
    base_url: http://127.0.0.1:1/v1
    models:
      - alias: chat-alias
        model: upstream-a
  - name: beta
    base_url: http://127.0.0.1:2/v1
    models:
      - alias: fallback-alias
        model: upstream-b
usage_costs: usage-costs.json
`
	if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}
