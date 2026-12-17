// Package usage_dashboard aggregates completed gateway requests into model
// usage trends and serves the management dashboard API.
package usage_dashboard

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
)

const dateLayout = "2006-01-02"

// Record is the usage and timing data captured for one completed model request.
// Nil token fields preserve the difference between an unreported value and 0.
type Record struct {
	CreatedAt    string `json:"created_at"`
	Model        string `json:"model"`
	Status       string `json:"status,omitempty"`
	StatusCode   int    `json:"status_code,omitempty"`
	LatencyMS    *int64 `json:"latency_ms,omitempty"`
	InputTokens  *int64 `json:"input_tokens,omitempty"`
	OutputTokens *int64 `json:"output_tokens,omitempty"`
	TotalTokens  *int64 `json:"total_tokens,omitempty"`
}

// Daily is the aggregate for one UTC date and model.
type Daily struct {
	Date             string   `json:"date"`
	Model            string   `json:"model"`
	Requests         int      `json:"requests"`
	Failures         int      `json:"failures"`
	FailureRate      float64  `json:"failure_rate"`
	InputTokens      *int64   `json:"input_tokens"`
	OutputTokens     *int64   `json:"output_tokens"`
	TotalTokens      *int64   `json:"total_tokens"`
	AverageLatencyMS *float64 `json:"average_latency_ms"`
}

// Summary contains totals across all models selected by the query.
type Summary struct {
	Requests         int      `json:"requests"`
	Failures         int      `json:"failures"`
	FailureRate      float64  `json:"failure_rate"`
	InputTokens      *int64   `json:"input_tokens"`
	OutputTokens     *int64   `json:"output_tokens"`
	TotalTokens      *int64   `json:"total_tokens"`
	AverageLatencyMS *float64 `json:"average_latency_ms"`
}

// Result is returned by the trend API.
type Result struct {
	From              string   `json:"from"`
	To                string   `json:"to"`
	Model             string   `json:"model"`
	Models            []string `json:"models"`
	AvailableRequests int      `json:"available_requests"`
	Summary           Summary  `json:"summary"`
	Daily             []Daily  `json:"daily"`
}

// Query groups records by UTC day and model. Missing latency samples are
// excluded from averages; token fields remain null when no request reported them.
func Query(records []Record, from, to, model string, now time.Time) (Result, error) {
	start, end, err := dateRange(from, to, now.UTC())
	if err != nil {
		return Result{}, err
	}
	model = strings.TrimSpace(model)
	result := Result{From: start.Format(dateLayout), To: end.Format(dateLayout), Model: model, Models: []string{}, Daily: []Daily{}}
	days := make(map[string]*aggregate)
	models := make(map[string]struct{})
	total := &aggregate{}
	for _, record := range records {
		created, err := time.Parse(time.RFC3339Nano, record.CreatedAt)
		if err != nil {
			continue
		}
		created = created.UTC()
		if created.Before(start) || created.After(end.AddDate(0, 0, 1).Add(-time.Nanosecond)) {
			continue
		}
		result.AvailableRequests++
		models[record.Model] = struct{}{}
		if model != "" && record.Model != model {
			continue
		}
		day := created.Format(dateLayout)
		key := day + "\x00" + record.Model
		if days[key] == nil {
			days[key] = &aggregate{date: day, model: record.Model}
		}
		days[key].add(record)
		total.add(record)
	}
	for value := range models {
		result.Models = append(result.Models, value)
	}
	sort.Strings(result.Models)
	keys := make([]string, 0, len(days))
	for key := range days {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		result.Daily = append(result.Daily, days[key].daily())
	}
	result.Summary = total.summary()
	return result, nil
}

// NewHandler serves trends from the gateway's persisted usage history.
func NewHandler(store *usage_costs.Store) http.Handler {
	return &handler{store: store}
}

type handler struct {
	store *usage_costs.Store
}

