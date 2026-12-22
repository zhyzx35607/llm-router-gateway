package usage_insights

import (
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/gateway/route_journey"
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
	if result.Summary.AverageFirstTokenMS == nil || *result.Summary.AverageFirstTokenMS != 20 || result.Summary.MinFirstTokenMS == nil || *result.Summary.MinFirstTokenMS != 10 || result.Summary.MaxFirstTokenMS == nil || *result.Summary.MaxFirstTokenMS != 30 {
		t.Fatalf("summary first-token latency = %+v", result.Summary)
	}
	if len(result.FirstTokenByModel) != 1 || result.FirstTokenByModel[0].Model != "alpha" || result.FirstTokenByModel[0].FirstTokenSamples != 2 || result.FirstTokenByModel[0].MedianFirstTokenMS == nil || *result.FirstTokenByModel[0].MedianFirstTokenMS != 20 {
		t.Fatalf("model first-token summary = %+v", result.FirstTokenByModel)
	}
	if len(result.LatencyByModel) != 1 || result.LatencyByModel[0].Model != "alpha" || result.LatencyByModel[0].LatencySamples != 2 || result.LatencyByModel[0].MedianLatencyMS == nil || *result.LatencyByModel[0].MedianLatencyMS != 25 {
		t.Fatalf("model total-latency summary = %+v", result.LatencyByModel)
	}
	if len(result.Requests) != 3 || result.Requests[0].ID != "fail-http" || len(result.Failures) != 2 {
		t.Fatalf("request ordering or failures = %+v", result)
	}
	if result.Requests[0].Status != StatusFailure || result.Requests[0].LatencyMS != nil || result.Requests[0].FirstTokenMS != nil || result.Requests[0].OutputDurationMS != nil {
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
	if len(filtered.FirstTokenByModel) != 1 || filtered.FirstTokenByModel[0].FirstTokenSamples != 2 || filtered.FirstTokenByModel[0].MedianFirstTokenMS == nil || *filtered.FirstTokenByModel[0].MedianFirstTokenMS != 20 {
		t.Fatalf("model first-token summary should ignore status and keyword filters: %+v", filtered.FirstTokenByModel)
	}
	if len(filtered.LatencyByModel) != 1 || filtered.LatencyByModel[0].LatencySamples != 2 || filtered.LatencyByModel[0].MedianLatencyMS == nil || *filtered.LatencyByModel[0].MedianLatencyMS != 25 {
		t.Fatalf("model total-latency summary should ignore status and keyword filters: %+v", filtered.LatencyByModel)
	}

	unfiltered, err := Query(store.Snapshot(), Filter{From: "2026-12-10", To: "2026-12-10"}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(unfiltered.FirstTokenByModel) != 2 || unfiltered.FirstTokenByModel[0].Model != "alpha" || unfiltered.FirstTokenByModel[1].Model != "beta" || unfiltered.FirstTokenByModel[1].FirstTokenSamples != 0 || unfiltered.FirstTokenByModel[1].MedianFirstTokenMS != nil {
		t.Fatalf("model first-token summaries without samples = %+v", unfiltered.FirstTokenByModel)
	}
	if len(unfiltered.LatencyByModel) != 2 || unfiltered.LatencyByModel[0].Model != "alpha" || unfiltered.LatencyByModel[1].Model != "beta" || unfiltered.LatencyByModel[1].LatencySamples != 0 || unfiltered.LatencyByModel[1].MedianLatencyMS != nil {
		t.Fatalf("model total-latency summaries without samples = %+v", unfiltered.LatencyByModel)
	}
}

func TestRequestErrorSummaryUsesOnlySafeFailureDetails(t *testing.T) {
	for _, test := range []struct {
		name       string
		status     string
		statusCode int
		attempts   []route_journey.Attempt
		want       string
	}{
		{
			name: "network failure", status: "failed", statusCode: 502,
			attempts: []route_journey.Attempt{{Outcome: "failed", Reason: "上游网络请求失败"}},
			want:     "上游网络请求失败",
		},
		{
			name: "response read failure", status: "failed", statusCode: 200,
			attempts: []route_journey.Attempt{{Outcome: "failed", StatusCode: 200, Reason: "上游响应读取失败"}},
			want:     "上游响应读取失败",
		},
		{
			name: "HTTP status from attempt", status: "failed", statusCode: 502,
			attempts: []route_journey.Attempt{{Outcome: "failed", StatusCode: 429, Reason: "上游返回 HTTP 429"}},
			want:     "上游返回 HTTP 429",
		},
		{
			name: "HTTP status without raw reason", status: "failed", statusCode: 502,
			attempts: []route_journey.Attempt{{Outcome: "failed", StatusCode: 503, Reason: "response body: sk-private-secret"}},
			want:     "上游返回 HTTP 503",
		},
		{
			name: "unknown reason", status: "failed", statusCode: 200,
			attempts: []route_journey.Attempt{{Outcome: "failed", StatusCode: 200, Reason: "response body: sk-private-secret"}},
			want:     "请求失败",
		},
		{
			name: "known reason with unsafe suffix", status: "failed", statusCode: 200,
			attempts: []route_journey.Attempt{{Outcome: "failed", StatusCode: 200, Reason: "上游响应读取失败: sk-private-secret"}},
			want:     "请求失败",
		},
		{
			name: "HTTP reason without valid numeric status", status: "failed", statusCode: 200,
			attempts: []route_journey.Attempt{{Outcome: "failed", StatusCode: 600, Reason: "上游返回 HTTP 503: sk-private-secret"}},
			want:     "请求失败",
		},
		{
			name: "latest failed attempt", status: "failed", statusCode: 200,
			attempts: []route_journey.Attempt{
				{Outcome: "failed", Reason: "上游网络请求失败"},
				{Outcome: "failed", Reason: "上游响应读取失败"},
			},
			want: "上游响应读取失败",
		},
		{
			name: "latest unknown failure does not reuse older reason", status: "failed", statusCode: 200,
			attempts: []route_journey.Attempt{
				{Outcome: "failed", Reason: "上游网络请求失败"},
				{Outcome: "failed", Reason: "sk-private-secret"},
			},
			want: "请求失败",
		},
		{
			name: "successful fallback", status: "completed", statusCode: 200,
			attempts: []route_journey.Attempt{{Outcome: "failed", Reason: "上游网络请求失败"}, {Outcome: "completed", StatusCode: 200}},
		},
		{name: "HTTP failure without attempts", status: "completed", statusCode: 502, want: "上游返回 HTTP 502"},
		{name: "legacy failure without attempts", status: "failed", statusCode: 200, want: "请求失败"},
		{name: "out of range HTTP status", status: "failed", statusCode: 600, want: "请求失败"},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := requestFromRecord(usage_costs.Record{
				Status: test.status, StatusCode: test.statusCode, Attempts: test.attempts,
			})
			if request.ErrorSummary != test.want {
				t.Fatalf("error summary = %q, want %q", request.ErrorSummary, test.want)
			}
		})
	}
}

