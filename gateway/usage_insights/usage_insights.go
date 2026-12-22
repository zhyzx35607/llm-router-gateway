// Package usage_insights reports historical request outcomes and latency.
package usage_insights

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
)

const (
	dateLayout          = "2006-01-02"
	apiPath             = "/dashboard/api/usage-insights"
	exportCSV           = apiPath + "/export.csv"
	exportMD            = apiPath + "/export.md"
	StatusAll           = "all"
	StatusSuccess       = "success"
	StatusFailure       = "failure"
	errorSummaryGeneric = "请求失败"
	errorSummaryNetwork = "上游网络请求失败"
	errorSummaryRead    = "上游响应读取失败"
	errorSummaryHTTP    = "上游返回 HTTP %d"
)

// Filter selects an inclusive UTC date range, model, outcome, and keyword.
// Empty dates default to the last seven UTC dates, including today.
type Filter struct {
	From    string
	To      string
	Model   string
	Status  string
	Keyword string
}

// Summary reports outcomes and non-negative recorded total and first-token
// latency samples. SuccessRate is a ratio in the inclusive range 0–1. Latency
// fields are null when there are no usable samples of that type.
type Summary struct {
	Requests            int      `json:"requests"`
	Successes           int      `json:"successes"`
	Failures            int      `json:"failures"`
	SuccessRate         float64  `json:"success_rate"`
	AverageLatencyMS    *float64 `json:"average_latency_ms"`
	MinLatencyMS        *int64   `json:"min_latency_ms"`
	MaxLatencyMS        *int64   `json:"max_latency_ms"`
	AverageFirstTokenMS *float64 `json:"average_first_token_ms"`
	MinFirstTokenMS     *int64   `json:"min_first_token_ms"`
	MaxFirstTokenMS     *int64   `json:"max_first_token_ms"`
}

// Request is the report-safe view of one historical gateway request.
type Request struct {
	ID               string `json:"id"`
	CreatedAt        string `json:"created_at"`
	Model            string `json:"model"`
	Provider         string `json:"provider"`
	Status           string `json:"status"`
	ErrorSummary     string `json:"error_summary"`
	StatusCode       int    `json:"status_code"`
	LatencyMS        *int64 `json:"latency_ms"`
	FirstTokenMS     *int64 `json:"first_token_ms"`
	OutputDurationMS *int64 `json:"output_duration_ms"`
}

// ModelFirstTokenSummary reports the median and usable sample count for one model.
type ModelFirstTokenSummary struct {
	Model              string   `json:"model"`
	MedianFirstTokenMS *float64 `json:"median_first_token_ms"`
	FirstTokenSamples  int      `json:"first_token_samples"`
}

// ModelLatencySummary reports the median and usable sample count for one model.
type ModelLatencySummary struct {
	Model           string   `json:"model"`
	MedianLatencyMS *float64 `json:"median_latency_ms"`
	LatencySamples  int      `json:"latency_samples"`
}

// Result contains the summary and details matching all active filters.
// Failures is the failure-only subset of Requests. Model timing summaries are
// scoped to the date and model filters, independently of status and keyword filters.
type Result struct {
	Summary           Summary                  `json:"summary"`
	Models            []string                 `json:"models"`
	FirstTokenByModel []ModelFirstTokenSummary `json:"first_token_by_model"`
	LatencyByModel    []ModelLatencySummary    `json:"latency_by_model"`
	Requests          []Request                `json:"requests"`
	Failures          []Request                `json:"failures"`
}

