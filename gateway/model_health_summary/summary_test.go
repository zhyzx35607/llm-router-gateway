package model_health_summary

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/gateway/route_journey"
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

func TestQuerySummarizesFallbackAttemptsAndDeduplicatesRequestIDs(t *testing.T) {
	records := []usage_costs.Record{{
		ID: "fallback-request", CreatedAt: "2026-12-15T10:00:00Z",
		Model: "requested", Provider: "primary", Status: "completed", LatencyMS: int64Pointer(75),
		Attempts: []route_journey.Attempt{
			{Model: "route-alias", UpstreamModel: "actual-primary", Provider: "primary", Outcome: "failed", StatusCode: http.StatusBadGateway, LatencyMS: 25},
			{Model: "fallback-alias", UpstreamModel: "actual-backup", Provider: "backup", Outcome: "completed", StatusCode: http.StatusOK, LatencyMS: 50},
		},
	}}
	filter := Filter{From: "2026-12-15", To: "2026-12-15"}
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

	result, err := Query(records, filter, now)
	if err != nil {
		t.Fatalf("Query() error = %v", err)
	}
	if result.Summary.Requests != 2 || result.Summary.Successes != 1 || result.Summary.Failures != 1 || result.Summary.SuccessRate != 0.5 {
		t.Fatalf("attempt summary = %+v", result.Summary)
	}
	if result.Summary.LatencySamples != 2 || floatValue(result.Summary.AverageLatencyMS) != 37.5 || floatValue(result.Summary.MedianLatencyMS) != 37.5 || intValue(result.Summary.MinLatencyMS) != 25 || intValue(result.Summary.MaxLatencyMS) != 50 {
		t.Fatalf("attempt latency = %+v", result.Summary)
	}
	if got, want := strings.Join(result.RequestIDs, ","), "fallback-request"; got != want {
		t.Fatalf("request IDs = %q, want %q", got, want)
	}
	if len(result.Models) != 2 || result.Models[0].Model != "actual-backup" || result.Models[0].Provider != "backup" || result.Models[0].Requests != 1 || result.Models[0].Successes != 1 || intValue(result.Models[0].MinLatencyMS) != 50 || result.Models[1].Model != "actual-primary" || result.Models[1].Provider != "primary" || result.Models[1].Requests != 1 || result.Models[1].Failures != 1 || intValue(result.Models[1].MinLatencyMS) != 25 {
		t.Fatalf("attempt model summaries = %+v", result.Models)
	}
	for _, model := range result.Models {
		if len(model.RequestIDs) != 1 || model.RequestIDs[0] != "fallback-request" {
			t.Fatalf("model request IDs = %+v", model)
		}
	}

	filtered, err := Query(records, Filter{From: filter.From, To: filter.To, Provider: " backup "}, now)
	if err != nil {
		t.Fatalf("Query() with provider filter error = %v", err)
	}
	if filtered.Summary.Requests != 1 || filtered.Summary.Successes != 1 || filtered.Summary.Failures != 0 || floatValue(filtered.Summary.AverageLatencyMS) != 50 || len(filtered.Models) != 1 || filtered.Models[0].Provider != "backup" || len(filtered.RequestIDs) != 1 || filtered.RequestIDs[0] != "fallback-request" {
		t.Fatalf("provider-filtered fallback result = %+v", filtered)
	}

	filtered, err = Query(records, Filter{From: filter.From, To: filter.To, Model: "actual-backup"}, now)
	if err != nil {
		t.Fatalf("Query() with upstream model filter error = %v", err)
	}
	if filtered.Summary.Requests != 1 || len(filtered.Models) != 1 || filtered.Models[0].Model != "actual-backup" {
		t.Fatalf("upstream-model-filtered result = %+v", filtered)
	}

	filtered, err = Query(records, Filter{From: filter.From, To: filter.To, Model: "fallback-alias"}, now)
	if err != nil {
		t.Fatalf("Query() with route alias filter error = %v", err)
	}
	if filtered.Summary.Requests != 0 || len(filtered.Models) != 0 {
		t.Fatalf("route alias should not match upstream model filter = %+v", filtered)
	}
}

func TestQueryUsesLegacyRequestFieldsWhenAttemptsAreAbsent(t *testing.T) {
	legacy := usage_costs.Record{
		ID: "legacy-request", CreatedAt: "2026-12-15T10:00:00Z", Model: "legacy-model", Provider: "legacy-provider",
		Status: "failed", StatusCode: http.StatusBadGateway, LatencyMS: int64Pointer(80),
	}
	result, err := Query([]usage_costs.Record{legacy}, Filter{
		From: "2026-12-15", To: "2026-12-15", Model: "legacy-model", Provider: "legacy-provider",
	}, time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("Query() error = %v", err)
	}
	if result.Summary.Requests != 1 || result.Summary.Successes != 0 || result.Summary.Failures != 1 || floatValue(result.Summary.AverageLatencyMS) != 80 || len(result.Models) != 1 || result.Models[0].Model != "legacy-model" || result.Models[0].Provider != "legacy-provider" {
		t.Fatalf("legacy summary = %+v", result)
	}
	if len(result.RequestIDs) != 1 || result.RequestIDs[0] != "legacy-request" || len(result.Models[0].RequestIDs) != 1 || result.Models[0].RequestIDs[0] != "legacy-request" {
		t.Fatalf("legacy request IDs = %+v", result)
	}
}

func TestQueryTreatsRedirectStatusAsFailureWhenOutcomeIsMissing(t *testing.T) {
	record := usage_costs.Record{
		ID: "redirect-request", CreatedAt: "2026-12-15T10:00:00Z", Model: "redirect-model",
		Provider: "provider", StatusCode: http.StatusFound,
	}
	result, err := Query([]usage_costs.Record{record}, Filter{
		From: "2026-12-15", To: "2026-12-15",
	}, time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("Query() error = %v", err)
	}
	if result.Summary.Requests != 1 || result.Summary.Successes != 0 || result.Summary.Failures != 1 || result.Summary.SuccessRate != 0 {
		t.Fatalf("redirect status summary = %+v", result.Summary)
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