func TestQueryMatchesSafeErrorSummary(t *testing.T) {
	result, err := Query(testStore(t).Snapshot(), Filter{
		From: "2026-12-10", To: "2026-12-10", Keyword: "上游响应读取失败",
	}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Requests) != 1 || result.Requests[0].ID != "fail-explicit" || result.Requests[0].ErrorSummary != "上游响应读取失败" {
		t.Fatalf("error-summary keyword filter = %+v", result.Requests)
	}
}

func TestSummarizeModelFirstTokensUsesMedian(t *testing.T) {
	for _, test := range []struct {
		name     string
		values   []int64
		samples  int
		medianMS *float64
	}{
		{name: "odd sample count", values: []int64{10, 100, 30}, samples: 3, medianMS: floatPointer(30)},
		{name: "even sample count", values: []int64{10, 30}, samples: 2, medianMS: floatPointer(20)},
		{name: "no samples", values: nil, samples: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := summarizeModelFirstTokens("alpha", test.values)
			if got.FirstTokenSamples != test.samples {
				t.Fatalf("sample count = %d, want %d", got.FirstTokenSamples, test.samples)
			}
			if test.medianMS == nil {
				if got.MedianFirstTokenMS != nil {
					t.Fatalf("median = %v, want nil", *got.MedianFirstTokenMS)
				}
				return
			}
			if got.MedianFirstTokenMS == nil || *got.MedianFirstTokenMS != *test.medianMS {
				t.Fatalf("median = %v, want %v", got.MedianFirstTokenMS, *test.medianMS)
			}
		})
	}
}

