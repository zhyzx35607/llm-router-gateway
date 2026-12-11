package project_usage

import (
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
)

func TestQueryGroupsByUTCDateProjectAndModelAndPreservesMissingTotalVersusZero(t *testing.T) {
	zero, input, output, total := int64(0), int64(7), int64(2), int64(20)
	partialInput, otherInput, otherOutput := int64(4), int64(2), int64(3)
	records := []usage_costs.Record{
		{ID: "upstream-zero", CreatedAt: "2026-12-10T00:00:00Z", Model: "alpha", Project: "平台C", Usage: &usage_costs.Usage{TotalTokens: &zero}},
		{ID: "legacy-unknown", CreatedAt: "2026-12-10T02:00:00Z", Model: "alpha"},
		{ID: "partial", CreatedAt: "2026-12-10T10:00:00Z", Model: "alpha", Project: "平台A", Usage: &usage_costs.Usage{InputTokens: &partialInput}},
		{ID: "upstream-total", CreatedAt: "2026-12-10T11:00:00Z", Model: "alpha", Project: "平台A", Usage: &usage_costs.Usage{InputTokens: &input, OutputTokens: &output, TotalTokens: &total}},
		{ID: "derived-total", CreatedAt: "2026-12-10T12:00:00Z", Model: "beta", Project: "平台B", Usage: &usage_costs.Usage{InputTokens: &otherInput, OutputTokens: &otherOutput}},
		{ID: "next-utc-day", CreatedAt: "2026-12-10T23:30:00-05:00", Model: "alpha"},
	}
	result, err := Query(records, "2026-12-10", "2026-12-10", "", time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(result.Projects, []string{"平台A", "平台B", "平台C", UncategorizedProject}) {
		t.Fatalf("project options = %#v", result.Projects)
	}
	if result.Summary.Requests != 5 || result.Summary.ReportedRequests != 4 || result.Summary.UnknownTotalRequests != 2 || result.Summary.UnreportedRequests != 1 || result.Summary.TotalTokens != nil {
		t.Fatalf("summary = %+v", result.Summary)
	}
	if len(result.Daily) != 4 || result.Daily[0].Project != "平台A" || result.Daily[0].Model != "alpha" || result.Daily[0].Requests != 2 || result.Daily[0].TotalTokens != nil || result.Daily[0].ReportedRequests != 2 || result.Daily[0].UnknownTotalRequests != 1 {
		t.Fatalf("daily rows = %+v", result.Daily)
	}
	uncategorized, err := Query(records, "2026-12-10", "2026-12-10", UncategorizedProject, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if uncategorized.Summary.Requests != 1 || uncategorized.Summary.ReportedRequests != 0 || uncategorized.Summary.UnreportedRequests != 1 || uncategorized.Summary.TotalTokens != nil {
		t.Fatalf("uncategorized unknown summary = %+v", uncategorized.Summary)
	}
	zeroProject, err := Query(records, "2026-12-10", "2026-12-10", "平台C", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if zeroProject.Summary.Requests != 1 || zeroProject.Summary.UnknownTotalRequests != 0 || zeroProject.Summary.UnreportedRequests != 0 || zeroProject.Summary.TotalTokens == nil || *zeroProject.Summary.TotalTokens != 0 {
		t.Fatalf("reported zero summary = %+v", zeroProject.Summary)
	}
}

func TestHandlerReturnsProjectsAndRejectsInvalidDateRange(t *testing.T) {
	store := usage_costs.NewMemory()
	zero := int64(0)
	if err := store.Append(usage_costs.Record{
		ID: "one", CreatedAt: "2026-12-10T12:00:00Z", Model: "alpha",
		Usage: &usage_costs.Usage{TotalTokens: &zero},
	}); err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(store)
	request := httptest.NewRequest("GET", "/dashboard/api/project-usage?from=2026-12-10&to=2026-12-10", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != 200 {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body)
	}
	var result Result
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Summary.TotalTokens == nil || *result.Summary.TotalTokens != 0 || !reflect.DeepEqual(result.Projects, []string{UncategorizedProject}) {
		t.Fatalf("response = %+v", result)
	}
	request = httptest.NewRequest("GET", "/dashboard/api/project-usage?from=2026-12-11&to=2026-12-10", nil)
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != 400 || !strings.Contains(response.Body.String(), "日期范围无效") {
		t.Fatalf("invalid date response = %d %s", response.Code, response.Body)
	}
}