// Query derives the report directly from persisted usage records. Model
// options are scoped to the selected date range but do not depend on model,
// status, or keyword filters. Requests are ordered newest first.
func Query(records []usage_costs.Record, filter Filter, now time.Time) (Result, error) {
	start, end, err := dateRange(filter.From, filter.To, now.UTC())
	if err != nil {
		return Result{}, err
	}
	status, err := normalizeFilterStatus(filter.Status)
	if err != nil {
		return Result{}, err
	}
	model := strings.TrimSpace(filter.Model)
	keyword := strings.ToLower(strings.TrimSpace(filter.Keyword))
	result := Result{
		Models:            make([]string, 0),
		FirstTokenByModel: make([]ModelFirstTokenSummary, 0),
		LatencyByModel:    make([]ModelLatencySummary, 0),
		Requests:          make([]Request, 0),
		Failures:          make([]Request, 0),
	}
	models := make(map[string]struct{})
	modelFirstTokens := make(map[string][]int64)
	modelLatencies := make(map[string][]int64)
	type datedRequest struct {
		request Request
		created time.Time
	}
	matched := make([]datedRequest, 0)
	var metrics accumulator
	for _, record := range records {
		created, parseErr := time.Parse(time.RFC3339Nano, record.CreatedAt)
		if parseErr != nil {
			continue
		}
		created = created.UTC()
		if created.Before(start) || !created.Before(end.AddDate(0, 0, 1)) {
			continue
		}
		models[record.Model] = struct{}{}
		if model != "" && record.Model != model {
			continue
		}
		request := requestFromRecord(record)
		if request.FirstTokenMS != nil {
			modelFirstTokens[record.Model] = append(modelFirstTokens[record.Model], *request.FirstTokenMS)
		}
		if request.LatencyMS != nil {
			modelLatencies[record.Model] = append(modelLatencies[record.Model], *request.LatencyMS)
		}
		if status != StatusAll && request.Status != status {
			continue
		}
		if keyword != "" && !matchesKeyword(request, keyword) {
			continue
		}
		matched = append(matched, datedRequest{request: request, created: created})
	}
	for value := range models {
		result.Models = append(result.Models, value)
	}
	sort.Strings(result.Models)
	for _, value := range result.Models {
		if model != "" && value != model {
			continue
		}
		values := modelFirstTokens[value]
		result.FirstTokenByModel = append(result.FirstTokenByModel, summarizeModelFirstTokens(value, values))
		result.LatencyByModel = append(result.LatencyByModel, summarizeModelLatencies(value, modelLatencies[value]))
	}
	sort.SliceStable(matched, func(i, j int) bool {
		if matched[i].created.Equal(matched[j].created) {
			return matched[i].request.ID < matched[j].request.ID
		}
		return matched[i].created.After(matched[j].created)
	})
	for _, item := range matched {
		request := item.request
		result.Requests = append(result.Requests, request)
		metrics.add(request)
		if request.Status == StatusFailure {
			result.Failures = append(result.Failures, request)
		}
	}
	result.Summary = metrics.summary()
	return result, nil
}

func summarizeModelFirstTokens(model string, values []int64) ModelFirstTokenSummary {
	return ModelFirstTokenSummary{
		Model: model, MedianFirstTokenMS: medianMS(values), FirstTokenSamples: len(values),
	}
}

func summarizeModelLatencies(model string, values []int64) ModelLatencySummary {
	return ModelLatencySummary{
		Model: model, MedianLatencyMS: medianMS(values), LatencySamples: len(values),
	}
}

func medianMS(values []int64) *float64 {
	if len(values) == 0 {
		return nil
	}
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	middle := len(values) / 2
	median := float64(values[middle])
	if len(values)%2 == 0 {
		median = float64(values[middle-1])/2 + float64(values[middle])/2
	}
	return &median
}

// NewHandler serves JSON and filtered CSV/Markdown exports from the usage log.
func NewHandler(store *usage_costs.Store) http.Handler {
	return &handler{store: store}
}

type handler struct {
	store *usage_costs.Store
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeError(w, http.StatusMethodNotAllowed, "仅支持 GET 请求。")
		return
	}
	if r.URL.Path != apiPath && r.URL.Path != exportCSV && r.URL.Path != exportMD {
		http.NotFound(w, r)
		return
	}
	if h.store == nil {
		writeError(w, http.StatusInternalServerError, "用量记录暂不可用，请稍后重试。")
		return
	}
	query := r.URL.Query()
	result, err := Query(h.store.Snapshot(), Filter{
		From: query.Get("from"), To: query.Get("to"), Model: query.Get("model"),
		Status: query.Get("status"), Keyword: query.Get("keyword"),
	}, time.Now().UTC())
	if err != nil {
		writeError(w, http.StatusBadRequest, validationMessage(err))
		return
	}
	switch r.URL.Path {
	case exportCSV:
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="usage-insights.csv"; filename*=UTF-8''`+url.PathEscape("用量洞察.csv"))
		_ = WriteCSV(w, result)
	case exportMD:
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="usage-insights.md"; filename*=UTF-8''`+url.PathEscape("用量洞察.md"))
		_, _ = io.WriteString(w, WriteMarkdown(result))
	default:
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(result)
	}
}

