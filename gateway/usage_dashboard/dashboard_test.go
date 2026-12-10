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

func TestHandlerReturnsTrendAndCSV(t *testing.T) {
	store := usage_costs.NewMemory()
	latency, input, output, total := int64(32), int64(5), int64(7), int64(12)
	if err := store.Append(usage_costs.Record{
		ID: "request-1", CreatedAt: "2026-12-10T08:00:00Z", Model: "alpha", LatencyMS: &latency,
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
	if response.Code != 200 || result.Summary.Requests != 1 || len(result.Daily) != 1 {
		t.Fatalf("trend response = %d %#v", response.Code, result)
	}

	request = httptest.NewRequest("GET", "/dashboard/api/usage-trends/export.csv?from=2026-12-10&to=2026-12-10", nil)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != 200 || !strings.Contains(response.Body.String(), "alpha,1,5,7,12,32.00") {
		t.Fatalf("CSV response = %d %q", response.Code, response.Body.String())
	}
}