func TestSummarizeModelLatenciesUsesMedian(t *testing.T) {
	for _, test := range []struct {
		name     string
		values   []int64
		samples  int
		medianMS *float64
	}{
		{name: "odd sample count", values: []int64{10, 100, 30}, samples: 3, medianMS: floatPointer(30)},
		{name: "even sample count", values: []int64{10, 30}, samples: 2, medianMS: floatPointer(20)},
		{name: "no samples", values: nil, samples: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := summarizeModelLatencies("alpha", test.values)
			if got.LatencySamples != test.samples {
				t.Fatalf("sample count = %d, want %d", got.LatencySamples, test.samples)
			}
			if test.medianMS == nil {
				if got.MedianLatencyMS != nil {
					t.Fatalf("median = %v, want nil", *got.MedianLatencyMS)
				}
				return
			}
			if got.MedianLatencyMS == nil || *got.MedianLatencyMS != *test.medianMS {
				t.Fatalf("median = %v, want %v", got.MedianLatencyMS, *test.medianMS)
			}
		})
	}
}

func TestModelTimingSummariesKeepMissingMeasurementsNull(t *testing.T) {
	latencyNonStream, latencyEmptyStream := int64(12), int64(20)
	result, err := Query([]usage_costs.Record{
		{ID: "legacy", CreatedAt: "2026-12-10T01:00:00Z", Model: "gamma", Status: "completed", StatusCode: 200},
		{ID: "non-stream", CreatedAt: "2026-12-10T02:00:00Z", Model: "gamma", Status: "completed", StatusCode: 200, LatencyMS: &latencyNonStream},
		{ID: "empty-stream-failure", CreatedAt: "2026-12-10T03:00:00Z", Model: "gamma", Status: "failed", StatusCode: 502, LatencyMS: &latencyEmptyStream},
	}, Filter{From: "2026-12-10", To: "2026-12-10", Model: "gamma"}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.FirstTokenByModel) != 1 || result.FirstTokenByModel[0].FirstTokenSamples != 0 || result.FirstTokenByModel[0].MedianFirstTokenMS != nil {
		t.Fatalf("missing first-token measurements should remain unavailable: %+v", result.FirstTokenByModel)
	}
	if len(result.LatencyByModel) != 1 || result.LatencyByModel[0].LatencySamples != 2 || result.LatencyByModel[0].MedianLatencyMS == nil || *result.LatencyByModel[0].MedianLatencyMS != 16 {
		t.Fatalf("valid total-latency measurements = %+v", result.LatencyByModel)
	}
}

