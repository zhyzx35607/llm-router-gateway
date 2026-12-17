package usage_dashboard

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
)

func TestQueryFiltersUTCDateAndModelAndSkipsUnknownLatency(t *testing.T) {
	latency := int64(120)
	input, output := int64(8), int64(3)
	records := []Record{
		{CreatedAt: "2026-12-09T23:30:00-02:00", Model: "alpha", LatencyMS: &latency, InputTokens: &input, OutputTokens: &output},
		{CreatedAt: "2026-12-10T10:00:00Z", Model: "alpha", InputTokens: &input, OutputTokens: &output},
		{CreatedAt: "2026-12-10T11:00:00Z", Model: "beta", LatencyMS: &latency},
	}
	result, err := Query(records, "2026-12-10", "2026-12-10", "alpha", time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Models) != 2 || result.Models[0] != "alpha" || result.Models[1] != "beta" {
		t.Fatalf("models = %#v", result.Models)
	}
	if result.Summary.Requests != 2 || len(result.Daily) != 1 || result.Daily[0].Model != "alpha" {
		t.Fatalf("filtered result = %#v", result)
	}
	if result.Summary.AverageLatencyMS == nil || *result.Summary.AverageLatencyMS != 120 {
		t.Fatalf("average latency = %#v", result.Summary.AverageLatencyMS)
	}
	if result.Summary.TotalTokens == nil || *result.Summary.TotalTokens != 22 {
		t.Fatalf("total tokens = %#v", result.Summary.TotalTokens)
	}
}

func TestQueryCountsFailuresBeforeAndAfterModelFilter(t *testing.T) {
	records := []Record{
		{CreatedAt: "2026-12-10T08:00:00Z", Model: "alpha", Status: " FAILED ", StatusCode: 200},
		{CreatedAt: "2026-12-10T09:00:00Z", Model: "alpha", Status: "completed", StatusCode: 503},
		{CreatedAt: "2026-12-11T08:00:00Z", Model: "alpha", Status: "completed", StatusCode: 200},
		{CreatedAt: "2026-12-11T09:00:00Z", Model: "beta", Status: "failed", StatusCode: 200},
	}
	result, err := Query(records, "2026-12-10", "2026-12-11", "alpha", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if result.AvailableRequests != 4 || result.Summary.Requests != 3 || result.Summary.Failures != 2 || result.Summary.FailureRate != 2.0/3.0 {
		t.Fatalf("filtered summary = %#v (available requests: %d)", result.Summary, result.AvailableRequests)
	}
	if len(result.Daily) != 2 || result.Daily[0].Date != "2026-12-10" || result.Daily[0].Requests != 2 || result.Daily[0].Failures != 2 || result.Daily[0].FailureRate != 1 {
		t.Fatalf("first daily aggregate = %#v", result.Daily)
	}
	if result.Daily[1].Date != "2026-12-11" || result.Daily[1].Requests != 1 || result.Daily[1].Failures != 0 || result.Daily[1].FailureRate != 0 {
		t.Fatalf("second daily aggregate = %#v", result.Daily[1])
	}
}

func TestQueryAvailableRequestsDistinguishesDateRangeFromModelMiss(t *testing.T) {
	records := []Record{{CreatedAt: "2026-12-10T08:00:00Z", Model: "alpha"}}
	filtered, err := Query(records, "2026-12-10", "2026-12-10", "beta", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if filtered.AvailableRequests != 1 || filtered.Summary.Requests != 0 || len(filtered.Daily) != 0 {
		t.Fatalf("model-filter miss = %#v", filtered)
	}

	empty, err := Query(nil, "2026-12-10", "2026-12-10", "beta", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if empty.AvailableRequests != 0 || empty.Summary.Requests != 0 || len(empty.Daily) != 0 {
		t.Fatalf("empty date range = %#v", empty)
	}
}

func TestHandlerReturnsTrendAndCSV(t *testing.T) {
	store := usage_costs.NewMemory()
	latency, input, output, total := int64(32), int64(5), int64(7), int64(12)
	if err := store.Append(usage_costs.Record{
		ID: "request-1", CreatedAt: "2026-12-10T08:00:00Z", Model: "alpha", Status: " FAILED ", LatencyMS: &latency,
		Usage: &usage_costs.Usage{InputTokens: &input, OutputTokens: &output, TotalTokens: &total},
	}); err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(store)
	request := httptest.NewRequest("GET", "/dashboard/api/usage-trends?from=2026-12-10&to=2026-12-10", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	var result Result
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode trend response: %v (%s)", err, response.Body.String())
	}
	if response.Code != 200 || result.AvailableRequests != 1 || result.Summary.Requests != 1 || result.Summary.Failures != 1 || result.Summary.FailureRate != 1 || len(result.Daily) != 1 || result.Daily[0].Failures != 1 {
		t.Fatalf("trend response = %d %#v", response.Code, result)
	}

	request = httptest.NewRequest("GET", "/dashboard/api/usage-trends/export.csv?from=2026-12-10&to=2026-12-10", nil)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != 200 || !strings.Contains(response.Body.String(), "alpha,1,5,7,12,32.00") {
		t.Fatalf("CSV response = %d %q", response.Code, response.Body.String())
	}
}
