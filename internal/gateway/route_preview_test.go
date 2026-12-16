package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/zhyzx35607/llm-router-gateway/gateway/route_preview"
	routingpolicies "github.com/zhyzx35607/llm-router-gateway/gateway/routing_policies"
)

func TestRoutePreviewAPIReturnsRouteWithoutCallingProviders(t *testing.T) {
	server := httptest.NewServer(New(Config{
		Providers: []Provider{
			{Name: "public", BaseURL: "http://127.0.0.1:1/v1", Models: []ModelConfig{{Alias: "budget", Model: "demo-budget-model"}}},
			{Name: "private", BaseURL: "http://127.0.0.1:1/v1", Models: []ModelConfig{{Alias: "rapid", Model: "demo-fast-model"}}},
		},
		RoutingProfiles: []routingpolicies.Profile{{Name: "fast", ModelPriorities: []string{"rapid", "budget"}}},
	}))
	defer server.Close()

	response, err := http.Post(server.URL+"/dashboard/api/route-preview", "application/json", strings.NewReader(`{"model":"budget","router_profile":"fast","messages":[{"role":"user","content":"hello"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("preview returned %s", response.Status)
	}

	var result struct {
		Matched  bool   `json:"matched"`
		Reason   string `json:"reason"`
		Selected struct {
			Provider string `json:"provider"`
			Model    string `json:"model"`
		} `json:"selected"`
		Fallback []struct {
			Provider string `json:"provider"`
			Model    string `json:"model"`
		} `json:"fallback"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if result.Selected.Provider != "private" || result.Selected.Model != "rapid" {
		t.Fatalf("unexpected route: %+v", result.Selected)
	}
	if !result.Matched || result.Reason == "" {
		t.Fatalf("route explanation missing: matched=%v reason=%q", result.Matched, result.Reason)
	}
	if len(result.Fallback) != 1 || result.Fallback[0].Provider != "public" || result.Fallback[0].Model != "budget" {
		t.Fatalf("unexpected fallback: %+v", result.Fallback)
	}
}

func TestRoutePreviewAPIHonorsProviderHeader(t *testing.T) {
	server := httptest.NewServer(New(Config{
		Providers: []Provider{
			{Name: "public", BaseURL: "http://127.0.0.1:1/v1", Models: []ModelConfig{{Alias: "shared", Model: "public-model"}}},
			{Name: "private", BaseURL: "http://127.0.0.1:1/v1", Models: []ModelConfig{{Alias: "shared", Model: "private-model"}}},
		},
		RoutingProfiles: []routingpolicies.Profile{{Name: "fast", ModelPriorities: []string{"shared"}}},
	}))
	defer server.Close()

	request, err := http.NewRequest(http.MethodPost, server.URL+"/dashboard/api/route-preview", strings.NewReader(`{"model":"shared","router_profile":"fast"}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Router-Provider", "private")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("preview returned %s", response.Status)
	}

	var result struct {
		Matched  bool   `json:"matched"`
		Reason   string `json:"reason"`
		Selected struct {
			Provider      string `json:"provider"`
			Model         string `json:"model"`
			UpstreamModel string `json:"upstream_model"`
		} `json:"selected"`
		Fallback []json.RawMessage `json:"fallback"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if result.Selected.Provider != "private" || result.Selected.Model != "shared" || result.Selected.UpstreamModel != "private-model" {
		t.Fatalf("unexpected pinned route: %+v", result.Selected)
	}
	if !result.Matched || result.Reason == "" {
		t.Fatalf("pinned route explanation missing: matched=%v reason=%q", result.Matched, result.Reason)
	}
	if len(result.Fallback) != 0 {
		t.Fatalf("provider-pinned preview should not include fallbacks: %+v", result.Fallback)
	}
}

func TestRoutePreviewAPIReportsUnmatchedReason(t *testing.T) {
	server := httptest.NewServer(New(Config{
		Providers: []Provider{{Name: "public", BaseURL: "http://127.0.0.1:1/v1", Models: []ModelConfig{{Alias: "budget", Model: "demo-budget-model"}}}},
	}))
	defer server.Close()

	request, err := http.NewRequest(http.MethodPost, server.URL+"/dashboard/api/route-preview", strings.NewReader(`{"model":"missing"}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("preview returned %s, want 200", response.Status)
	}

	var result struct {
		Matched         bool  `json:"matched"`
		Fallback        []any `json:"fallback"`
		UnmatchedReason struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"unmatched_reason"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if result.Matched || result.UnmatchedReason.Code != "unknown_model" || result.UnmatchedReason.Message == "" {
		t.Fatalf("unexpected unmatched result: %+v", result)
	}
	if len(result.Fallback) != 0 {
		t.Fatalf("unmatched preview should not include fallbacks: %+v", result.Fallback)
	}
}

func TestRoutePreviewAPIRejectsModelNotConfiguredForProvider(t *testing.T) {
	server := httptest.NewServer(New(Config{
		Providers: []Provider{{Name: "public", BaseURL: "http://127.0.0.1:1/v1", Models: []ModelConfig{{Alias: "budget", Model: "demo-budget-model"}}}},
	}))
	defer server.Close()

	request, err := http.NewRequest(http.MethodPost, server.URL+"/dashboard/api/route-preview", strings.NewReader(`{"model":"budget"}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Router-Provider", "private")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("preview returned %s, want 400", response.Status)
	}

	var result map[string]string
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if result["error"] != "所选服务商未配置该模型" {
		t.Fatalf("unexpected validation error: %q", result["error"])
	}
}

func TestRoutePreviewAPIComparesConfiguredProfilesWithoutProviderCalls(t *testing.T) {
	var providerCalls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		providerCalls.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()

	server := httptest.NewServer(New(Config{
		Providers: []Provider{
			{Name: "fast-provider", BaseURL: upstream.URL, Models: []ModelConfig{{Alias: "rapid", Model: "rapid-upstream", FallbackModels: []string{"reserve"}}}},
			{Name: "budget-provider", BaseURL: upstream.URL, Models: []ModelConfig{{Alias: "budget", Model: "budget-upstream"}}},
			{Name: "reserve-provider", BaseURL: upstream.URL, Models: []ModelConfig{{Alias: "reserve", Model: "reserve-upstream"}}},
		},
		RoutingProfiles: []routingpolicies.Profile{
			{Name: "fast", ModelPriorities: []string{"rapid", "budget"}},
			{Name: "economy", ModelPriorities: []string{"budget"}},
			{Name: "unavailable", ModelPriorities: []string{"missing"}},
		},
	}))
	defer server.Close()

	request, err := http.NewRequest(http.MethodPost, server.URL+"/dashboard/api/route-preview", strings.NewReader(`{"model":"budget","compare_profiles":true}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Router-Provider", "fast-provider")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("comparison returned %s", response.Status)
	}

	var result struct {
		RequestedModel string                 `json:"requested_model"`
		Comparisons    []route_preview.Result `json:"comparisons"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if result.RequestedModel != "budget" || len(result.Comparisons) != 3 {
		t.Fatalf("unexpected comparison response: requested_model=%q comparisons=%+v", result.RequestedModel, result.Comparisons)
	}
	fast := result.Comparisons[0]
	if fast.Profile != "fast" || !fast.Matched || fast.Selected.Provider != "fast-provider" || fast.Selected.Model != "rapid" {
		t.Fatalf("unexpected fast profile result: %+v", fast)
	}
	if len(fast.Fallback) != 2 || fast.Fallback[0].Provider != "reserve-provider" || fast.Fallback[1].Model != "budget" {
		t.Fatalf("unexpected fast profile fallbacks: %+v", fast.Fallback)
	}
	economy := result.Comparisons[1]
	if economy.Profile != "economy" || !economy.Matched || economy.Selected.Provider != "budget-provider" {
		t.Fatalf("comparison honored provider pin instead of profile: %+v", economy)
	}
	unavailable := result.Comparisons[2]
	if unavailable.Profile != "unavailable" || unavailable.Matched || unavailable.UnmatchedReason == nil || unavailable.UnmatchedReason.Code != "no_available_route" {
		t.Fatalf("unexpected unavailable profile result: %+v", unavailable)
	}
	if calls := providerCalls.Load(); calls != 0 {
		t.Fatalf("route comparison made %d provider calls", calls)
	}
}

func TestRoutePreviewAPIComparesModelBatchWithGroupedResults(t *testing.T) {
	var providerCalls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		providerCalls.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()

	server := httptest.NewServer(New(Config{
		Providers: []Provider{
			{Name: "primary", BaseURL: upstream.URL, Models: []ModelConfig{{Alias: "rapid", Model: "rapid-upstream", FallbackModels: []string{"reserve"}}}},
			{Name: "backup", BaseURL: upstream.URL, Models: []ModelConfig{{Alias: "reserve", Model: "reserve-upstream"}}},
		},
		RoutingProfiles: []routingpolicies.Profile{
			{Name: "available", ModelPriorities: []string{"rapid", "reserve"}},
			{Name: "blocked", ModelPriorities: []string{"rapid", "reserve"}, ExcludedProviders: []string{"primary", "backup"}},
		},
	}))
	defer server.Close()

	request, err := http.NewRequest(http.MethodPost, server.URL+"/dashboard/api/route-preview", strings.NewReader(`{"models":["rapid","budget"],"compare_profiles":true}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("batch comparison returned %s", response.Status)
	}

	var result struct {
		ModelComparisons []routePreviewModelComparison `json:"model_comparisons"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if len(result.ModelComparisons) != 2 {
		t.Fatalf("got %d model groups, want 2: %+v", len(result.ModelComparisons), result.ModelComparisons)
	}
	first := result.ModelComparisons[0]
	if first.RequestedModel != "rapid" || len(first.Comparisons) != 2 {
		t.Fatalf("unexpected first model group: %+v", first)
	}
	if !first.Comparisons[0].Matched || first.Comparisons[0].Selected == nil || first.Comparisons[0].Selected.Provider != "primary" || len(first.Comparisons[0].Fallback) != 1 {
		t.Fatalf("unexpected available profile result: %+v", first.Comparisons[0])
	}
	if first.Comparisons[1].Matched || first.Comparisons[1].Selected != nil || first.Comparisons[1].UnmatchedReason == nil || first.Comparisons[1].UnmatchedReason.Code != "no_available_route" || first.Comparisons[1].Fallback == nil || len(first.Comparisons[1].Fallback) != 0 {
		t.Fatalf("unexpected blocked profile result: %+v", first.Comparisons[1])
	}
	second := result.ModelComparisons[1]
	if second.RequestedModel != "budget" || len(second.Comparisons) != 2 {
		t.Fatalf("unexpected second model group: %+v", second)
	}
	if !second.Comparisons[0].Matched || second.Comparisons[0].Selected == nil || second.Comparisons[0].Selected.Model != "rapid" {
		t.Fatalf("profile priorities should determine the route regardless of requested model: %+v", second.Comparisons[0])
	}
	if second.Comparisons[1].Matched || second.Comparisons[1].Selected != nil || second.Comparisons[1].UnmatchedReason == nil || second.Comparisons[1].UnmatchedReason.Code != "no_available_route" || second.Comparisons[1].Fallback == nil || len(second.Comparisons[1].Fallback) != 0 {
		t.Fatalf("unexpected excluded-profile result: %+v", second.Comparisons[1])
	}
	if calls := providerCalls.Load(); calls != 0 {
		t.Fatalf("batch route comparison made %d provider calls", calls)
	}
}

func TestRoutePreviewAPIComparesProfilesWhenNoneAreConfigured(t *testing.T) {
	server := httptest.NewServer(New(Config{
		Providers: []Provider{{Name: "public", BaseURL: "http://127.0.0.1:1/v1", Models: []ModelConfig{{Alias: "budget", Model: "budget-upstream"}}}},
	}))
	defer server.Close()

	request, err := http.NewRequest(http.MethodPost, server.URL+"/dashboard/api/route-preview", strings.NewReader(`{"model":"budget","compare_profiles":true}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Router-Provider", "missing-provider")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("comparison returned %s, want 200", response.Status)
	}

	var result struct {
		RequestedModel string                 `json:"requested_model"`
		Message        string                 `json:"message"`
		Comparisons    []route_preview.Result `json:"comparisons"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if result.RequestedModel != "budget" || result.Message != "尚未配置路由策略，无法进行比较。" || result.Comparisons == nil || len(result.Comparisons) != 0 {
		t.Fatalf("unexpected no-profile response: %+v", result)
	}
}
