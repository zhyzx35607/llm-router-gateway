package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/zhyzx35607/llm-router-gateway/gateway/key_usage"
	"github.com/zhyzx35607/llm-router-gateway/gateway/route_journey"
	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
)

func TestRunRequestUsageSummaryAggregatesTopLevelRequestsByAlias(t *testing.T) {
	var upstreamRequests int
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		upstreamRequests++
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	directory := t.TempDir()
	configPath := writeRequestUsageSummaryConfig(t, directory, upstream.URL)
	store, err := usage_costs.Open(filepath.Join(directory, "usage-costs.json"))
	if err != nil {
		t.Fatalf("open usage store: %v", err)
	}
	keyID := key_usage.IDFromKey("private-client-key")
	inputOne, outputOne, totalOne, cachedOne := int64(100), int64(20), int64(120), int64(10)
	inputTwo, totalTwo := int64(30), int64(30)
	latencyOne, latencyTwo, latencyThree, latencyOutside := int64(40), int64(80), int64(25), int64(5)
	records := []usage_costs.Record{
		{
			ID: "private-request-one", CreatedAt: "2026-12-15T08:00:00Z", Model: "assistant",
			Provider: "private-provider", KeyID: keyID, Status: "completed", LatencyMS: &latencyOne,
			Usage:    &usage_costs.Usage{InputTokens: &inputOne, OutputTokens: &outputOne, TotalTokens: &totalOne, CachedInputTokens: &cachedOne},
			Attempts: []route_journey.Attempt{{Provider: "private-provider", Model: "assistant", UpstreamModel: "private-upstream", Outcome: "completed"}},
		},
		{
			ID: "private-request-two", CreatedAt: "2026-12-16T09:30:00Z", Model: "assistant",
			Provider: "private-provider", KeyID: keyID, Status: "failed", LatencyMS: &latencyTwo,
			Usage: &usage_costs.Usage{InputTokens: &inputTwo, TotalTokens: &totalTwo},
			Attempts: []route_journey.Attempt{
				{Provider: "private-provider", Model: "assistant", UpstreamModel: "private-upstream", Outcome: "failed"},
				{Provider: "backup-provider", Model: "assistant", UpstreamModel: "private-backup", Outcome: "completed"},
			},
		},
		{
			ID: "private-request-three", CreatedAt: "2026-12-16T10:00:00Z", Model: "other-alias",
			Provider: "private-provider", KeyID: keyID, StatusCode: http.StatusBadGateway, LatencyMS: &latencyThree,
		},
		{
			ID: "private-outside-range", CreatedAt: "2026-12-14T10:00:00Z", Model: "assistant",
			Provider: "private-provider", KeyID: keyID, Status: "completed", LatencyMS: &latencyOutside,
		},
	}
	for _, record := range records {
		if err := store.Append(record); err != nil {
			t.Fatalf("append usage record %q: %v", record.ID, err)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close usage store: %v", err)
	}
	legacyRecord := `{"id":"legacy-only","created_at":"2026-12-16T12:00:00Z","key_id":"anonymous","model":"legacy-alias","status_code":200}` + "\n"
	if err := os.WriteFile(filepath.Join(directory, "key-usage.jsonl"), []byte(legacyRecord), 0o600); err != nil {
		t.Fatalf("write legacy key usage: %v", err)
	}
	before := snapshotRequestUsageSummaryFiles(t, directory)

	var output bytes.Buffer
	if err := runRequestUsageSummary([]string{"--config", configPath, "--from", "2026-12-15", "--to", "2026-12-16"}, &output); err != nil {
		t.Fatalf("runRequestUsageSummary() error = %v; output: %s", err, output.String())
	}
	normalized := strings.Join(strings.Fields(output.String()), " ")
	for _, expected := range []string{
		"统计范围（UTC，含首尾日期）：2026-12-15 至 2026-12-16",
		"模型别名 请求数 成功数 失败数 成功率",
		"合计 3 1 2 33.33% 48.33 25 80 3 130 2 20 1 150 2 10 1 2 1",
		"assistant 2 1 1 50.00% 60.00 40 80 2 130 2 20 1 150 2 10 1 2 0",
		"other-alias 1 0 1 0.00% 25.00 25 25 1 未知 0 未知 0 未知 0 未知 0 0 1",
	} {
		if !strings.Contains(normalized, expected) {
			t.Errorf("summary does not contain %q: %s", expected, output.String())
		}
	}
	for _, privateValue := range []string{"private-request-one", "private-request-two", "private-request-three", "private-outside-range", "private-provider", "private-upstream", "private-backup", keyID, "private-client-key"} {
		if strings.Contains(output.String(), privateValue) {
			t.Errorf("summary exposed private value %q: %s", privateValue, output.String())
		}
	}
	if strings.Contains(output.String(), "private-outside-range") || upstreamRequests != 0 {
		t.Errorf("summary included an out-of-range record or contacted upstream (requests=%d): %s", upstreamRequests, output.String())
	}
	if strings.Contains(output.String(), "legacy-alias") {
		t.Errorf("summary imported legacy key usage: %s", output.String())
	}
	if after := snapshotRequestUsageSummaryFiles(t, directory); !reflect.DeepEqual(before, after) {
		t.Errorf("summary changed local files: before=%v after=%v", before, after)
	}
}

func TestRunRequestUsageSummaryFiltersAliasAndPrintsNoMatch(t *testing.T) {
	directory := t.TempDir()
	configPath := writeRequestUsageSummaryConfig(t, directory, "http://127.0.0.1:1/v1")
	store, err := usage_costs.Open(filepath.Join(directory, "usage-costs.json"))
	if err != nil {
		t.Fatalf("open usage store: %v", err)
	}
	if err := store.Append(usage_costs.Record{ID: "one", CreatedAt: "2026-12-16T10:00:00Z", Model: "assistant", StatusCode: http.StatusOK}); err != nil {
		t.Fatalf("append record: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close usage store: %v", err)
	}

	var output bytes.Buffer
	if err := runRequestUsageSummary([]string{"--config", configPath, "--from", "2026-12-16", "--to", "2026-12-16", "--model", "assistant"}, &output); err != nil {
		t.Fatalf("runRequestUsageSummary() filtered error = %v; output: %s", err, output.String())
	}
	if !strings.Contains(strings.Join(strings.Fields(output.String()), " "), "assistant 1 1 0 100.00%") {
		t.Errorf("filtered summary omitted the model: %s", output.String())
	}
	if strings.Contains(output.String(), "other-alias") {
		t.Errorf("filtered summary contains a different alias: %s", output.String())
	}

	output.Reset()
	if err := runRequestUsageSummary([]string{"--config", configPath, "--from", "2026-12-15", "--to", "2026-12-15"}, &output); err != nil {
		t.Fatalf("runRequestUsageSummary() no-match error = %v; output: %s", err, output.String())
	}
	if !strings.Contains(output.String(), "所选日期范围内没有匹配的请求记录") {
		t.Errorf("no-match output lacks Chinese empty-state message: %s", output.String())
	}
}

func TestRunRequestUsageSummaryValidatesArgumentsAndPrintsChineseHelp(t *testing.T) {
	var output bytes.Buffer
	if err := runRequestUsageSummary([]string{"--help"}, &output); err != nil {
		t.Fatalf("runRequestUsageSummary(--help) error = %v", err)
	}
	for _, expected := range []string{"用法：llm-router request-usage-summary", "本地请求记录", "网关模型别名", "UTC", "--from", "--to", "--model"} {
		if !strings.Contains(output.String(), expected) {
			t.Errorf("help output does not contain %q: %s", expected, output.String())
		}
	}

	if err := runRequestUsageSummary(nil, &output); err == nil || !strings.Contains(err.Error(), "需要 --config") {
		t.Errorf("missing config error = %v", err)
	}
	configPath := writeRequestUsageSummaryConfig(t, t.TempDir(), "http://127.0.0.1:1/v1")
	if err := runRequestUsageSummary([]string{"--config", configPath, "--from", "not-a-date"}, &output); err == nil || !strings.Contains(err.Error(), "日期范围无效") {
		t.Errorf("invalid date error = %v", err)
	}
	if err := runRequestUsageSummary([]string{"--config", configPath, "extra"}, &output); err == nil || !strings.Contains(err.Error(), "不接受位置参数") {
		t.Errorf("positional argument error = %v", err)
	}
}

func TestRunRequestUsageSummaryDoesNotCreateMissingRecordsOrStores(t *testing.T) {
	for _, configuredPath := range []string{"", "missing/nested/custom.json"} {
		t.Run(configuredPath, func(t *testing.T) {
			directory := t.TempDir()
			configPath := filepath.Join(directory, "gateway.yaml")
			config := "{}\n"
			if configuredPath != "" {
				config = "usage_costs: " + configuredPath + "\n"
			}
			if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
				t.Fatalf("write config: %v", err)
			}
			before := snapshotRequestUsageSummaryFiles(t, directory)

			var output bytes.Buffer
			if err := runRequestUsageSummary([]string{"--config", configPath, "--from", "2026-12-16", "--to", "2026-12-16"}, &output); err != nil {
				t.Fatalf("runRequestUsageSummary() error = %v", err)
			}
			if !strings.Contains(output.String(), "所选日期范围内没有匹配的请求记录") {
				t.Errorf("missing record output = %s", output.String())
			}
			if after := snapshotRequestUsageSummaryFiles(t, directory); !reflect.DeepEqual(before, after) {
				t.Errorf("summary created or changed local files: before=%v after=%v", before, after)
			}
		})
	}
}

