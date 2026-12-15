// Package model_health_summary reports historical model outcomes and latency.
package model_health_summary

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
)

const (
	dateLayout = "2006-01-02"
	apiPath    = "/dashboard/api/model-health-summary"
)

// Filter selects an inclusive UTC date range and optional exact model/provider.
// Empty dates default to the last seven UTC dates, including today.
type Filter struct {
	From     string
	To       string
	Model    string
	Provider string
}

// Summary contains request outcomes and usable non-negative total latency
// samples. Latency values are null when no usable samples exist.
type Summary struct {
	Requests         int      `json:"requests"`
	Successes        int      `json:"successes"`
	Failures         int      `json:"failures"`
	SuccessRate      float64  `json:"success_rate"`
	AverageLatencyMS *float64 `json:"average_latency_ms"`
	MedianLatencyMS  *float64 `json:"median_latency_ms"`
	MinLatencyMS     *int64   `json:"min_latency_ms"`
	MaxLatencyMS     *int64   `json:"max_latency_ms"`
	LatencySamples   int      `json:"latency_samples"`
}

// ModelSummary reports outcomes and latency for one model/provider pair.
type ModelSummary struct {
	Model    string `json:"model"`
	Provider string `json:"provider"`
	Summary
	RequestIDs []string `json:"request_ids"`
}

// Result contains aggregate and per-model/provider summaries for the filter.
type Result struct {
	Summary    Summary        `json:"summary"`
	Models     []ModelSummary `json:"models"`
	RequestIDs []string       `json:"request_ids"`
}

type modelProvider struct {
	model    string
	provider string
}

type datedRecord struct {
	record  usage_costs.Record
	created time.Time
}

// Query derives summaries from persisted usage records. Request IDs are
// ordered newest first, with ID as a stable tie-breaker.
func Query(records []usage_costs.Record, filter Filter, now time.Time) (Result, error) {
	start, end, err := dateRange(filter.From, filter.To, now.UTC())
	if err != nil {
		return Result{}, err
	}
	model := strings.TrimSpace(filter.Model)
	provider := strings.TrimSpace(filter.Provider)
	groups := make(map[modelProvider][]datedRecord)
	matched := make([]datedRecord, 0)
	for _, record := range records {
		created, parseErr := time.Parse(time.RFC3339Nano, record.CreatedAt)
		if parseErr != nil {
			continue
		}
		created = created.UTC()
		if created.Before(start) || !created.Before(end.AddDate(0, 0, 1)) {
			continue
		}
		if model != "" && record.Model != model {
			continue
		}
		if provider != "" && record.Provider != provider {
			continue
		}
		item := datedRecord{record: record, created: created}
		matched = append(matched, item)
		key := modelProvider{model: record.Model, provider: record.Provider}
		groups[key] = append(groups[key], item)
	}
	sort.SliceStable(matched, func(i, j int) bool {
		if matched[i].created.Equal(matched[j].created) {
			return matched[i].record.ID < matched[j].record.ID
		}
		return matched[i].created.After(matched[j].created)
	})
	result := Result{
		Models:     make([]ModelSummary, 0, len(groups)),
		RequestIDs: make([]string, 0, len(matched)),
	}
	var total accumulator
	for _, item := range matched {
		result.RequestIDs = append(result.RequestIDs, item.record.ID)
		total.add(item.record)
	}
	result.Summary = total.summary()
	keys := make([]modelProvider, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].model == keys[j].model {
			return keys[i].provider < keys[j].provider
		}
		return keys[i].model < keys[j].model
	})
	for _, key := range keys {
		items := groups[key]
		sort.SliceStable(items, func(i, j int) bool {
			if items[i].created.Equal(items[j].created) {
				return items[i].record.ID < items[j].record.ID
			}
			return items[i].created.After(items[j].created)
		})
		ids := make([]string, 0, len(items))
		var metrics accumulator
		for _, item := range items {
			ids = append(ids, item.record.ID)
			metrics.add(item.record)
		}
		result.Models = append(result.Models, ModelSummary{
			Model: key.model, Provider: key.provider, Summary: metrics.summary(), RequestIDs: ids,
		})
	}
	return result, nil
}

// NewHandler serves JSON summaries from the usage log.
func NewHandler(store *usage_costs.Store) http.Handler {
	return &handler{store: store}
}

type handler struct {
	store *usage_costs.Store
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != apiPath {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if h.store == nil {
		writeError(w, http.StatusInternalServerError, "usage records are unavailable")
		return
	}
	query := r.URL.Query()
	result, err := Query(h.store.Snapshot(), Filter{
		From: query.Get("from"), To: query.Get("to"),
		Model: query.Get("model"), Provider: query.Get("provider"),
	}, time.Now().UTC())
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid date range, use YYYY-MM-DD with from on or before to")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(result)
}

func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message})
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
	requests   int
	successes  int
	failures   int
	latencies  []int64
	latencySum float64
	minLatency *int64
	maxLatency *int64
}

func (a *accumulator) add(record usage_costs.Record) {
	a.requests++
	if strings.EqualFold(strings.TrimSpace(record.Status), "failed") || record.StatusCode >= http.StatusBadRequest {
		a.failures++
	} else {
		a.successes++
	}
	if record.LatencyMS == nil || *record.LatencyMS < 0 {
		return
	}
	latency := *record.LatencyMS
	a.latencies = append(a.latencies, latency)
	a.latencySum += float64(latency)
	if a.minLatency == nil || latency < *a.minLatency {
		value := latency
		a.minLatency = &value
	}
	if a.maxLatency == nil || latency > *a.maxLatency {
		value := latency
		a.maxLatency = &value
	}
}

func (a accumulator) summary() Summary {
	result := Summary{
		Requests: a.requests, Successes: a.successes, Failures: a.failures,
		MinLatencyMS: a.minLatency, MaxLatencyMS: a.maxLatency,
		LatencySamples: len(a.latencies),
	}
	if a.requests > 0 {
		result.SuccessRate = float64(a.successes) / float64(a.requests)
	}
	if len(a.latencies) == 0 {
		return result
	}
	average := a.latencySum / float64(len(a.latencies))
	result.AverageLatencyMS = &average
	latencies := append([]int64(nil), a.latencies...)
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	middle := len(latencies) / 2
	median := float64(latencies[middle])
	if len(latencies)%2 == 0 {
		median = float64(latencies[middle-1])/2 + float64(latencies[middle])/2
	}
	result.MedianLatencyMS = &median
	return result
}