// WriteCSV writes the selected request details, including failed requests.
func WriteCSV(w io.Writer, result Result) error {
	writer := csv.NewWriter(w)
	if err := writer.Write([]string{"请求 ID", "时间", "模型", "服务商", "状态", "HTTP 状态码", "延迟（毫秒）", "首 Token 等待（毫秒）", "首字后输出耗时（毫秒）", "错误摘要"}); err != nil {
		return fmt.Errorf("write usage insights CSV header: %w", err)
	}
	for _, request := range result.Requests {
		latency := ""
		if request.LatencyMS != nil {
			latency = strconv.FormatInt(*request.LatencyMS, 10)
		}
		firstToken := ""
		if request.FirstTokenMS != nil {
			firstToken = strconv.FormatInt(*request.FirstTokenMS, 10)
		}
		outputDuration := ""
		if request.OutputDurationMS != nil {
			outputDuration = strconv.FormatInt(*request.OutputDurationMS, 10)
		}
		if err := writer.Write([]string{
			request.ID, request.CreatedAt, request.Model, request.Provider,
			request.Status, strconv.Itoa(request.StatusCode), latency, firstToken, outputDuration, request.ErrorSummary,
		}); err != nil {
			return fmt.Errorf("write usage insights CSV row: %w", err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return fmt.Errorf("flush usage insights CSV: %w", err)
	}
	return nil
}

// WriteMarkdown renders the same selected request details and their summary.
func WriteMarkdown(result Result) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "# 用量洞察\n\n- 请求数：%d\n- 成功：%d\n- 失败：%d\n- 成功率：%.2f%%\n- 平均延迟：%s ms\n- 最小延迟：%s ms\n- 最大延迟：%s ms\n- 平均首 Token 延迟：%s ms\n- 最小首 Token 延迟：%s ms\n- 最大首 Token 延迟：%s ms\n\n",
		result.Summary.Requests, result.Summary.Successes, result.Summary.Failures,
		result.Summary.SuccessRate*100, floatString(result.Summary.AverageLatencyMS),
		intString(result.Summary.MinLatencyMS), intString(result.Summary.MaxLatencyMS),
		floatString(result.Summary.AverageFirstTokenMS), intString(result.Summary.MinFirstTokenMS), intString(result.Summary.MaxFirstTokenMS))
	builder.WriteString("| 请求 ID | 时间 | 模型 | 服务商 | 状态 | HTTP 状态码 | 延迟（毫秒） | 首 Token 等待（毫秒） | 首字后输出耗时（毫秒） |\n| --- | --- | --- | --- | --- | ---: | ---: | ---: | ---: |\n")
	for _, request := range result.Requests {
		latency := intString(request.LatencyMS)
		firstToken := intString(request.FirstTokenMS)
		outputDuration := intString(request.OutputDurationMS)
		fmt.Fprintf(&builder, "| %s | %s | %s | %s | %s | %d | %s | %s | %s |\n",
			markdownCell(request.ID), markdownCell(request.CreatedAt), markdownCell(request.Model),
			markdownCell(request.Provider), markdownCell(request.Status), request.StatusCode, latency, firstToken, outputDuration)
	}
	return builder.String()
}

func requestFromRecord(record usage_costs.Record) Request {
	status := StatusSuccess
	if strings.EqualFold(strings.TrimSpace(record.Status), "failed") || record.StatusCode >= http.StatusBadRequest {
		status = StatusFailure
	}
	latency := record.LatencyMS
	if latency != nil && *latency < 0 {
		latency = nil
	}
	firstToken := record.FirstTokenMS
	if firstToken != nil && *firstToken < 0 {
		firstToken = nil
	}
	outputDuration := record.OutputDurationMS
	if outputDuration != nil && *outputDuration < 0 {
		outputDuration = nil
	}
	return Request{
		ID: record.ID, CreatedAt: record.CreatedAt, Model: record.Model,
		Provider: record.Provider, Status: status, ErrorSummary: errorSummary(record, status), StatusCode: record.StatusCode,
		LatencyMS: latency, FirstTokenMS: firstToken, OutputDurationMS: outputDuration,
	}
}

func errorSummary(record usage_costs.Record, status string) string {
	if status != StatusFailure {
		return ""
	}
	for index := len(record.Attempts) - 1; index >= 0; index-- {
		attempt := record.Attempts[index]
		if !strings.EqualFold(strings.TrimSpace(attempt.Outcome), "failed") {
			continue
		}
		switch attempt.Reason {
		case "上游网络请求失败":
			return errorSummaryNetwork
		case "上游响应读取失败":
			return errorSummaryRead
		}
		if summary := httpErrorSummary(attempt.StatusCode); summary != "" {
			return summary
		}
		return errorSummaryGeneric
	}
	if summary := httpErrorSummary(record.StatusCode); summary != "" {
		return summary
	}
	return errorSummaryGeneric
}

