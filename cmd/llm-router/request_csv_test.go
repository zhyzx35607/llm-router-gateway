package main

import (
	"bytes"
	"encoding/csv"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zhyzx35607/llm-router-gateway/gateway/key_usage"
	"github.com/zhyzx35607/llm-router-gateway/gateway/route_journey"
	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
)

func TestRunRequestCSVExportsIndividualRequestsForInclusiveUTCRange(t *testing.T) {
	directory := t.TempDir()
	configPath := writeProviderUsageConfig(t, directory)
	store, err := usage_costs.Open(filepath.Join(directory, "usage-costs.json"))
	if err != nil {
		t.Fatalf("open usage store: %v", err)
	}
	inputTokens, outputTokens, latency := int64(12), int64(5), int64(84)
	secretKey := "credential-secret-do-not-export"
	keyID := key_usage.IDFromKey(secretKey)
	privateProject := "private-project-do-not-export"
	privateAttempt := "private-attempt-detail-do-not-export"
	for _, record := range []usage_costs.Record{
		{
			ID: "utc-start", CreatedAt: "2026-12-16T00:00:00Z", Model: "start-model", Provider: "alpha",
			Status: "completed", StatusCode: 200, LatencyMS: &latency, KeyID: keyID,
			Usage:   &usage_costs.Usage{InputTokens: &inputTokens, OutputTokens: &outputTokens},
			Project: privateProject, Attempts: []route_journey.Attempt{{Reason: privateAttempt}},
		},
		{
			ID: "utc-offset-in-range", CreatedAt: "2026-12-15T23:30:00-02:00", Model: "offset-model", Provider: "beta",
			Status: "failed", StatusCode: 503, LatencyMS: &latency, KeyID: keyID,
			Usage: &usage_costs.Usage{InputTokens: &inputTokens, OutputTokens: &outputTokens},
		},
		{
			ID: "utc-end", CreatedAt: "2026-12-16T23:59:59Z", Model: "end-model", Provider: "alpha",
			Status: "completed", StatusCode: 200, LatencyMS: &latency, KeyID: keyID,
			Usage: &usage_costs.Usage{InputTokens: &inputTokens, OutputTokens: &outputTokens},
		},
		{ID: "before-range", CreatedAt: "2026-12-15T23:59:59Z", Model: "before-model", Provider: "alpha"},
		{ID: "after-range", CreatedAt: "2026-12-17T00:00:00Z", Model: "after-model", Provider: "alpha"},
	} {
		if err := store.Append(record); err != nil {
			t.Fatalf("append usage record %q: %v", record.ID, err)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close usage store: %v", err)
	}

	var output bytes.Buffer
	var diagnostic bytes.Buffer
	if err := runRequestCSVWithDiagnostic([]string{"--config", configPath, "--from", "2026-12-16", "--to", "2026-12-16"}, &output, &diagnostic); err != nil {
		t.Fatalf("runRequestCSVWithDiagnostic() error = %v; output: %s", err, output.String())
	}
	if diagnostic.Len() != 0 {
		t.Errorf("successful request CSV diagnostic = %q, want empty", diagnostic.String())
	}
	outputCSV := output.String()
	rows, err := csv.NewReader(strings.NewReader(outputCSV)).ReadAll()
	if err != nil {
		t.Fatalf("parse request CSV: %v; output: %s", err, output.String())
	}
	if len(rows) != 4 {
		t.Fatalf("request CSV has %d rows, want header and 3 in-range requests: %#v", len(rows), rows)
	}

	header := rows[0]
	requestTimeColumn := requestCSVColumn(t, header, "请求时间")
	modelColumn := requestCSVColumn(t, header, "模型")
	statusColumn := requestCSVColumn(t, header, "状态")
	latencyColumn := requestCSVColumn(t, header, "延迟")
	inputTokensColumn := requestCSVColumn(t, header, "输入令牌")
	outputTokensColumn := requestCSVColumn(t, header, "输出令牌")
	for _, column := range header {
		lowerColumn := strings.ToLower(column)
		for _, forbidden := range []string{"prompt", "提示词", "credential", "凭据", "api key", "密钥", "key_id", "project", "项目", "attempt", "尝试", "reason", "原因"} {
			if strings.Contains(lowerColumn, forbidden) {
				t.Errorf("request CSV contains forbidden column %q", column)
			}
		}
	}

	models := make(map[string][]string, len(rows)-1)
	for _, row := range rows[1:] {
		models[row[modelColumn]] = row
	}
	for model, wantTime := range map[string]string{
		"start-model":  "2026-12-16T00:00:00Z",
		"offset-model": "2026-12-15T23:30:00-02:00",
		"end-model":    "2026-12-16T23:59:59Z",
	} {
		row, ok := models[model]
		if !ok {
			t.Errorf("request CSV is missing in-range model %q: %#v", model, rows)
			continue
		}
		wantStatus := "completed"
		if model == "offset-model" {
			wantStatus = "failed"
		}
		if row[requestTimeColumn] != wantTime || row[statusColumn] != wantStatus || row[latencyColumn] != "84" || row[inputTokensColumn] != "12" || row[outputTokensColumn] != "5" {
			t.Errorf("request CSV row for %q has unexpected request fields: %#v", model, row)
		}
	}
	if _, ok := models["before-model"]; ok {
		t.Error("request CSV includes a request before the UTC date range")
	}
	if _, ok := models["after-model"]; ok {
		t.Error("request CSV includes a request after the UTC date range")
	}
	for _, privateValue := range []string{secretKey, keyID, privateProject, privateAttempt} {
		if strings.Contains(outputCSV, privateValue) {
			t.Errorf("request CSV includes private record field %q", privateValue)
		}
	}
}

func TestRunRequestCSVValidatesArgumentsAndDates(t *testing.T) {
	configPath := writeProviderUsageConfig(t, t.TempDir())
	var output bytes.Buffer
	var diagnostic bytes.Buffer

	if err := runRequestCSVWithDiagnostic(nil, &output, &diagnostic); err == nil || !strings.Contains(err.Error(), "需要 --config") {
		t.Errorf("missing config error = %v", err)
	}
	if err := runRequestCSVWithDiagnostic([]string{"--config", configPath, "extra"}, &output, &diagnostic); err == nil || !strings.Contains(err.Error(), "不接受位置参数") {
		t.Errorf("positional argument error = %v", err)
	}
	if err := runRequestCSVWithDiagnostic([]string{"--config", configPath, "--unknown"}, &output, &diagnostic); err == nil {
		t.Error("unknown flag was accepted")
	}
	if err := runRequestCSVWithDiagnostic([]string{"--config", configPath, "--from"}, &output, &diagnostic); err == nil {
		t.Error("missing date argument was accepted")
	}
	if err := runRequestCSVWithDiagnostic([]string{"--config", configPath, "--from", "2026-02-30"}, &output, &diagnostic); err == nil || !strings.Contains(err.Error(), "日期范围无效") {
		t.Errorf("invalid date error = %v", err)
	}
	if err := runRequestCSVWithDiagnostic([]string{"--config", configPath, "--to", "2026-13-01"}, &output, &diagnostic); err == nil || !strings.Contains(err.Error(), "日期范围无效") {
		t.Errorf("invalid end date error = %v", err)
	}
	if err := runRequestCSVWithDiagnostic([]string{"--config", configPath, "--from", "2026-12-17", "--to", "2026-12-16"}, &output, &diagnostic); err == nil || !strings.Contains(err.Error(), "日期范围无效") {
		t.Errorf("reversed date range error = %v", err)
	}
}

func TestRunRequestCSVWritesHeaderAndDiagnosticForEmptyRange(t *testing.T) {
	directory := t.TempDir()
	configPath := writeProviderUsageConfig(t, directory)
	store, err := usage_costs.Open(filepath.Join(directory, "usage-costs.json"))
	if err != nil {
		t.Fatalf("open usage store: %v", err)
	}
	if err := store.Append(usage_costs.Record{ID: "outside-range", CreatedAt: "2026-12-15T23:59:59Z", Model: "outside-model"}); err != nil {
		t.Fatalf("append usage record: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close usage store: %v", err)
	}

	var output bytes.Buffer
	var diagnostic bytes.Buffer
	if err := runRequestCSVWithDiagnostic([]string{"--config", configPath, "--from", "2026-12-16", "--to", "2026-12-16"}, &output, &diagnostic); err != nil {
		t.Fatalf("runRequestCSVWithDiagnostic() error = %v", err)
	}
	rows, err := csv.NewReader(&output).ReadAll()
	if err != nil {
		t.Fatalf("parse request CSV: %v", err)
	}
	if len(rows) != 1 || requestCSVColumnIndex(rows[0], "请求时间") < 0 {
		t.Errorf("empty request CSV = %#v, want only a header", rows)
	}
	if !strings.Contains(diagnostic.String(), "没有匹配") {
		t.Errorf("empty request diagnostic = %q, want a Chinese no-match notice", diagnostic.String())
	}
}

func TestRunRequestCSVPrintsChineseHelpWithoutConfig(t *testing.T) {
	var output bytes.Buffer
	var diagnostic bytes.Buffer
	if err := runRequestCSVWithDiagnostic([]string{"--help"}, &output, &diagnostic); err != nil {
		t.Fatalf("request-csv --help error = %v", err)
	}
	for _, want := range []string{"用法：llm-router request-csv", "--config", "--from", "--to", "CSV", "UTC", "标准输出", "最近 7"} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("request-csv help = %q, want %q", output.String(), want)
		}
	}
}

