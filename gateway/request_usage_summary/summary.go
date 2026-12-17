// Package request_usage_summary summarizes persisted client request usage.
package request_usage_summary

import (
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
)

const dateLayout = "2006-01-02"

// Filter selects an inclusive UTC date range and an optional exact gateway
// model alias. An empty To defaults to today in UTC. An empty From defaults to
// six dates before To, giving seven UTC dates including both endpoints.
type Filter struct {
	From  string
	To    string
	Model string
}

// Summary contains request outcomes, usable latency samples, and available
// token totals. Nil token totals mean that no valid value was recorded.
type Summary struct {
	Requests             int      `json:"requests"`
	Successes            int      `json:"successes"`
	Failures             int      `json:"failures"`
	SuccessRate          float64  `json:"success_rate"`
	AverageLatencyMS     *float64 `json:"average_latency_ms"`
	MinLatencyMS         *int64   `json:"min_latency_ms"`
	MaxLatencyMS         *int64   `json:"max_latency_ms"`
	LatencySamples       int      `json:"latency_samples"`
	InputTokens          *int64   `json:"input_tokens"`
	InputTokenRequests   int      `json:"input_token_requests"`
	OutputTokens         *int64   `json:"output_tokens"`
	OutputTokenRequests  int      `json:"output_token_requests"`
	TotalTokens          *int64   `json:"total_tokens"`
	TotalTokenRequests   int      `json:"total_token_requests"`
	CachedInputTokens    *int64   `json:"cached_input_tokens"`
	CachedTokenRequests  int      `json:"cached_token_requests"`
	UsageRequests        int      `json:"usage_requests"`
	UnknownUsageRequests int      `json:"unknown_usage_requests"`
}

// ModelSummary reports metrics for one gateway model alias.
type ModelSummary struct {
	Model string `json:"model"`
	Summary
}

// Result contains the normalized date range, aggregate metrics, and per-model
// summaries.
type Result struct {
	From    string         `json:"from"`
	To      string         `json:"to"`
	Summary Summary        `json:"summary"`
	Models  []ModelSummary `json:"models"`
}

// Query summarizes each matching saved record as one client request. Route
// attempts are intentionally not expanded. HTTP codes of 400 or greater are
// unsuccessful. With a lower HTTP code, a present status of completed is
// successful and other non-empty statuses are unsuccessful. When status is
// absent, HTTP codes from 200 through 399 are successful and all other codes,
// including a missing code, are unsuccessful.
// Token fields are summed independently when their recorded values are
// non-negative. Requests without any valid token field count as unknown usage.
func Query(records []usage_costs.Record, filter Filter, now time.Time) (Result, error) {
	start, end, err := dateRange(filter.From, filter.To, now.UTC())
	if err != nil {
		return Result{}, err
	}
	modelFilter := strings.TrimSpace(filter.Model)
	endExclusive := end.AddDate(0, 0, 1)
	groups := make(map[string]*accumulator)
	var total accumulator

	for _, record := range records {
		if modelFilter != "" && record.Model != modelFilter {
			continue
		}
		created, err := time.Parse(time.RFC3339Nano, record.CreatedAt)
		if err != nil {
			continue
		}
		created = created.UTC()
		if created.Before(start) || !created.Before(endExclusive) {
			continue
		}

		group := groups[record.Model]
		if group == nil {
			group = &accumulator{}
			groups[record.Model] = group
		}
		group.add(record)
		total.add(record)
	}

	result := Result{
		From:    start.Format(dateLayout),
		To:      end.Format(dateLayout),
		Summary: total.summary(),
		Models:  make([]ModelSummary, 0, len(groups)),
	}
	models := make([]string, 0, len(groups))
	for model := range groups {
		models = append(models, model)
	}
	sort.Strings(models)
	for _, model := range models {
		result.Models = append(result.Models, ModelSummary{Model: model, Summary: groups[model].summary()})
	}
	return result, nil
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
		return time.Time{}, time.Time{}, errors.New("起始日期不能晚于结束日期")
	}
	return start, end, nil
}

func parseDate(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}
	parsed, err := time.Parse(dateLayout, value)
	if err != nil || parsed.Format(dateLayout) != value {
		return time.Time{}, errors.New("日期必须使用 YYYY-MM-DD 格式")
	}
	return parsed.UTC(), nil
}

func dateAt(value time.Time) time.Time {
	return time.Date(value.Year(), value.Month(), value.Day(), 0, 0, 0, 0, time.UTC)
}

type accumulator struct {
	requests       int
	successes      int
	latencySum     float64
	latencySamples int
	minLatency     *int64
	maxLatency     *int64
	inputTokens    tokenAccumulator
	outputTokens   tokenAccumulator
	totalTokens    tokenAccumulator
	cachedTokens   tokenAccumulator
	usageRequests  int
	unknownUsage   int
}

func (a *accumulator) add(record usage_costs.Record) {
	a.requests++
	if successful(record.Status, record.StatusCode) {
		a.successes++
	}
	if record.LatencyMS != nil && *record.LatencyMS >= 0 {
		latency := *record.LatencyMS
		a.latencySum += float64(latency)
		a.latencySamples++
		if a.minLatency == nil || latency < *a.minLatency {
			value := latency
			a.minLatency = &value
		}
		if a.maxLatency == nil || latency > *a.maxLatency {
			value := latency
			a.maxLatency = &value
		}
	}

	usage := record.Usage
	if usage == nil {
		a.unknownUsage++
		return
	}
	inputKnown := a.inputTokens.add(usage.InputTokens)
	outputKnown := a.outputTokens.add(usage.OutputTokens)
	totalKnown := a.totalTokens.add(usage.TotalTokens)
	cachedKnown := a.cachedTokens.add(usage.CachedInputTokens)
	if inputKnown || outputKnown || totalKnown || cachedKnown {
		a.usageRequests++
	} else {
		a.unknownUsage++
	}
}

func successful(status string, statusCode int) bool {
	if statusCode >= http.StatusBadRequest {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "completed":
		return true
	case "failed":
		return false
	case "":
		return statusCode >= http.StatusOK && statusCode < 400
	default:
		return false
	}
}

type tokenAccumulator struct {
	total    *int64
	requests int
}

func (a *tokenAccumulator) add(value *int64) bool {
	if value == nil || *value < 0 {
		return false
	}
	if a.total == nil {
		total := int64(0)
		a.total = &total
	}
	*a.total += *value
	a.requests++
	return true
}

func (a accumulator) summary() Summary {
	result := Summary{
		Requests:             a.requests,
		Successes:            a.successes,
		Failures:             a.requests - a.successes,
		MinLatencyMS:         a.minLatency,
		MaxLatencyMS:         a.maxLatency,
		LatencySamples:       a.latencySamples,
		InputTokens:          a.inputTokens.total,
		InputTokenRequests:   a.inputTokens.requests,
		OutputTokens:         a.outputTokens.total,
		OutputTokenRequests:  a.outputTokens.requests,
		TotalTokens:          a.totalTokens.total,
		TotalTokenRequests:   a.totalTokens.requests,
		CachedInputTokens:    a.cachedTokens.total,
		CachedTokenRequests:  a.cachedTokens.requests,
		UsageRequests:        a.usageRequests,
		UnknownUsageRequests: a.unknownUsage,
	}
	if a.requests > 0 {
		result.SuccessRate = float64(a.successes) / float64(a.requests)
	}
	if a.latencySamples > 0 {
		average := a.latencySum / float64(a.latencySamples)
		result.AverageLatencyMS = &average
	}
	return result
}
