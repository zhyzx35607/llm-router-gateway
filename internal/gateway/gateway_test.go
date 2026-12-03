package gateway

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
