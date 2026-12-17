package main

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
)

func TestRunRouteUsageSummaryReadsLocalRecordsAndListsAllConfiguredTargets(t *testing.T) {
	var upstreamRequests int
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		upstreamRequests++
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	directory := t.TempDir()
	configPath := writeRouteUsageSummaryConfig(t, directory, upstream.URL)
	store, err := usage_costs.Open(filepath.Join(directory, "usage-costs.json"))
	if err != nil {
		t.Fatalf("open usage store: %v", err)
	}
	for _, record := range []usage_costs.Record{
		{ID: "beta-first", CreatedAt: "2026-12-15T08:00:00Z", Provider: "beta", Model: "beta-alias"},
		{ID: "beta-second", CreatedAt: "2026-12-16T09:30:00Z", Provider: "beta", Model: "beta-alias"},
		{ID: "unconfigured", CreatedAt: "2026-12-16T10:00:00Z", Provider: "outside", Model: "other"},
	} {
		if err := store.Append(record); err != nil {
			t.Fatalf("append usage record %q: %v", record.ID, err)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close usage store: %v", err)
	}

	var output bytes.Buffer
	if err := runRouteUsageSummary([]string{"--config", configPath}, &output); err != nil {
		t.Fatalf("runRouteUsageSummary() error = %v; output: %s", err, output.String())
	}
	normalized := strings.Join(strings.Fields(output.String()), " ")
	for _, expected := range []string{
		"服务商 路由目标模型 请求次数 最近调用时间",
		"alpha alpha-alias 0 暂无调用记录",
		"beta beta-alias 2 2026-12-16T09:30:00Z",
	} {
		if !strings.Contains(normalized, expected) {
			t.Errorf("summary does not contain %q: %s", expected, output.String())
		}
	}
	if strings.Contains(output.String(), "outside") || upstreamRequests != 0 {
		t.Errorf("summary included unconfigured data or contacted upstream (requests=%d): %s", upstreamRequests, output.String())
	}
}

func TestRunRouteUsageSummaryFiltersProviderAndModel(t *testing.T) {
	upstream := httptest.NewServer(http.NotFoundHandler())
	defer upstream.Close()
	configPath := writeRouteUsageSummaryConfig(t, t.TempDir(), upstream.URL)

	var output bytes.Buffer
	if err := runRouteUsageSummary([]string{"--config", configPath, "--provider", "BETA", "--model", "BETA-ALIAS"}, &output); err != nil {
		t.Fatalf("runRouteUsageSummary() error = %v; output: %s", err, output.String())
	}
	text := output.String()
	if !strings.Contains(strings.Join(strings.Fields(text), " "), "beta beta-alias 0 暂无调用记录") {
		t.Errorf("filtered summary omits target: %s", text)
	}
	if strings.Contains(text, "alpha") {
		t.Errorf("filtered summary includes another target: %s", text)
	}
}

func TestRunRouteUsageSummaryValidatesArgumentsAndPrintsChineseHelp(t *testing.T) {
	var output bytes.Buffer
	if err := runRouteUsageSummary([]string{"--help"}, &output); err != nil {
		t.Fatalf("runRouteUsageSummary(--help) error = %v", err)
	}
	for _, expected := range []string{"用法：llm-router route-usage-summary", "本地已保存的用量记录", "暂无调用记录", "--provider", "--model"} {
		if !strings.Contains(output.String(), expected) {
			t.Errorf("help output does not contain %q: %s", expected, output.String())
		}
	}

	if err := runRouteUsageSummary(nil, &output); err == nil || !strings.Contains(err.Error(), "需要 --config") {
		t.Errorf("missing config error = %v", err)
	}
	configPath := writeRouteUsageSummaryConfig(t, t.TempDir(), "http://127.0.0.1:1/v1")
	if err := runRouteUsageSummary([]string{"--config", configPath, "--provider", "missing"}, &output); err == nil || !strings.Contains(err.Error(), "不存在服务商") {
		t.Errorf("unknown provider error = %v", err)
	}
	if err := runRouteUsageSummary([]string{"--config", configPath, "extra"}, &output); err == nil || !strings.Contains(err.Error(), "不接受位置参数") {
		t.Errorf("positional argument error = %v", err)
	}
}

func writeRouteUsageSummaryConfig(t *testing.T, directory, upstreamURL string) string {
	t.Helper()
	path := filepath.Join(directory, "gateway.yaml")
	config := fmt.Sprintf(`providers:
  - name: alpha
    base_url: %q
    models:
      - alias: alpha-alias
        model: upstream-alpha
  - name: beta
    base_url: %q
    models:
      - alias: beta-alias
        model: upstream-beta
usage_costs: usage-costs.json
`, upstreamURL, upstreamURL)
	if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}