func TestRunRequestCSVPreservesMissingAndReportedUsage(t *testing.T) {
	directory := t.TempDir()
	configPath := writeProviderUsageConfig(t, directory)
	store, err := usage_costs.Open(filepath.Join(directory, "usage-costs.json"))
	if err != nil {
		t.Fatalf("open usage store: %v", err)
	}
	cases := []struct {
		model   string
		usage   *usage_costs.Usage
		latency *int64
		want    []string
	}{
		{model: "missing-usage", want: []string{"", "", "", "", ""}},
		{
			model: "missing-total-and-cache",
			usage: &usage_costs.Usage{InputTokens: tokenPointer(12), OutputTokens: tokenPointer(5)},
			want:  []string{"", "12", "5", "", ""},
		},
		{
			model: "explicit-zero",
			usage: &usage_costs.Usage{
				InputTokens: tokenPointer(0), OutputTokens: tokenPointer(0),
				CachedInputTokens: tokenPointer(0), TotalTokens: tokenPointer(0),
			},
			latency: tokenPointer(0),
			want:    []string{"0", "0", "0", "0", "0"},
		},
		{
			model: "reported-total-and-cache",
			usage: &usage_costs.Usage{
				InputTokens: tokenPointer(12), OutputTokens: tokenPointer(5),
				CachedInputTokens: tokenPointer(2), TotalTokens: tokenPointer(19),
			},
			latency: tokenPointer(84),
			want:    []string{"84", "12", "5", "2", "19"},
		},
	}
	for _, testCase := range cases {
		if err := store.Append(usage_costs.Record{
			ID: testCase.model, CreatedAt: "2026-12-16T12:00:00Z", Model: testCase.model,
			Provider: "alpha", Usage: testCase.usage, LatencyMS: testCase.latency,
		}); err != nil {
			t.Fatalf("append usage record %q: %v", testCase.model, err)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close usage store: %v", err)
	}

	var output bytes.Buffer
	if err := runRequestCSVWithDiagnostic([]string{"--config", configPath, "--from", "2026-12-16", "--to", "2026-12-16"}, &output, &bytes.Buffer{}); err != nil {
		t.Fatalf("runRequestCSVWithDiagnostic() error = %v", err)
	}
	rows, err := csv.NewReader(&output).ReadAll()
	if err != nil {
		t.Fatalf("parse request CSV: %v", err)
	}
	if len(rows) != len(cases)+1 {
		t.Fatalf("request CSV has %d rows, want header and %d requests: %#v", len(rows), len(cases), rows)
	}
	modelColumn := requestCSVColumn(t, rows[0], "模型")
	models := make(map[string][]string, len(cases))
	for _, row := range rows[1:] {
		models[row[modelColumn]] = row
	}
	for _, testCase := range cases {
		row, ok := models[testCase.model]
		if !ok {
			t.Errorf("request CSV is missing model %q", testCase.model)
			continue
		}
		for index, label := range []string{"延迟", "输入令牌", "输出令牌", "缓存输入令牌", "总令牌"} {
			if got := row[requestCSVColumn(t, rows[0], label)]; got != testCase.want[index] {
				t.Errorf("model %q column %q = %q, want %q", testCase.model, label, got, testCase.want[index])
			}
		}
	}
}

func TestRunRequestCSVPropagatesOutputFailure(t *testing.T) {
	configPath := writeProviderUsageConfig(t, t.TempDir())
	writeError := errors.New("request CSV output unavailable")
	err := runRequestCSVWithDiagnostic(
		[]string{"--config", configPath, "--from", "2026-12-16", "--to", "2026-12-16"},
		requestCSVFailingWriter{err: writeError}, &bytes.Buffer{},
	)
	if !errors.Is(err, writeError) {
		t.Errorf("request CSV output error = %v, want %v", err, writeError)
	}
}

type requestCSVFailingWriter struct {
	err error
}

func (writer requestCSVFailingWriter) Write([]byte) (int, error) {
	return 0, writer.err
}

func requestCSVColumn(t *testing.T, header []string, label string) int {
	t.Helper()
	column := requestCSVColumnIndex(header, label)
	if column < 0 {
		t.Fatalf("request CSV header %#v does not contain a %q column", header, label)
	}
	return column
}

func requestCSVColumnIndex(header []string, label string) int {
	for index, column := range header {
		if strings.Contains(column, label) {
			return index
		}
	}
	return -1
}
