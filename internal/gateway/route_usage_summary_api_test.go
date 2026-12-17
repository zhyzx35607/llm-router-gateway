package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/zhyzx35607/llm-router-gateway/gateway/route_journey"
	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
)

func TestRouteUsageSummaryAPISummarizesSavedRequestsWithoutUpstreamCalls(t *testing.T) {
	var upstreamCalls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamCalls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer upstream.Close()

	store := usage_costs.NewMemory()
	records := []usage_costs.Record{
		{ID: "newer", Provider: "primary", Model: "shared", CreatedAt: "2026-12-16T23:30:00-05:00"},
		{ID: "older-failed", Provider: "primary", Model: "shared", CreatedAt: "2026-12-17T03:00:00Z", Status: "error", StatusCode: http.StatusBadGateway},
		{ID: "fallback", Provider: "backup", Model: "shared", CreatedAt: "2026-12-17T05:00:00Z", Attempts: []route_journey.Attempt{
			{Provider: "primary", Model: "shared", Outcome: "error"},
			{Provider: "backup", Model: "shared", Outcome: "success"},
		}},
		{ID: "unconfigured", Provider: "removed", Model: "shared", CreatedAt: "2026-12-17T06:00:00Z"},
		{ID: "upstream-name", Provider: "primary", Model: "upstream-primary", CreatedAt: "2026-12-17T07:00:00Z"},
		{ID: "missing-provider", Model: "shared", CreatedAt: "2026-12-17T08:00:00Z"},
	}
	for _, record := range records {
		if err := store.Append(record); err != nil {
			t.Fatal(err)
		}
	}
	handler := New(Config{
		UsageCostsStore: store,
		Providers: []Provider{
			{Name: "primary", BaseURL: upstream.URL, APIKey: "summary-secret", Models: []ModelConfig{{Alias: "shared", Model: "upstream-primary"}, {Alias: "unused", Model: "upstream-unused"}}},
			{Name: "backup", BaseURL: upstream.URL, APIKey: "summary-secret", Models: []ModelConfig{{Alias: "shared", Model: "upstream-backup"}}},
		},
	})

	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/dashboard/api/route-usage-summary", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	if response.Header().Get("Content-Type") != "application/json" || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected headers: %v", response.Header())
	}
	var result routeUsageSummaryResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	want := routeUsageSummaryResponse{
		TimeZone: "UTC",
		Targets: []routeUsageSummaryTarget{
			{Provider: "backup", Model: "shared", UpstreamModel: "upstream-backup", Requests: 1, LastCalledAt: "2026-12-17T05:00:00Z", HasRecords: true},
			{Provider: "primary", Model: "shared", UpstreamModel: "upstream-primary", Requests: 2, LastCalledAt: "2026-12-17T04:30:00Z", HasRecords: true},
			{Provider: "primary", Model: "unused", UpstreamModel: "upstream-unused"},
		},
	}
	if !reflect.DeepEqual(result, want) {
		t.Fatalf("summary = %+v, want %+v", result, want)
	}
	if strings.Contains(response.Body.String(), "summary-secret") || strings.Contains(response.Body.String(), upstream.URL) {
		t.Fatalf("summary leaks provider credentials or URL: %s", response.Body.String())
	}
	if upstreamCalls.Load() != 0 {
		t.Fatalf("summary made %d upstream calls", upstreamCalls.Load())
	}
	if !reflect.DeepEqual(store.Snapshot(), records) {
		t.Fatal("summary changed saved requests")
	}
}

func TestRouteUsageSummaryAPIRejectsWrites(t *testing.T) {
	handler := New(Config{})
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodHead, http.MethodOptions} {
		t.Run(method, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(method, "/dashboard/api/route-usage-summary", strings.NewReader(`{"targets":[]}`)))
			if response.Code != http.StatusMethodNotAllowed || response.Header().Get("Allow") != http.MethodGet {
				t.Fatalf("status = %d, headers = %v", response.Code, response.Header())
			}
		})
	}
	if len(handler.usageCosts.Snapshot()) != 0 {
		t.Fatal("rejected requests created saved records")
	}
}

func TestRouteUsageSummaryAPIEmptyTargets(t *testing.T) {
	response := httptest.NewRecorder()
	New(Config{}).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/dashboard/api/route-usage-summary", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d", response.Code)
	}
	var result struct {
		TimeZone string            `json:"time_zone"`
		Targets  []json.RawMessage `json:"targets"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.TimeZone != "UTC" || result.Targets == nil || len(result.Targets) != 0 {
		t.Fatalf("empty summary = %s", response.Body.String())
	}
}

func TestRouteUsageSummaryDashboardAssets(t *testing.T) {
	handler := New(Config{})
	for _, fixture := range []struct {
		path        string
		contentType string
		contains    []string
	}{
		{path: "/", contentType: "text/html", contains: []string{`href="#route-usage-summary"`, `id="route-usage-summary"`, `id="route-usage-summary-refresh"`, `src="/route-usage-summary.js"`, `href="/route-usage-summary.css"`}},
		{path: "/route-usage-summary.js", contentType: "text/javascript", contains: []string{"/dashboard/api/route-usage-summary", "暂无调用记录", "results.hidden = true", "status.classList.add('error')"}},
		{path: "/route-usage-summary.css", contentType: "text/css", contains: []string{".route-usage-summary", ".route-usage-summary-results[hidden]"}},
	} {
		t.Run(fixture.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, fixture.path, nil))
			if response.Code != http.StatusOK || !strings.HasPrefix(response.Header().Get("Content-Type"), fixture.contentType) {
				t.Fatalf("asset status = %d, headers = %v", response.Code, response.Header())
			}
			for _, value := range fixture.contains {
				if !strings.Contains(response.Body.String(), value) {
					t.Fatalf("asset is missing %q", value)
				}
			}
		})
	}
}