func TestHandlerJSONAndExportsShareFilters(t *testing.T) {
	handler := NewHandler(testStore(t))
	query := url.Values{
		"from": {"2026-12-10"}, "to": {"2026-12-10"},
		"model": {"alpha"}, "status": {StatusFailure}, "keyword": {"proxy"},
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
	if strings.Contains(jsonResponse.Body.String(), `"attempts"`) || strings.Contains(jsonResponse.Body.String(), "upstream-alpha") {
		t.Fatalf("JSON response should omit route attempts: %q", jsonResponse.Body.String())
	}
	if result.Requests[0].ErrorSummary != "上游响应读取失败" || encoded["requests"].([]any)[0].(map[string]any)["error_summary"] != "上游响应读取失败" {
		t.Fatalf("JSON error summary = %q", jsonResponse.Body.String())
	}
	if _, ok := encoded["summary"].(map[string]any)["average_latency_ms"]; !ok {
		t.Fatal("summary must include average_latency_ms")
	}
	encodedSummary := encoded["summary"].(map[string]any)
	if encodedSummary["average_first_token_ms"] != float64(30) || encodedSummary["min_first_token_ms"] != float64(30) || encodedSummary["max_first_token_ms"] != float64(30) {
		t.Fatalf("JSON first-token summary = %#v", encodedSummary)
	}
	if got := result.Requests[0].FirstTokenMS; got == nil || *got != 30 {
		t.Fatalf("JSON first-token request latency = %v", got)
	}
	if len(result.FirstTokenByModel) != 1 || result.FirstTokenByModel[0].Model != "alpha" || result.FirstTokenByModel[0].FirstTokenSamples != 2 || result.FirstTokenByModel[0].MedianFirstTokenMS == nil || *result.FirstTokenByModel[0].MedianFirstTokenMS != 20 {
		t.Fatalf("JSON model first-token summary = %+v", result.FirstTokenByModel)
	}
	if len(result.LatencyByModel) != 1 || result.LatencyByModel[0].Model != "alpha" || result.LatencyByModel[0].LatencySamples != 2 || result.LatencyByModel[0].MedianLatencyMS == nil || *result.LatencyByModel[0].MedianLatencyMS != 25 {
		t.Fatalf("JSON model total-latency summary = %+v", result.LatencyByModel)
	}

	csvResponse := serve(handler, "/dashboard/api/usage-insights/export.csv?"+query.Encode())
	if csvResponse.Code != 200 || !strings.Contains(csvResponse.Header().Get("Content-Type"), "text/csv") || !strings.Contains(csvResponse.Body.String(), "首 Token 等待（毫秒）") || !strings.Contains(csvResponse.Body.String(), "首字后输出耗时（毫秒）") || !strings.Contains(csvResponse.Body.String(), "fail-explicit") || !strings.Contains(csvResponse.Body.String(), ",30,") || strings.Contains(csvResponse.Body.String(), "fail-http") {
		t.Fatalf("CSV export did not match filter: %d %q", csvResponse.Code, csvResponse.Body.String())
	}
	csvRows, err := csv.NewReader(strings.NewReader(csvResponse.Body.String())).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(csvRows) != 2 || len(csvRows[0]) != 10 || csvRows[0][9] != "错误摘要" || csvRows[1][9] != "上游响应读取失败" {
		t.Fatalf("CSV error summary = %v", csvRows)
	}
	markdownResponse := serve(handler, "/dashboard/api/usage-insights/export.md?"+query.Encode())
	if markdownResponse.Code != 200 || !strings.Contains(markdownResponse.Header().Get("Content-Type"), "text/markdown") || !strings.Contains(markdownResponse.Body.String(), "平均首 Token 延迟：30.00 ms") || !strings.Contains(markdownResponse.Body.String(), "首 Token 等待（毫秒）") || !strings.Contains(markdownResponse.Body.String(), "首字后输出耗时（毫秒）") || !strings.Contains(markdownResponse.Body.String(), "fail-explicit") || !strings.Contains(markdownResponse.Body.String(), "| fail-explicit | 2026-12-10T02:00:00Z | alpha | proxy-x | failure | 200 | 30 | 30 | 0 |") || strings.Contains(markdownResponse.Body.String(), "fail-http") {
		t.Fatalf("Markdown export did not match filter: %d %q", markdownResponse.Code, markdownResponse.Body.String())
	}
	for _, body := range []string{csvResponse.Body.String(), markdownResponse.Body.String()} {
		if strings.Contains(body, "upstream-alpha") {
			t.Fatalf("export should omit route attempts: %q", body)
		}
	}
}

func TestHandlerErrorSummaryDoesNotExposeUnknownReasons(t *testing.T) {
	store := usage_costs.NewMemory()
	if err := store.Append(usage_costs.Record{
		ID: "unsafe-failure", CreatedAt: "2026-12-10T01:00:00Z", Model: "alpha", Status: "failed", StatusCode: 200,
		Attempts: []route_journey.Attempt{{
			Outcome: "failed", StatusCode: 200,
			Reason: "上游响应读取失败: response body with sk-private-secret",
		}},
	}); err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(store)
	for _, path := range []string{apiPath, exportCSV} {
		t.Run(path, func(t *testing.T) {
			response := serve(handler, path+"?from=2026-12-10&to=2026-12-10")
			if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "请求失败") {
				t.Fatalf("safe failure summary = %d %q", response.Code, response.Body.String())
			}
			for _, marker := range []string{"response body", "sk-private-secret", "上游响应读取失败"} {
				if strings.Contains(response.Body.String(), marker) {
					t.Fatalf("response exposed %q: %q", marker, response.Body.String())
				}
			}
			filtered := serve(handler, path+"?from=2026-12-10&to=2026-12-10&keyword=sk-private-secret")
			if filtered.Code != http.StatusOK || strings.Contains(filtered.Body.String(), "unsafe-failure") {
				t.Fatalf("keyword matched unsafe reason: %d %q", filtered.Code, filtered.Body.String())
			}
		})
	}
}

