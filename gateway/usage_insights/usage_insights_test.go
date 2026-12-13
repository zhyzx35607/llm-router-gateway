package usage_insights

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
)

func TestQueryFiltersAndSummarizesRequests(t *testing.T) {
	store := testStore(t)
	result, err := Query(store.Snapshot(), Filter{
		From: "2026-12-10", To: "2026-12-10", Model: "alpha",
	}, time.Date(2026, 12, 13, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Models) != 2 || result.Models[0] != "alpha" || result.Models[1] != "beta" {
		t.Fatalf("date-scoped models = %v", result.Models)
	}
	if result.Summary.Requests != 3 || result.Summary.Successes != 1 || result.Summary.Failures != 2 || result.Summary.SuccessRate != 1.0/3.0 {
		t.Fatalf("summary outcomes = %+v", result.Summary)
	}
	if result.Summary.AverageLatencyMS == nil || *result.Summary.AverageLatencyMS != 25 || result.Summary.MinLatencyMS == nil || *result.Summary.MinLatencyMS != 20 || result.Summary.MaxLatencyMS == nil || *result.Summary.MaxLatencyMS != 30 {
		t.Fatalf("summary latency = %+v", result.Summary)
	}
	if len(result.Requests) != 3 || result.Requests[0].ID != "fail-http" || len(result.Failures) != 2 {
		t.Fatalf("request ordering or failures = %+v", result)
	}
	if result.Requests[0].Status != StatusFailure || result.Requests[0].LatencyMS != nil {
		t.Fatalf("HTTP error mapping or missing latency = %+v", result.Requests[0])
	}

	filtered, err := Query(store.Snapshot(), Filter{
		From: "2026-12-10", To: "2026-12-10", Model: "alpha",
		Status: StatusFailure, Keyword: "PROXY",
	}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered.Requests) != 1 || filtered.Requests[0].ID != "fail-explicit" || len(filtered.Failures) != 1 {
		t.Fatalf("combined filters = %+v", filtered)
	}
}

func TestHandlerJSONAndExportsShareFilters(t *testing.T) {
	handler := NewHandler(testStore(t))
	query := url.Values{
		"from": {"2026-12-10"}, "to": {"2026-12-10"},
		"status": {StatusFailure}, "keyword": {"proxy"},
	}
	jsonResponse := serve(handler, "/dashboard/api/usage-insights?"+query.Encode())
	if jsonResponse.Code != 200 || !strings.Contains(jsonResponse.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("JSON response = %d %q", jsonResponse.Code, jsonResponse.Body.String())
	}
	var result Result
	if err := json.Unmarshal(jsonResponse.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Requests) != 1 || result.Requests[0].ID != "fail-explicit" || len(result.Failures) != 1 {
		t.Fatalf("JSON filtered result = %+v", result)
	}
	var encoded map[string]any
	if err := json.Unmarshal(jsonResponse.Body.Bytes(), &encoded); err != nil {
		t.Fatal(err)
	}
	if _, ok := encoded["summary"].(map[string]any)["average_latency_ms"]; !ok {
		t.Fatal("summary must include average_latency_ms")
	}

	csvResponse := serve(handler, "/dashboard/api/usage-insights/export.csv?"+query.Encode())
	if csvResponse.Code != 200 || !strings.Contains(csvResponse.Header().Get("Content-Type"), "text/csv") || !strings.Contains(csvResponse.Body.String(), "fail-explicit") || strings.Contains(csvResponse.Body.String(), "fail-http") {
		t.Fatalf("CSV export did not match filter: %d %q", csvResponse.Code, csvResponse.Body.String())
	}
	markdownResponse := serve(handler, "/dashboard/api/usage-insights/export.md?"+query.Encode())
	if markdownResponse.Code != 200 || !strings.Contains(markdownResponse.Header().Get("Content-Type"), "text/markdown") || !strings.Contains(markdownResponse.Body.String(), "fail-explicit") || strings.Contains(markdownResponse.Body.String(), "fail-http") {
		t.Fatalf("Markdown export did not match filter: %d %q", markdownResponse.Code, markdownResponse.Body.String())
	}
}

func TestHandlerRejectsInvalidFiltersInChinese(t *testing.T) {
	handler := NewHandler(testStore(t))
	response := serve(handler, "/dashboard/api/usage-insights?status=unknown")
	if response.Code != 400 || !strings.Contains(response.Body.String(), "状态筛选无效") {
		t.Fatalf("invalid filter response = %d %q", response.Code, response.Body.String())
	}
}

func testStore(t *testing.T) *usage_costs.Store {
	t.Helper()
	store := usage_costs.NewMemory()
	latencySuccess, latencyFailure := int64(20), int64(30)
	for _, record := range []usage_costs.Record{
		{ID: "success", CreatedAt: "2026-12-10T01:00:00Z", Model: "alpha", Status: "completed", StatusCode: 200, LatencyMS: &latencySuccess},
		{ID: "fail-explicit", CreatedAt: "2026-12-10T02:00:00Z", Model: "alpha", Provider: "proxy-x", Status: "failed", StatusCode: 200, LatencyMS: &latencyFailure},
		{ID: "fail-http", CreatedAt: "2026-12-10T03:00:00Z", Model: "alpha", Provider: "other", Status: "completed", StatusCode: 502},
		{ID: "beta-success", CreatedAt: "2026-12-10T04:00:00Z", Model: "beta", StatusCode: 204},
		{ID: "outside-utc-day", CreatedAt: "2026-12-10T00:30:00+02:00", Model: "alpha", StatusCode: 200},
	} {
		if err := store.Append(record); err != nil {
			t.Fatal(err)
		}
	}
	return store
}

func serve(handler http.Handler, target string) *httptest.ResponseRecorder {
	request := httptest.NewRequest("GET", target, nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}
