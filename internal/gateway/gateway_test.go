package gateway

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	routingpolicies "github.com/zhyzx35607/llm-router-gateway/gateway/routing_policies"
)

func TestModelAliasRoutesNonStreamingRequestAndRecordsUsage(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("upstream path = %q", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("authorization header = %q", r.Header.Get("Authorization"))
		}
		var request struct {
			Model string `json:"model"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode upstream request: %v", err)
		}
		if request.Model != "upstream-model" {
			t.Errorf("upstream model = %q", request.Model)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"content":"hello"}}],"usage":{"prompt_tokens":2,"completion_tokens":1,"total_tokens":3}}`)
	}))
	defer upstream.Close()
	server := httptest.NewServer(New(testConfig(upstream.URL, "test-key")))
	defer server.Close()

	models, err := http.Get(server.URL + "/v1/models")
	if err != nil {
		t.Fatal(err)
	}
	defer models.Body.Close()
	var modelList struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(models.Body).Decode(&modelList); err != nil {
		t.Fatal(err)
	}
	if len(modelList.Data) != 1 || modelList.Data[0].ID != "local" {
		t.Fatalf("model aliases = %+v", modelList.Data)
	}

	response, err := http.Post(server.URL+"/v1/chat/completions", "application/json", strings.NewReader(`{"model":"local","messages":[{"role":"user","content":"hello"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	responseBody, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK || !strings.Contains(string(responseBody), `"content":"hello"`) {
		t.Fatalf("chat response = %d %s", response.StatusCode, responseBody)
	}

	requests, err := http.Get(server.URL + "/api/requests")
	if err != nil {
		t.Fatal(err)
	}
	defer requests.Body.Close()
	var history struct {
		Requests []RequestRecord `json:"requests"`
	}
	if err := json.NewDecoder(requests.Body).Decode(&history); err != nil {
		t.Fatal(err)
	}
	if len(history.Requests) != 1 || history.Requests[0].Content != "hello" {
		t.Fatalf("request history = %+v", history.Requests)
	}
	if history.Requests[0].Usage == nil || history.Requests[0].Usage.TotalTokens != 3 {
		t.Fatalf("reported usage = %+v", history.Requests[0].Usage)
	}
	if strings.Contains(history.Requests[0].Upstream, "test-key") {
		t.Fatalf("upstream metadata exposed a credential: %q", history.Requests[0].Upstream)
	}
}

func TestStreamingContentAndUsageAppearInRequestHistory(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			StreamOptions struct {
				IncludeUsage bool `json:"include_usage"`
			} `json:"stream_options"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode stream request: %v", err)
		}
		if !request.StreamOptions.IncludeUsage {
			t.Error("upstream request did not ask for streamed usage")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"rain\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"bow\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":4,\"completion_tokens\":2,\"total_tokens\":6}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()
	server := httptest.NewServer(New(testConfig(upstream.URL, "")))
	defer server.Close()

	response, err := http.Post(server.URL+"/v1/chat/completions", "application/json", strings.NewReader(`{"model":"local","messages":[],"stream":true}`))
	if err != nil {
		t.Fatal(err)
	}
	streamBody, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK || !strings.Contains(string(streamBody), "data: [DONE]") {
		t.Fatalf("stream response = %d %s", response.StatusCode, streamBody)
	}

	requests, err := http.Get(server.URL + "/api/requests")
	if err != nil {
		t.Fatal(err)
	}
	defer requests.Body.Close()
	var history struct {
		Requests []RequestRecord `json:"requests"`
	}
	if err := json.NewDecoder(requests.Body).Decode(&history); err != nil {
		t.Fatal(err)
	}
	if len(history.Requests) != 1 || history.Requests[0].Content != "rainbow" {
		t.Fatalf("stream request history = %+v", history.Requests)
	}
	if history.Requests[0].Usage == nil || history.Requests[0].Usage.TotalTokens != 6 {
		t.Fatalf("stream usage = %+v", history.Requests[0].Usage)
	}
}

func TestRoutingProfilesRecordProviderCostAndFallback(t *testing.T) {
	var failPublic atomic.Bool
	public := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode public request: %v", err)
		}
		if _, exists := request["router_profile"]; exists {
			t.Error("router_profile was forwarded to the provider")
		}
		if failPublic.Load() {
			http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
			return
		}
		writeTestCompletion(w, "public")
	}))
	defer public.Close()
	private := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Model string `json:"model"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode private request: %v", err)
		}
		if request.Model != "fast-upstream" && request.Model != "backup-upstream" {
			t.Errorf("private upstream model = %q", request.Model)
		}
		writeTestCompletion(w, "private")
	}))
	defer private.Close()

	config := Config{
		Providers: []Provider{
			{Name: "public", BaseURL: public.URL + "/v1", Models: []ModelConfig{{Alias: "budget", Model: "budget-upstream", InputCostPer1KTokens: costRate(0.1), OutputCostPer1KTokens: costRate(0.2)}}},
			{Name: "private", BaseURL: private.URL + "/v1", Models: []ModelConfig{
				{Alias: "rapid", Model: "fast-upstream", InputCostPer1KTokens: costRate(0.01), OutputCostPer1KTokens: costRate(0.02)},
				{Alias: "budget", Model: "backup-upstream", InputCostPer1KTokens: costRate(0.05), OutputCostPer1KTokens: costRate(0.1)},
			}},
		},
		RoutingProfiles: []routingpolicies.Profile{
			{Name: "cheap", ModelPriorities: []string{"budget", "rapid"}},
			{Name: "fast", ModelPriorities: []string{"rapid", "budget"}},
		},
	}
	server := httptest.NewServer(New(config))
	defer server.Close()

	postProfileRequest(t, server.URL, `{"model":"budget","router_profile":"fast"}`, "cheap")
	postProfileRequest(t, server.URL, `{"model":"budget","router_profile":"fast"}`, "")
	failPublic.Store(true)
	postProfileRequest(t, server.URL, `{"model":"budget"}`, "cheap")

	response, err := http.Get(server.URL + "/api/requests?range=all")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var history struct {
		Requests []RequestRecord `json:"requests"`
	}
	if err := json.NewDecoder(response.Body).Decode(&history); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || len(history.Requests) != 3 {
		t.Fatalf("history status=%d requests=%+v", response.StatusCode, history.Requests)
	}
	if got := history.Requests[2]; got.Profile != "cheap" || got.Provider != "public" || got.Model != "budget" || got.StatusCode != http.StatusOK || got.EstimatedCostUSD == nil || *got.EstimatedCostUSD <= 0 {
		t.Fatalf("header-selected request = %+v", got)
	}
	if got := history.Requests[1]; got.Profile != "fast" || got.Provider != "private" || got.Model != "rapid" || got.EstimatedCostUSD == nil || *got.EstimatedCostUSD <= 0 {
		t.Fatalf("body-selected request = %+v", got)
	}
	if got := history.Requests[0]; got.Profile != "cheap" || got.Provider != "private" || got.Model != "budget" || !got.Fallback || got.StatusCode != http.StatusOK {
		t.Fatalf("fallback request = %+v", got)
	}
	fallbacks := 0
	for _, request := range history.Requests {
		if request.Fallback {
			fallbacks++
		}
	}
	if fallbacks != 1 {
		t.Fatalf("fallback count = %d, want 1", fallbacks)
	}

	if _, err := time.Parse(time.RFC3339Nano, history.Requests[0].CreatedAt); err != nil {
		t.Fatalf("request timestamp = %q: %v", history.Requests[0].CreatedAt, err)
	}
}

func postProfileRequest(t *testing.T, serverURL, body, profile string) {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, serverURL+"/v1/chat/completions", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	if profile != "" {
		request.Header.Set("X-Router-Profile", profile)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("profile request returned %d", response.StatusCode)
	}
}

func writeTestCompletion(w http.ResponseWriter, provider string) {
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}],"usage":{"prompt_tokens":4,"completion_tokens":2,"total_tokens":6}}`, provider)
}

func costRate(value float64) *float64 {
	return &value
}

func testConfig(upstreamURL, apiKey string) Config {
	return Config{
		Address: ":8080",
		Providers: []Provider{{
			Name:    "test-upstream",
			BaseURL: upstreamURL + "/v1",
			APIKey:  apiKey,
			Models:  []ModelConfig{{Alias: "local", Model: "upstream-model"}},
		}},
	}
}
