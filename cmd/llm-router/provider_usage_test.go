package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/gateway/route_journey"
	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
)

func TestRunProviderUsageAggregatesRequestsByFinalProviderAndModel(t *testing.T) {
	directory := t.TempDir()
	configPath := writeProviderUsageConfig(t, directory)
	store, err := usage_costs.Open(filepath.Join(directory, "usage-costs.json"))
	if err != nil {
		t.Fatalf("open usage store: %v", err)
	}
	zero, seven, eight, ten, fifteen := int64(0), int64(7), int64(8), int64(10), int64(15)
	for _, record := range []usage_costs.Record{
		{
			ID: "fallback-request", CreatedAt: "2026-12-15T08:00:00Z", Model: "alias-one", Provider: "alpha",
			Status: "completed", StatusCode: 200,
			Usage: &usage_costs.Usage{InputTokens: &seven, OutputTokens: &eight, TotalTokens: &fifteen},
			Attempts: []route_journey.Attempt{
				{Provider: "alpha", Outcome: "failed"},
				{Provider: "beta", Outcome: "completed"},
			},
		},
		{ID: "explicit-zero", CreatedAt: "2026-12-16T08:00:00Z", Model: "alias-two", Provider: "alpha", Status: "completed", StatusCode: 200, Usage: &usage_costs.Usage{InputTokens: &zero, OutputTokens: &zero, TotalTokens: &zero}},
		{ID: "missing-total", CreatedAt: "2026-12-16T09:00:00Z", Model: "alias-two", Provider: "alpha", Status: "failed", StatusCode: 200, Usage: &usage_costs.Usage{InputTokens: &ten}},
		{ID: "missing-usage", CreatedAt: "2026-12-16T10:00:00Z", Model: "alias-one", Provider: "alpha", Status: "failed", StatusCode: 399},
		{ID: "beta-request", CreatedAt: "2026-12-16T11:00:00Z", Model: "alias-one", Provider: "beta", Status: "completed", StatusCode: 399, Usage: &usage_costs.Usage{InputTokens: &seven, OutputTokens: &zero, TotalTokens: &eight}},
		{ID: "outside-range", CreatedAt: "2026-12-14T11:00:00Z", Model: "alias-one", Provider: "outside", Usage: &usage_costs.Usage{TotalTokens: &eight}},
	} {
		if err := store.Append(record); err != nil {
			t.Fatalf("append usage record %q: %v", record.ID, err)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close usage store: %v", err)
	}

	var output bytes.Buffer
	if err := runProviderUsage([]string{"--config", configPath, "--from", "2026-12-15", "--to", "2026-12-16"}, &output); err != nil {
		t.Fatalf("runProviderUsage() error = %v; output: %s", err, output.String())
	}
	normalized := strings.Join(strings.Fields(output.String()), " ")
	for _, expected := range []string{
		"统计范围（UTC，含首尾日期）：2026-12-15 至 2026-12-16",
		"服务商 模型 请求次数 成功率 已报告用量请求数 输入令牌数（已知合计） 未知输入令牌请求数 输出令牌数（已知合计） 未知输出令牌请求数 总令牌数（已知合计） 未知总令牌请求数 未报告用量请求数",
		"alpha alias-one 2 50.00% 1 7 0 8 0 15 0 1",
		"alpha alias-two 2 50.00% 2 10 0 0 1 0 1 0",
		"beta alias-one 1 100.00% 1 7 0 0 0 8 0 0",
	} {
		if !strings.Contains(normalized, expected) {
			t.Errorf("provider usage output does not contain %q: %s", expected, output.String())
		}
	}
	if strings.Contains(normalized, "outside") || strings.Contains(normalized, "fallback-request") {
		t.Errorf("provider usage output includes an out-of-range record or request detail: %s", output.String())
	}
}

func TestRunProviderUsageReportsUnknownTotalAndEmptyRange(t *testing.T) {
	directory := t.TempDir()
	configPath := writeProviderUsageConfig(t, directory)
	store, err := usage_costs.Open(filepath.Join(directory, "usage-costs.json"))
	if err != nil {
		t.Fatalf("open usage store: %v", err)
	}
	if err := store.Append(usage_costs.Record{
		ID: "unknown-total", CreatedAt: "2026-12-16T08:00:00Z", Model: "alias-one", Provider: "gamma",
		Status: "completed", StatusCode: 200,
		Usage: &usage_costs.Usage{InputTokens: tokenPointer(10), OutputTokens: tokenPointer(5)},
	}); err != nil {
		t.Fatalf("append usage record: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close usage store: %v", err)
	}

	var output bytes.Buffer
	if err := runProviderUsage([]string{"--config", configPath, "--from", "2026-12-16", "--to", "2026-12-16"}, &output); err != nil {
		t.Fatalf("runProviderUsage() error = %v; output: %s", err, output.String())
	}
	if !strings.Contains(strings.Join(strings.Fields(output.String()), " "), "gamma alias-one 1 100.00% 1 10 0 5 0 未知 1 0") {
		t.Errorf("unknown total was not preserved: %s", output.String())
	}

	output.Reset()
	if err := runProviderUsage([]string{"--config", configPath, "--from", "2026-12-14", "--to", "2026-12-14"}, &output); err != nil {
		t.Fatalf("runProviderUsage() with empty range error = %v; output: %s", err, output.String())
	}
	if !strings.Contains(output.String(), "所选日期范围内没有服务商和模型用量记录") {
		t.Errorf("empty range message missing: %s", output.String())
	}
}

func TestProviderUsageDateRangeAndArgumentValidation(t *testing.T) {
	now := time.Date(2026, 12, 17, 23, 45, 0, 0, time.FixedZone("local", -5*60*60))
	start, end, err := providerUsageDateRange("", "", now)
	if err != nil {
		t.Fatalf("default date range error = %v", err)
	}
	if start.Format(providerUsageDateLayout) != "2026-12-12" || end.Format(providerUsageDateLayout) != "2026-12-18" {
		t.Errorf("default UTC date range = %s to %s", start.Format(providerUsageDateLayout), end.Format(providerUsageDateLayout))
	}
	if _, _, err := providerUsageDateRange("2026-12-18", "2026-12-17", now); err == nil {
		t.Error("reversed date range was accepted")
	}
	if _, _, err := providerUsageDateRange("2026-02-30", "2026-03-01", now); err == nil {
		t.Error("invalid calendar date was accepted")
	}

	var output bytes.Buffer
	if err := runProviderUsage([]string{"--help"}, &output); err != nil {
		t.Fatalf("runProviderUsage(--help) error = %v", err)
	}
	if !strings.Contains(output.String(), "按最终服务商和网关模型") || !strings.Contains(output.String(), "UTC") {
		t.Errorf("help output is missing usage details: %s", output.String())
	}
	if err := runProviderUsage(nil, &output); err == nil || !strings.Contains(err.Error(), "需要 --config") {
		t.Errorf("missing config error = %v", err)
	}
	configPath := writeProviderUsageConfig(t, t.TempDir())
	if err := runProviderUsage([]string{"--config", configPath, "extra"}, &output); err == nil || !strings.Contains(err.Error(), "不接受位置参数") {
		t.Errorf("positional argument error = %v", err)
	}
	if err := runProviderUsage([]string{"--config", configPath, "--from", "2026-13-01"}, &output); err == nil || !strings.Contains(err.Error(), "日期范围无效") {
		t.Errorf("invalid date error = %v", err)
	}
}

func writeProviderUsageConfig(t *testing.T, directory string) string {
	t.Helper()
	path := filepath.Join(directory, "gateway.yaml")
	config := `providers:
  - name: alpha
    base_url: http://127.0.0.1:1/v1
    models:
      - alias: alias-one
        model: upstream-one
      - alias: alias-two
        model: upstream-two
  - name: beta
    base_url: http://127.0.0.1:2/v1
    models:
      - alias: alias-one
        model: upstream-one
usage_costs: usage-costs.json
`
	if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

func tokenPointer(value int64) *int64 {
	return &value
}
