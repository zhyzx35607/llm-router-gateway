package model_health_summary

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
)

func TestQuerySummarizesOutcomesLatencyAndRequestIDs(t *testing.T) {
	records := []usage_costs.Record{
		{ID: "older", CreatedAt: "2026-12-15T08:00:00Z", Model: "alpha", Provider: "local", Status: "completed", LatencyMS: int64Pointer(100)},
		{ID: "newer", CreatedAt: "2026-12-15T10:00:00Z", Model: "alpha", Provider: "local", Status: "FAILED", StatusCode: http.StatusBadGateway, LatencyMS: int64Pointer(200)},
		{ID: "other-provider", CreatedAt: "2026-12-15T09:00:00Z", Model: "alpha", Provider: "remote", Status: "completed"},
		{ID: "outside", CreatedAt: "2026-12-14T23:59:59Z", Model: "alpha", Provider: "local", Status: "failed", LatencyMS: int64Pointer(500)},
		{ID: "invalid-latency", CreatedAt: "2026-12-15T11:00:00Z", Model: "beta", Provider: "local", Status: "completed", LatencyMS: int64Pointer(-1)},
	}

	result, err := Query(records, Filter{From: "2026-12-15", To: "2026-12-15"}, time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("Query() error = %v", err)
	}
	if result.Summary.Requests != 4 || result.Summary.Successes != 3 || result.Summary.Failures != 1 || result.Summary.SuccessRate != 0.75 {
		t.Fatalf("summary counts = %+v", result.Summary)
	}
	if result.Summary.LatencySamples != 2 || floatValue(result.Summary.AverageLatencyMS) != 150 || floatValue(result.Summary.MedianLatencyMS) != 150 || intValue(result.Summary.MinLatencyMS) != 100 || intValue(result.Summary.MaxLatencyMS) != 200 {
		t.Fatalf("summary latency = %+v", result.Summary)
	}
	if got, want := strings.Join(result.RequestIDs, ","), "invalid-latency,newer,other-provider,older"; got != want {
		t.Fatalf("request IDs = %q, want %q", got, want)
	}
	if len(result.Models) != 3 || result.Models[0].Model != "alpha" || result.Models[0].Provider != "local" || result.Models[1].Provider != "remote" || result.Models[2].Model != "beta" {
		t.Fatalf("model/provider order = %+v", result.Models)
	}
	if got, want := strings.Join(result.Models[0].RequestIDs, ","), "newer,older"; got != want {
		t.Fatalf("group request IDs = %q, want %q", got, want)
	}

	encoded, err := json.Marshal(result.Models[0])
	if err != nil {
		t.Fatalf("marshal model summary: %v", err)
	}
	var row map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &row); err != nil {
		t.Fatalf("unmarshal model summary: %v", err)
	}
	if _, exists := row["requests"]; !exists {
		t.Fatalf("model summary metrics are nested unexpectedly: %s", encoded)
	}
}

func TestQueryFiltersByExactModelAndProvider(t *testing.T) {
	records := []usage_costs.Record{
		{ID: "match", CreatedAt: "2026-12-15T10:00:00Z", Model: "alpha", Provider: "local", Status: "completed", LatencyMS: int64Pointer(30)},
		{ID: "different-model", CreatedAt: "2026-12-15T11:00:00Z", Model: "Alpha", Provider: "local", Status: "failed"},
		{ID: "different-provider", CreatedAt: "2026-12-15T12:00:00Z", Model: "alpha", Provider: "remote", Status: "failed"},
	}
	result, err := Query(records, Filter{From: "2026-12-15", To: "2026-12-15", Model: " alpha ", Provider: " local "}, time.Time{})
	if err != nil {
		t.Fatalf("Query() error = %v", err)
	}
	if len(result.RequestIDs) != 1 || result.RequestIDs[0] != "match" || result.Summary.SuccessRate != 1 {
		t.Fatalf("filtered result = %+v", result)
	}
}

func TestQueryRejectsInvalidDateRanges(t *testing.T) {
	for _, filter := range []Filter{
		{From: "2026-02-30", To: "2026-03-01"},
		{From: "2026-03-02", To: "2026-03-01"},
	} {
		if _, err := Query(nil, filter, time.Time{}); err == nil {
			t.Fatalf("Query(%+v) error = nil", filter)
		}
	}
}

func TestHandlerReturnsFilteredPersistedSummaryAndBadDate(t *testing.T) {
	store := usage_costs.NewMemory()
	for _, record := range []usage_costs.Record{
		{ID: "first", CreatedAt: "2026-12-15T08:00:00Z", Model: "alpha", Provider: "local", Status: "completed", LatencyMS: int64Pointer(40)},
		{ID: "second", CreatedAt: "2026-12-15T10:00:00Z", Model: "alpha", Provider: "local", Status: "failed", StatusCode: http.StatusBadGateway, LatencyMS: int64Pointer(60)},
		{ID: "other", CreatedAt: "2026-12-15T11:00:00Z", Model: "beta", Provider: "remote", Status: "completed"},
	} {
		if err := store.Append(record); err != nil {
			t.Fatalf("Append(%q): %v", record.ID, err)
		}
	}
	handler := NewHandler(store)
	request := httptest.NewRequest(http.MethodGet, apiPath+"?from=2026-12-15&to=2026-12-15&model=alpha&provider=local", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("response code = %d, body = %s", response.Code, response.Body)
	}
	var result Result
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result.Summary.Requests != 2 || result.Summary.Failures != 1 || len(result.RequestIDs) != 2 || result.RequestIDs[0] != "second" || len(result.Models) != 1 {
		t.Fatalf("response result = %+v", result)
	}

	badDate := httptest.NewRecorder()
	handler.ServeHTTP(badDate, httptest.NewRequest(http.MethodGet, apiPath+"?from=not-a-date", nil))
	if badDate.Code != http.StatusBadRequest {
		t.Fatalf("invalid-date response code = %d, body = %s", badDate.Code, badDate.Body)
	}
}

func int64Pointer(value int64) *int64 { return &value }

func intValue(value *int64) int64 {
	if value == nil {
		return -1
	}
	return *value
}

func floatValue(value *float64) float64 {
	if value == nil {
		return -1
	}
	return *value
}