func TestHandlerModelSummariesPreserveMissingValuesAsNull(t *testing.T) {
	handler := NewHandler(testStore(t))
	response := serve(handler, "/dashboard/api/usage-insights?from=2026-12-10&to=2026-12-10&model=beta")
	if response.Code != http.StatusOK {
		t.Fatalf("JSON response = %d %q", response.Code, response.Body.String())
	}
	var result struct {
		FirstTokenByModel []struct {
			Median  json.RawMessage `json:"median_first_token_ms"`
			Samples int             `json:"first_token_samples"`
		} `json:"first_token_by_model"`
		LatencyByModel []struct {
			Median  json.RawMessage `json:"median_latency_ms"`
			Samples int             `json:"latency_samples"`
		} `json:"latency_by_model"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.FirstTokenByModel) != 1 || result.FirstTokenByModel[0].Samples != 0 || string(result.FirstTokenByModel[0].Median) != "null" {
		t.Fatalf("missing first-token summary should encode null and zero samples: %+v", result.FirstTokenByModel)
	}
	if len(result.LatencyByModel) != 1 || result.LatencyByModel[0].Samples != 0 || string(result.LatencyByModel[0].Median) != "null" {
		t.Fatalf("missing total-latency summary should encode null and zero samples: %+v", result.LatencyByModel)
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
	firstTokenSuccess, firstTokenFailure, firstTokenNegative := int64(10), int64(30), int64(-1)
	outputDurationFailure := int64(0)
	for _, record := range []usage_costs.Record{
		{ID: "success", CreatedAt: "2026-12-10T01:00:00Z", Model: "alpha", Status: "completed", StatusCode: 200, LatencyMS: &latencySuccess, FirstTokenMS: &firstTokenSuccess},
		{
			ID: "fail-explicit", CreatedAt: "2026-12-10T02:00:00Z", Model: "alpha", Provider: "proxy-x",
			Status: "failed", StatusCode: 200, LatencyMS: &latencyFailure, FirstTokenMS: &firstTokenFailure, OutputDurationMS: &outputDurationFailure,
			Attempts: []route_journey.Attempt{{
				Model: "alpha", Provider: "proxy-x", UpstreamModel: "upstream-alpha",
				LatencyMS: 27, StatusCode: 200, Outcome: "failed", Reason: "上游响应读取失败",
			}},
		},
		{ID: "fail-http", CreatedAt: "2026-12-10T03:00:00Z", Model: "alpha", Provider: "other", Status: "completed", StatusCode: 502, FirstTokenMS: &firstTokenNegative},
		{ID: "beta-success", CreatedAt: "2026-12-10T04:00:00Z", Model: "beta", StatusCode: 204},
		{ID: "outside-utc-day", CreatedAt: "2026-12-10T00:30:00+02:00", Model: "alpha", StatusCode: 200},
	} {
		if err := store.Append(record); err != nil {
			t.Fatal(err)
		}
	}
	return store
}

func floatPointer(value float64) *float64 {
	return &value
}

func serve(handler http.Handler, target string) *httptest.ResponseRecorder {
	request := httptest.NewRequest("GET", target, nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}
