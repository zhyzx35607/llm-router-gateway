package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
