package model_compare

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProviderErrorDoesNotExposeAPIKey(t *testing.T) {
	const apiKey = "comparison-test-secret"
	t.Setenv("MODEL_COMPARE_TEST_API_KEY", apiKey)

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer "+apiKey {
			t.Errorf("authorization header = %q", got)
		}
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = fmt.Fprint(w, "provider echoed "+apiKey)
	}))
	defer upstream.Close()

	server := NewServer(Config{Models: []Model{{
		ID: "secured", Name: "Secured model", Provider: "openai", BaseURL: upstream.URL,
		Model: "upstream-model", APIKeyEnv: "MODEL_COMPARE_TEST_API_KEY",
	}}})
	request := httptest.NewRequest(http.MethodPost, "/api/model-compare", strings.NewReader(
		`{"models":["secured"],"prompt":"hello"}`,
	))
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)

	body := response.Body.String()
	if strings.Contains(body, apiKey) {
		t.Fatalf("comparison response exposed API key: %s", body)
	}
	if !strings.Contains(body, "provider returned HTTP 401") || !strings.Contains(body, `"type":"done"`) {
		t.Fatalf("comparison response did not report a safe provider failure: %s", body)
	}
}

func TestOpenAIEndpointRejectsEmbeddedCredentials(t *testing.T) {
	if _, err := openAIEndpoint("https://user:secret@example.com/v1"); err == nil {
		t.Fatal("expected base URL credentials to be rejected")
	}
}

func TestCompareUsesProviderUsageFromSeparateStreamChunk(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("provider path = %q", r.URL.Path)
		}
		var request struct {
			Model    string `json:"model"`
			Stream   bool   `json:"stream"`
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode provider request: %v", err)
		}
		if request.Model != "upstream-model" || !request.Stream || len(request.Messages) != 1 || request.Messages[0].Content != "same prompt" {
			t.Errorf("provider request = %+v", request)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"ok"}}]}`)
		_, _ = fmt.Fprintln(w, `data: {"choices":[],"usage":{"prompt_tokens":7,"completion_tokens":2,"total_tokens":9}}`)
		_, _ = fmt.Fprintln(w, "data: [DONE]")
	}))
	defer upstream.Close()

	server := NewServer(Config{Models: []Model{{
		ID: "model-a", Name: "Model A", Provider: "openai", BaseURL: upstream.URL + "/v1",
		Model: "upstream-model", InputCostPerMillion: 2, OutputCostPerMillion: 10,
	}}})
	request := httptest.NewRequest(http.MethodPost, "/api/model-compare", strings.NewReader(
		`{"models":["model-a"],"prompt":"same prompt"}`,
	))
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("comparison status = %d: %s", response.Code, response.Body.String())
	}

	var got *Result
	var sawDelta, sawDone bool
	scanner := bufio.NewScanner(response.Body)
	for scanner.Scan() {
		var item event
		if err := json.Unmarshal(scanner.Bytes(), &item); err != nil {
			t.Fatalf("decode comparison event: %v", err)
		}
		switch item.Type {
		case "delta":
			sawDelta = sawDelta || item.Model == "model-a" && item.Text == "ok"
		case "result":
			got = item.Result
		case "done":
			sawDone = true
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("read comparison events: %v", err)
	}
	if !sawDelta || !sawDone || got == nil {
		t.Fatalf("missing streamed answer, result, or done event: %s", response.Body.String())
	}
	if got.Response != "ok" || got.Usage != (Usage{PromptTokens: 7, CompletionTokens: 2, TotalTokens: 9}) {
		t.Fatalf("comparison result = %+v", got)
	}
	if math.Abs(got.EstimatedCostUSD-0.000034) > 1e-12 {
		t.Fatalf("estimated cost = %.12f, want 0.000034", got.EstimatedCostUSD)
	}
}

func TestOpenAIRequestPreservesMessagesImagesAndMaxOutput(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Model         string `json:"model"`
			Stream        bool   `json:"stream"`
			MaxTokens     int    `json:"max_tokens"`
			StreamOptions struct {
				IncludeUsage bool `json:"include_usage"`
			} `json:"stream_options"`
			Messages []struct {
				Role    string          `json:"role"`
				Content json.RawMessage `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode provider request: %v", err)
			return
		}
		if request.Model != "upstream-model" || !request.Stream || request.MaxTokens != 321 || !request.StreamOptions.IncludeUsage {
			t.Errorf("provider request options = %+v", request)
		}
		if len(request.Messages) != 2 || request.Messages[0].Role != "system" || request.Messages[1].Role != "user" {
			t.Errorf("provider messages = %+v", request.Messages)
		} else {
			var content []struct {
				Type     string `json:"type"`
				Text     string `json:"text"`
				ImageURL struct {
					URL string `json:"url"`
				} `json:"image_url"`
			}
			if err := json.Unmarshal(request.Messages[1].Content, &content); err != nil {
				t.Errorf("decode user content parts: %v", err)
			} else if len(content) != 2 || content[0].Type != "text" || content[0].Text != "question" || content[1].Type != "image_url" || content[1].ImageURL.URL != "data:image/png;base64,aW1hZ2U=" {
				t.Errorf("user content parts = %+v", content)
			}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"ok"}}]}`)
		_, _ = fmt.Fprintln(w, "data: [DONE]")
	}))
	defer upstream.Close()

	server := NewServer(Config{Models: []Model{{
		ID: "model-a", Name: "Model A", Provider: "openai", BaseURL: upstream.URL + "/v1", Model: "upstream-model",
	}}})
	request := httptest.NewRequest(http.MethodPost, "/api/model-compare", strings.NewReader(
		`{"models":["model-a"],"prompt":"system: context\\n\\nuser: question","messages":[{"role":"system","content":"context"},{"role":"user","content":"question"}],"max_output":321,"images":[{"name":"test.png","mime_type":"image/png","data":"data:image/png;base64,aW1hZ2U="}]}`,
	))
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("comparison status = %d: %s", response.Code, response.Body.String())
	}
}
