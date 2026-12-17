package request_usage_summary

import (
	"testing"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/gateway/route_journey"
	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
)

func TestQueryUsesInclusiveUTCDateRangeAndSortsModels(t *testing.T) {
	latency := int64(30)
	records := []usage_costs.Record{
		{CreatedAt: "2026-12-17T23:59:59.999999999Z", Model: "zeta", Status: "completed", LatencyMS: &latency},
		{CreatedAt: "2026-12-11T00:00:00Z", Model: "alpha", StatusCode: 200},
		{CreatedAt: "2026-12-10T23:59:59.999999999Z", Model: "outside-before", StatusCode: 200},
		{CreatedAt: "2026-12-18T00:00:00Z", Model: "outside-after", StatusCode: 200},
		{CreatedAt: "2026-12-11T01:00:00+02:00", Model: "outside-before-offset", StatusCode: 200},
		{CreatedAt: "2026-12-18T00:59:59+01:00", Model: "zeta", StatusCode: 200},
		{CreatedAt: "not-a-timestamp", Model: "invalid", StatusCode: 200},
	}

	result, err := Query(records, Filter{From: "2026-12-11", To: "2026-12-17"}, time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("Query returned an error: %v", err)
	}
	if result.From != "2026-12-11" || result.To != "2026-12-17" {
		t.Fatalf("date range = %q through %q, want 2026-12-11 through 2026-12-17", result.From, result.To)
	}
	if result.Summary.Requests != 3 {
		t.Fatalf("request count = %d, want 3", result.Summary.Requests)
	}
	if len(result.Models) != 2 || result.Models[0].Model != "alpha" || result.Models[1].Model != "zeta" {
		t.Fatalf("models are not sorted as expected: %#v", result.Models)
	}
}

func TestQueryDefaultsToLastSevenUTCDateAndFiltersModel(t *testing.T) {
	records := []usage_costs.Record{
		{CreatedAt: "2026-12-11T00:00:00Z", Model: "wanted"},
		{CreatedAt: "2026-12-17T23:59:59Z", Model: "wanted"},
		{CreatedAt: "2026-12-10T23:59:59Z", Model: "wanted"},
		{CreatedAt: "2026-12-17T12:00:00Z", Model: "other"},
	}

	result, err := Query(records, Filter{Model: " wanted "}, time.Date(2026, 12, 17, 23, 30, 0, 0, time.FixedZone("UTC+2", 2*60*60)))
	if err != nil {
		t.Fatalf("Query returned an error: %v", err)
	}
	if result.From != "2026-12-11" || result.To != "2026-12-17" {
		t.Fatalf("default date range = %q through %q, want 2026-12-11 through 2026-12-17", result.From, result.To)
	}
	if result.Summary.Requests != 2 || len(result.Models) != 1 || result.Models[0].Model != "wanted" {
		t.Fatalf("unexpected filtered result: %#v", result)
	}
}

func TestQueryResolvesSingleSidedDateDefaultsInUTC(t *testing.T) {
	now := time.Date(2026, 12, 17, 0, 30, 0, 0, time.FixedZone("UTC+2", 2*60*60))
	tests := []struct {
		name   string
		filter Filter
		from   string
		to     string
	}{
		{name: "neither date", from: "2026-12-10", to: "2026-12-16"},
		{name: "from only", filter: Filter{From: "2026-12-12"}, from: "2026-12-12", to: "2026-12-16"},
		{name: "to only", filter: Filter{To: "2026-12-10"}, from: "2026-12-04", to: "2026-12-10"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := Query(nil, test.filter, now)
			if err != nil {
				t.Fatalf("Query returned an error: %v", err)
			}
			if result.From != test.from || result.To != test.to {
				t.Fatalf("date range = %q through %q, want %q through %q", result.From, result.To, test.from, test.to)
			}
		})
	}
}

