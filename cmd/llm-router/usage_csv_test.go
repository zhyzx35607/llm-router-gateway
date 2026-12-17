package main

import (
	"bytes"
	"encoding/csv"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
)

func TestRunUsageCSVWritesDailyProviderModelRowsForInclusiveUTCRange(t *testing.T) {
	directory := t.TempDir()
	configPath := writeProviderUsageConfig(t, directory)
	store, err := usage_costs.Open(filepath.Join(directory, "usage-costs.json"))
	if err != nil {
		t.Fatalf("open usage store: %v", err)
	}
	input, output, cached := int64(7), int64(3), int64(2)
	zero := int64(0)
	for _, record := range []usage_costs.Record{
		{
			ID: "utc-boundary", CreatedAt: "2026-12-15T23:30:00-02:00", Model: "alias-one", Provider: "alpha, west",
			Usage: &usage_costs.Usage{InputTokens: &input, OutputTokens: &output, CachedInputTokens: &cached},
		},
		{ID: "unknown-usage", CreatedAt: "2026-12-16T12:00:00Z", Model: "alias-one", Provider: "alpha, west"},
		{
			ID: "zero-tokens", CreatedAt: "2026-12-16T13:00:00Z", Model: "alias-two", Provider: "beta",
			Usage: &usage_costs.Usage{InputTokens: &zero, OutputTokens: &zero},
		},
		{ID: "before-range", CreatedAt: "2026-12-15T23:59:59Z", Model: "alias-one", Provider: "outside"},
		{ID: "after-range", CreatedAt: "2026-12-17T00:00:00Z", Model: "alias-one", Provider: "outside"},
	} {
		if err := store.Append(record); err != nil {
			t.Fatalf("append usage record %q: %v", record.ID, err)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close usage store: %v", err)
	}

	var outputBuffer bytes.Buffer
	if err := runUsageCSV([]string{"--config", configPath, "--from", "2026-12-16", "--to", "2026-12-16"}, &outputBuffer); err != nil {
		t.Fatalf("runUsageCSV() error = %v; output: %s", err, outputBuffer.String())
	}
	rows, err := csv.NewReader(&outputBuffer).ReadAll()
	if err != nil {
		t.Fatalf("parse CSV output: %v; output: %s", err, outputBuffer.String())
	}
	expected := [][]string{
		{"日期", "服务商", "模型", "请求数", "输入令牌", "输出令牌", "缓存输入令牌", "估算费用（USD）", "已知费用小计（USD）", "用量未知请求", "价格未配置请求"},
		{"2026-12-16", "alpha, west", "alias-one", "2", "7", "3", "2", "", "", "1", "1"},
		{"2026-12-16", "beta", "alias-two", "1", "0", "0", "", "", "", "0", "1"},
	}
	if !reflect.DeepEqual(rows, expected) {
		t.Errorf("usage-csv rows = %#v, want %#v", rows, expected)
	}
}

func TestRunUsageCSVHelpAndArgumentValidation(t *testing.T) {
	var output bytes.Buffer
	if err := runUsageCSV([]string{"--help"}, &output); err != nil {
		t.Fatalf("runUsageCSV(--help) error = %v", err)
	}
	for _, expected := range []string{"用法：llm-router usage-csv", "CSV", "服务商", "UTC", "标准输出"} {
		if !strings.Contains(output.String(), expected) {
			t.Errorf("help output does not contain %q: %s", expected, output.String())
		}
	}

	if err := runUsageCSV(nil, &output); err == nil || !strings.Contains(err.Error(), "需要 --config") {
		t.Errorf("missing config error = %v", err)
	}
	configPath := writeProviderUsageConfig(t, t.TempDir())
	if err := runUsageCSV([]string{"--config", configPath, "extra"}, &output); err == nil || !strings.Contains(err.Error(), "不接受位置参数") {
		t.Errorf("positional argument error = %v", err)
	}
	if err := runUsageCSV([]string{"--config", configPath, "--from", "2026-02-30"}, &output); err == nil || !strings.Contains(err.Error(), "日期范围无效") {
		t.Errorf("invalid date error = %v", err)
	}
}

func TestRunUsageCSVWritesHeaderForEmptyRange(t *testing.T) {
	configPath := writeProviderUsageConfig(t, t.TempDir())
	var output bytes.Buffer
	var diagnostic bytes.Buffer
	if err := runUsageCSVWithDiagnostic([]string{"--config", configPath, "--from", "2026-12-16", "--to", "2026-12-16"}, &output, &diagnostic); err != nil {
		t.Fatalf("runUsageCSV() error = %v", err)
	}
	rows, err := csv.NewReader(&output).ReadAll()
	if err != nil {
		t.Fatalf("parse CSV output: %v", err)
	}
	if len(rows) != 1 || rows[0][0] != "日期" {
		t.Errorf("empty usage CSV = %#v, want only the CSV header", rows)
	}
	if !strings.Contains(diagnostic.String(), "没有匹配的用量记录") {
		t.Errorf("empty usage diagnostic = %q, want a no-records notice", diagnostic.String())
	}
}