func httpErrorSummary(statusCode int) string {
	if statusCode < http.StatusBadRequest || statusCode > 599 {
		return ""
	}
	return fmt.Sprintf(errorSummaryHTTP, statusCode)
}

func matchesKeyword(request Request, keyword string) bool {
	fields := []string{
		request.ID, request.CreatedAt, request.Model, request.Provider,
		request.Status, strconv.Itoa(request.StatusCode), request.ErrorSummary,
	}
	for _, field := range fields {
		if strings.Contains(strings.ToLower(field), keyword) {
			return true
		}
	}
	return false
}

func normalizeFilterStatus(value string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", StatusAll:
		return StatusAll, nil
	case StatusSuccess:
		return StatusSuccess, nil
	case StatusFailure, "failed":
		return StatusFailure, nil
	default:
		return "", errors.New("invalid status")
	}
}

func dateRange(from, to string, now time.Time) (time.Time, time.Time, error) {
	end, err := parseDate(to)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	if to == "" {
		end = dateAt(now)
	}
	start, err := parseDate(from)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	if from == "" {
		start = end.AddDate(0, 0, -6)
	}
	if start.After(end) {
		return time.Time{}, time.Time{}, errors.New("from date must not be after to date")
	}
	return start, end, nil
}

func parseDate(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}
	parsed, err := time.Parse(dateLayout, value)
	if err != nil || parsed.Format(dateLayout) != value {
		return time.Time{}, errors.New("date must use YYYY-MM-DD")
	}
	return parsed.UTC(), nil
}

func dateAt(value time.Time) time.Time {
	return time.Date(value.Year(), value.Month(), value.Day(), 0, 0, 0, 0, time.UTC)
}

type accumulator struct {
	requests      int
	successes     int
	failures      int
	latencySum    float64
	latencyN      int
	minLatency    *int64
	maxLatency    *int64
	firstTokenSum float64
	firstTokenN   int
	minFirstToken *int64
	maxFirstToken *int64
}

func (a *accumulator) add(request Request) {
	a.requests++
	if request.Status == StatusFailure {
		a.failures++
	} else {
		a.successes++
	}
	if request.LatencyMS != nil {
		latency := *request.LatencyMS
		a.latencySum += float64(latency)
		a.latencyN++
		if a.minLatency == nil || latency < *a.minLatency {
			value := latency
			a.minLatency = &value
		}
		if a.maxLatency == nil || latency > *a.maxLatency {
			value := latency
			a.maxLatency = &value
		}
	}
	if request.FirstTokenMS != nil {
		firstToken := *request.FirstTokenMS
		a.firstTokenSum += float64(firstToken)
		a.firstTokenN++
		if a.minFirstToken == nil || firstToken < *a.minFirstToken {
			value := firstToken
			a.minFirstToken = &value
		}
		if a.maxFirstToken == nil || firstToken > *a.maxFirstToken {
			value := firstToken
			a.maxFirstToken = &value
		}
	}
}

func (a accumulator) summary() Summary {
	result := Summary{
		Requests: a.requests, Successes: a.successes, Failures: a.failures,
		MinLatencyMS: a.minLatency, MaxLatencyMS: a.maxLatency,
		MinFirstTokenMS: a.minFirstToken, MaxFirstTokenMS: a.maxFirstToken,
	}
	if a.requests > 0 {
		result.SuccessRate = float64(a.successes) / float64(a.requests)
	}
	if a.latencyN > 0 {
		average := a.latencySum / float64(a.latencyN)
		result.AverageLatencyMS = &average
	}
	if a.firstTokenN > 0 {
		average := a.firstTokenSum / float64(a.firstTokenN)
		result.AverageFirstTokenMS = &average
	}
	return result
}

func validationMessage(err error) string {
	if strings.Contains(err.Error(), "status") {
		return "状态筛选无效，请选择全部、成功或失败。"
	}
	return "日期范围无效，请使用 YYYY-MM-DD，且开始日期不能晚于结束日期。"
}

func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
}

func floatString(value *float64) string {
	if value == nil {
		return "—"
	}
	return strconv.FormatFloat(*value, 'f', 2, 64)
}

func intString(value *int64) string {
	if value == nil {
		return "—"
	}
	return strconv.FormatInt(*value, 10)
}

func markdownCell(value string) string {
	value = strings.ReplaceAll(value, "\\", "\\\\")
	value = strings.ReplaceAll(value, "|", "\\|")
	value = strings.ReplaceAll(value, "\r", " ")
	return strings.ReplaceAll(value, "\n", " ")
}