// ServeHTTP serves GET /dashboard/api/usage-trends and its CSV export route.
func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "仅支持 GET 请求", http.StatusMethodNotAllowed)
		return
	}
	if r.URL.Path != "/dashboard/api/usage-trends" && r.URL.Path != "/dashboard/api/usage-trends/export.csv" {
		http.NotFound(w, r)
		return
	}
	result, err := Query(fromUsageRecords(h.store.Snapshot()), r.URL.Query().Get("from"), r.URL.Query().Get("to"), r.URL.Query().Get("model"), time.Now().UTC())
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "日期范围无效，请使用 YYYY-MM-DD，且开始日期不能晚于结束日期。"})
		return
	}
	if r.URL.Path == "/dashboard/api/usage-trends/export.csv" {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="usage-trends.csv"; filename*=UTF-8''`+url.PathEscape("模型用量趋势.csv"))
		if err := WriteCSV(w, result); err != nil {
			return
		}
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, result)
}

func fromUsageRecords(records []usage_costs.Record) []Record {
	result := make([]Record, len(records))
	for i, record := range records {
		result[i] = Record{
			CreatedAt: record.CreatedAt, Model: record.Model, Status: record.Status, StatusCode: record.StatusCode,
			LatencyMS: record.LatencyMS,
		}
		if record.Usage != nil {
			result[i].InputTokens = record.Usage.InputTokens
			result[i].OutputTokens = record.Usage.OutputTokens
			result[i].TotalTokens = record.Usage.TotalTokens
		}
	}
	return result
}

// WriteCSV writes the selected daily model aggregates in UTF-8 CSV format.
func WriteCSV(w http.ResponseWriter, result Result) error {
	writer := csv.NewWriter(w)
	if err := writer.Write([]string{"日期（UTC）", "模型", "调用次数", "输入令牌", "输出令牌", "总令牌", "平均耗时（毫秒）"}); err != nil {
		return fmt.Errorf("write usage trend CSV header: %w", err)
	}
	for _, row := range result.Daily {
		values := []string{row.Date, row.Model, strconv.Itoa(row.Requests), intString(row.InputTokens), intString(row.OutputTokens), intString(row.TotalTokens), floatString(row.AverageLatencyMS)}
		if err := writer.Write(values); err != nil {
			return fmt.Errorf("write usage trend CSV row: %w", err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return fmt.Errorf("flush usage trend CSV: %w", err)
	}
	return nil
}

type aggregate struct {
	date        string
	model       string
	requests    int
	failures    int
	input       int64
	inputKnown  bool
	output      int64
	outputKnown bool
	total       int64
	totalKnown  bool
	latencySum  int64
	latencyN    int64
}

func (a *aggregate) add(record Record) {
	a.requests++
	if strings.EqualFold(strings.TrimSpace(record.Status), "failed") || record.StatusCode >= http.StatusBadRequest {
		a.failures++
	}
	if record.InputTokens != nil {
		a.input += *record.InputTokens
		a.inputKnown = true
	}
	if record.OutputTokens != nil {
		a.output += *record.OutputTokens
		a.outputKnown = true
	}
	if record.TotalTokens != nil {
		a.total += *record.TotalTokens
		a.totalKnown = true
	} else if record.InputTokens != nil && record.OutputTokens != nil {
		a.total += *record.InputTokens + *record.OutputTokens
		a.totalKnown = true
	}
	if record.LatencyMS != nil {
		a.latencySum += *record.LatencyMS
		a.latencyN++
	}
}

func (a *aggregate) daily() Daily {
	return Daily{
		Date: a.date, Model: a.model, Requests: a.requests, Failures: a.failures,
		FailureRate: rate(a.failures, a.requests),
		InputTokens: intPointer(a.input, a.inputKnown), OutputTokens: intPointer(a.output, a.outputKnown),
		TotalTokens: intPointer(a.total, a.totalKnown), AverageLatencyMS: average(a.latencySum, a.latencyN),
	}
}

func (a *aggregate) summary() Summary {
	return Summary{
		Requests: a.requests, Failures: a.failures, FailureRate: rate(a.failures, a.requests),
		InputTokens: intPointer(a.input, a.inputKnown), OutputTokens: intPointer(a.output, a.outputKnown),
		TotalTokens: intPointer(a.total, a.totalKnown), AverageLatencyMS: average(a.latencySum, a.latencyN),
	}
}

func rate(numerator, denominator int) float64 {
	if denominator == 0 {
		return 0
	}
	return float64(numerator) / float64(denominator)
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
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid date %q", value)
	}
	return parsed.UTC(), nil
}

func dateAt(value time.Time) time.Time {
	return time.Date(value.Year(), value.Month(), value.Day(), 0, 0, 0, 0, time.UTC)
}

func intPointer(value int64, known bool) *int64 {
	if !known {
		return nil
	}
	return &value
}

func average(sum, count int64) *float64 {
	if count == 0 {
		return nil
	}
	value := float64(sum) / float64(count)
	return &value
}

func intString(value *int64) string {
	if value == nil {
		return ""
	}
	return strconv.FormatInt(*value, 10)
}

func floatString(value *float64) string {
	if value == nil {
		return ""
	}
	return strconv.FormatFloat(*value, 'f', 2, 64)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