func TestQueryCountsRequestsAndHandlesMissingLatencyAndUsage(t *testing.T) {
	zero := int64(0)
	latency20 := int64(20)
	latencyNegative := int64(-4)
	input := int64(12)
	output := int64(0)
	totalNegative := int64(-1)
	cached := int64(3)
	allInvalid := int64(-2)

	records := []usage_costs.Record{
		{
			CreatedAt: "2026-12-17T10:00:00Z", Model: "alias", Status: " completed ", StatusCode: 200,
			LatencyMS: &zero,
			Usage:     &usage_costs.Usage{InputTokens: &input, OutputTokens: &output, TotalTokens: &totalNegative},
			Attempts:  []route_journey.Attempt{{Outcome: "failed", StatusCode: 500}},
		},
		{
			CreatedAt: "2026-12-17T11:00:00Z", Model: "alias", Status: "failed", StatusCode: 200,
			LatencyMS: &latency20,
			Usage:     &usage_costs.Usage{CachedInputTokens: &cached},
		},
		{
			CreatedAt: "2026-12-17T12:00:00Z", Model: "alias", Status: "queued", StatusCode: 200,
			LatencyMS: &latencyNegative,
			Usage:     &usage_costs.Usage{InputTokens: &allInvalid},
		},
		{CreatedAt: "2026-12-17T13:00:00Z", Model: "alias", StatusCode: 399, Usage: nil},
		{CreatedAt: "2026-12-17T14:00:00Z", Model: "alias", StatusCode: 400, Usage: &usage_costs.Usage{}},
		{CreatedAt: "2026-12-17T15:00:00Z", Model: "alias", StatusCode: 0, Usage: nil},
	}

	result, err := Query(records, Filter{From: "2026-12-17", To: "2026-12-17"}, time.Now())
	if err != nil {
		t.Fatalf("Query returned an error: %v", err)
	}
	summary := result.Summary
	if summary.Requests != 6 || summary.Successes != 2 || summary.Failures != 4 || summary.SuccessRate != 1.0/3.0 {
		t.Fatalf("unexpected outcomes: %#v", summary)
	}
	if summary.LatencySamples != 2 || summary.AverageLatencyMS == nil || *summary.AverageLatencyMS != 10 || summary.MinLatencyMS == nil || *summary.MinLatencyMS != 0 || summary.MaxLatencyMS == nil || *summary.MaxLatencyMS != 20 {
		t.Fatalf("unexpected latency metrics: %#v", summary)
	}
	if summary.InputTokens == nil || *summary.InputTokens != 12 || summary.InputTokenRequests != 1 {
		t.Fatalf("unexpected input token metrics: %#v", summary)
	}
	if summary.OutputTokens == nil || *summary.OutputTokens != 0 || summary.OutputTokenRequests != 1 {
		t.Fatalf("unexpected output token metrics: %#v", summary)
	}
	if summary.TotalTokens != nil || summary.TotalTokenRequests != 0 {
		t.Fatalf("negative total token value should not be counted: %#v", summary)
	}
	if summary.CachedInputTokens == nil || *summary.CachedInputTokens != 3 || summary.CachedTokenRequests != 1 {
		t.Fatalf("unexpected cached token metrics: %#v", summary)
	}
	if summary.UsageRequests != 2 || summary.UnknownUsageRequests != 4 {
		t.Fatalf("unexpected usage availability metrics: %#v", summary)
	}
	if len(result.Models) != 1 || result.Models[0].Requests != 6 {
		t.Fatalf("attempts were counted separately or model summary missing: %#v", result.Models)
	}
}

func TestQueryClassifiesRequestStatus(t *testing.T) {
	tests := []struct {
		name       string
		status     string
		statusCode int
		successes  int
	}{
		{name: "completed", status: "completed", statusCode: 200, successes: 1},
		{name: "completed legacy code", status: " COMPLETED ", successes: 1},
		{name: "completed redirect", status: "completed", statusCode: 302, successes: 1},
		{name: "completed HTTP error", status: "completed", statusCode: 503},
		{name: "completed bad request", status: "completed", statusCode: 400},
		{name: "failed with successful HTTP", status: "failed", statusCode: 200},
		{name: "failed normalized", status: " FAILED ", statusCode: 399},
		{name: "unknown with successful HTTP", status: "queued", statusCode: 200},
		{name: "missing status with successful HTTP", statusCode: 200, successes: 1},
		{name: "blank status with redirect HTTP", status: " \t ", statusCode: 399, successes: 1},
		{name: "missing status and HTTP code"},
		{name: "missing status informational HTTP", statusCode: 199},
		{name: "missing status failed HTTP", statusCode: 400},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			records := []usage_costs.Record{{
				CreatedAt: "2026-12-17T00:00:00Z", Model: "alias", Status: test.status, StatusCode: test.statusCode,
			}}
			result, err := Query(records, Filter{From: "2026-12-17", To: "2026-12-17"}, time.Now())
			if err != nil {
				t.Fatalf("Query returned an error: %v", err)
			}
			summary := result.Summary
			if summary.Requests != 1 || summary.Successes != test.successes || summary.Failures != 1-test.successes || summary.SuccessRate != float64(test.successes) {
				t.Fatalf("unexpected outcomes: %#v", summary)
			}
		})
	}
}