func TestRunRequestUsageSummaryDoesNotEchoUntrustedArguments(t *testing.T) {
	const secret = "FAKE_SECRET_FOR_REVIEW"
	for _, args := range [][]string{
		{"--" + secret},
		{"--config"},
		{"--config", "irrelevant.yaml", secret},
		{"--from=" + secret, "--unknown=" + secret},
	} {
		var output bytes.Buffer
		err := runRequestUsageSummary(args, &output)
		if err == nil {
			t.Fatalf("runRequestUsageSummary(%q) succeeded", args)
		}
		if strings.Contains(err.Error(), secret) || strings.Contains(output.String(), secret) {
			t.Errorf("runRequestUsageSummary() exposed an argument: output=%q error=%v", output.String(), err)
		}
		if output.Len() != 0 {
			t.Errorf("runRequestUsageSummary() wrote flag diagnostics: %q", output.String())
		}
	}
}

func TestRunRequestUsageSummaryDoesNotEchoInvalidConfigContents(t *testing.T) {
	const secret = "FAKE_SECRET_FOR_REVIEW"
	configPath := filepath.Join(t.TempDir(), "gateway.yaml")
	config := secret + ": first\n" + secret + ": second\n"
	if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	err := runRequestUsageSummary([]string{"--config", configPath}, &output)
	if err == nil || !strings.Contains(err.Error(), "无法解析配置文件") {
		t.Fatalf("runRequestUsageSummary() error = %v", err)
	}
	if strings.Contains(err.Error(), secret) || strings.Contains(output.String(), secret) {
		t.Errorf("runRequestUsageSummary() exposed config contents: output=%q error=%v", output.String(), err)
	}
}

func writeRequestUsageSummaryConfig(t *testing.T, directory, upstreamURL string) string {
	t.Helper()
	path := filepath.Join(directory, "gateway.yaml")
	config := fmt.Sprintf(`providers:
  - name: alpha
    base_url: %q
    models:
      - alias: assistant
        model: upstream-assistant
        input_cost_per_1k_tokens: 0.01
        output_cost_per_1k_tokens: 0.02
usage_costs: usage-costs.json
`, upstreamURL)
	if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

type requestUsageSummaryFileState struct {
	Contents   string
	ModifiedNS int64
}

func snapshotRequestUsageSummaryFiles(t *testing.T, directory string) map[string]requestUsageSummaryFileState {
	t.Helper()
	result := make(map[string]requestUsageSummaryFileState)
	err := filepath.WalkDir(directory, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		state := requestUsageSummaryFileState{ModifiedNS: info.ModTime().UnixNano()}
		if !entry.IsDir() {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			state.Contents = string(data)
		}
		result[path] = state
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot local files: %v", err)
	}
	return result
}