func TestQueryGroupsTopLevelGatewayAliasAcrossProviders(t *testing.T) {
	records := []usage_costs.Record{
		{
			CreatedAt: "2026-12-17T00:00:00Z", Model: "alpha", Provider: "first", Status: "completed",
			Attempts: []route_journey.Attempt{
				{Model: "attempt-only", Provider: "fallback", UpstreamModel: "upstream", Outcome: "failed"},
				{Model: "alpha", Provider: "first", UpstreamModel: "upstream", Outcome: "completed"},
			},
		},
		{
			CreatedAt: "2026-12-17T01:00:00Z", Model: "alpha", Provider: "second", Status: "completed",
			Attempts: []route_journey.Attempt{{Model: "alpha", Provider: "second", UpstreamModel: "upstream", Outcome: "completed"}},
		},
		{
			CreatedAt: "2026-12-17T02:00:00Z", Model: "beta", Provider: "first", Status: "completed",
			Attempts: []route_journey.Attempt{{Model: "beta", Provider: "first", UpstreamModel: "upstream", Outcome: "completed"}},
		},
	}
	result, err := Query(records, Filter{From: "2026-12-17", To: "2026-12-17"}, time.Now())
	if err != nil {
		t.Fatalf("Query returned an error: %v", err)
	}
	if result.Summary.Requests != 3 || len(result.Models) != 2 {
		t.Fatalf("unexpected top-level counts: %#v", result)
	}
	if result.Models[0].Model != "alpha" || result.Models[0].Requests != 2 || result.Models[1].Model != "beta" || result.Models[1].Requests != 1 {
		t.Fatalf("unexpected gateway model groups: %#v", result.Models)
	}
}

func TestQueryCountsTotalTokensIndependently(t *testing.T) {
	negative := int64(-1)
	total := int64(42)
	records := []usage_costs.Record{{
		CreatedAt: "2026-12-17T00:00:00Z", Model: "alias",
		Usage: &usage_costs.Usage{OutputTokens: &negative, TotalTokens: &total},
	}}
	result, err := Query(records, Filter{From: "2026-12-17", To: "2026-12-17"}, time.Now())
	if err != nil {
		t.Fatalf("Query returned an error: %v", err)
	}
	summary := result.Summary
	if summary.InputTokens != nil || summary.InputTokenRequests != 0 || summary.OutputTokens != nil || summary.OutputTokenRequests != 0 || summary.CachedInputTokens != nil || summary.CachedTokenRequests != 0 {
		t.Fatalf("unavailable token fields should stay unknown: %#v", summary)
	}
	if summary.TotalTokens == nil || *summary.TotalTokens != total || summary.TotalTokenRequests != 1 || summary.UsageRequests != 1 || summary.UnknownUsageRequests != 0 {
		t.Fatalf("unexpected independent total token metrics: %#v", summary)
	}
}

func TestQueryLeavesUnavailableMetricsNil(t *testing.T) {
	records := []usage_costs.Record{{CreatedAt: "2026-12-17T00:00:00Z", Model: "alias", Usage: &usage_costs.Usage{}}}
	result, err := Query(records, Filter{From: "2026-12-17", To: "2026-12-17"}, time.Now())
	if err != nil {
		t.Fatalf("Query returned an error: %v", err)
	}
	if result.Summary.AverageLatencyMS != nil || result.Summary.MinLatencyMS != nil || result.Summary.MaxLatencyMS != nil {
		t.Fatalf("latency metrics should be nil without samples: %#v", result.Summary)
	}
	if result.Summary.InputTokens != nil || result.Summary.OutputTokens != nil || result.Summary.TotalTokens != nil || result.Summary.CachedInputTokens != nil {
		t.Fatalf("token totals should be nil without valid fields: %#v", result.Summary)
	}
	if result.Summary.UnknownUsageRequests != 1 || result.Summary.UsageRequests != 0 {
		t.Fatalf("empty usage should be marked unknown: %#v", result.Summary)
	}
}

func TestQueryRejectsInvalidDateRanges(t *testing.T) {
	tests := []struct {
		filter  Filter
		message string
	}{
		{filter: Filter{From: "2026-12-17", To: "2026-12-16"}, message: "起始日期不能晚于结束日期"},
		{filter: Filter{From: "2026-2-01", To: "2026-12-17"}, message: "日期必须使用 YYYY-MM-DD 格式"},
		{filter: Filter{From: "2026-02-30", To: "2026-12-17"}, message: "日期必须使用 YYYY-MM-DD 格式"},
		{filter: Filter{From: "2026-12-17", To: "invalid-date-content"}, message: "日期必须使用 YYYY-MM-DD 格式"},
	}
	for _, test := range tests {
		if _, err := Query(nil, test.filter, time.Now()); err == nil || err.Error() != test.message {
			t.Errorf("Query(%#v) error = %v, want %q", test.filter, err, test.message)
		}
	}
}
