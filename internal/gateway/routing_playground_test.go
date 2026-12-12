package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	routingplayground "github.com/zhyzx35607/llm-router-gateway/gateway/routing_playground"
	routingpresets "github.com/zhyzx35607/llm-router-gateway/gateway/routing_presets"
)

func TestChatRequestsUseMatchingRuleAndKeepRequestedModelWhenUnmatched(t *testing.T) {
	upstreamModels := make(chan string, 5)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Model string `json:"model"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode upstream request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		upstreamModels <- request.Model
		writeTestCompletion(w, "ok")
	}))
	defer upstream.Close()

	rules := routingplayground.NewMemory()
	if _, err := rules.Create(routingplayground.Rule{
		Name:    "编程任务",
		Enabled: true,
		Match:   routingplayground.Criteria{Task: "coding"},
		Model:   "code",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := rules.Create(routingplayground.Rule{
		Name:    "旧模型请求",
		Enabled: true,
		Match:   routingplayground.Criteria{Model: "legacy-model"},
		Model:   "code",
	}); err != nil {
		t.Fatal(err)
	}
	minimum, maximum := 100, 500
	if _, err := rules.Create(routingplayground.Rule{
		Name:    "长上下文",
		Enabled: true,
		Match:   routingplayground.Criteria{ContextMin: &minimum, ContextMax: &maximum},
		Model:   "long-context",
	}); err != nil {
		t.Fatal(err)
	}
	presets := routingpresets.NewMemory()
	if err := presets.Create(routingpresets.Preset{Name: "active", Model: "long-context", Provider: "primary"}); err != nil {
		t.Fatal(err)
	}
	if err := presets.SetActive("active"); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(New(Config{
		Providers: []Provider{{
			Name:    "primary",
			BaseURL: upstream.URL + "/v1",
			Models: []ModelConfig{
				{Alias: "default", Model: "default-upstream"},
				{Alias: "code", Model: "code-upstream"},
				{Alias: "long-context", Model: "long-context-upstream"},
			},
		}},
		RoutingPresetStore: presets,
		RoutingRuleStore:   rules,
	}))
	defer server.Close()

	for _, call := range []struct {
		name         string
		previewInput string
		requestBody  string
		model        string
		previewModel string
		matched      bool
	}{
		{
			name:         "task tag",
			previewInput: `{"model":"default","task":"coding","context_length":20}`,
			requestBody:  `{"model":"default","task_tag":"coding","messages":[{"role":"user","content":"hello"}]}`,
			model:        "code",
			previewModel: "code",
			matched:      true,
		},
		{
			name:         "requested model",
			previewInput: `{"model":"legacy-model","context_length":20}`,
			requestBody:  `{"model":"legacy-model","messages":[{"role":"user","content":"hello"}]}`,
			model:        "code",
			previewModel: "code",
			matched:      true,
		},
		{
			name:         "context length",
			previewInput: `{"model":"default","context_length":120}`,
			requestBody:  `{"model":"default","context_length":120,"messages":[{"role":"user","content":"hello"}]}`,
			model:        "long-context",
			previewModel: "long-context",
			matched:      true,
		},
		{
			name:         "default route on no match",
			previewInput: `{"model":"default","task":"chat","context_length":20}`,
			requestBody:  `{"model":"default","task_tag":"chat","messages":[{"role":"user","content":"hello"}]}`,
			model:        "default",
			matched:      false,
		},
		{
			name:         "active preset on unmatched auto request",
			previewInput: `{"model":"auto","context_length":20}`,
			requestBody:  `{"model":"auto","messages":[{"role":"user","content":"hello"}]}`,
			model:        "long-context",
			matched:      false,
		},
	} {
		t.Run(call.name, func(t *testing.T) {
			previewResponse, err := http.Post(server.URL+"/dashboard/api/routing-rules/preview", "application/json", strings.NewReader(call.previewInput))
			if err != nil {
				t.Fatal(err)
			}
			var preview struct {
				Matched       bool   `json:"matched"`
				SelectedModel string `json:"selected_model"`
			}
			decodeErr := json.NewDecoder(previewResponse.Body).Decode(&preview)
			previewResponse.Body.Close()
			if decodeErr != nil || previewResponse.StatusCode != http.StatusOK || preview.SelectedModel != call.previewModel || preview.Matched != call.matched {
				t.Fatalf("preview status %d result %+v error %v; want matched %t selected model %q", previewResponse.StatusCode, preview, decodeErr, call.matched, call.previewModel)
			}

			response, err := http.Post(server.URL+"/v1/chat/completions", "application/json", strings.NewReader(call.requestBody))
			if err != nil {
				t.Fatal(err)
			}
			response.Body.Close()
			if response.StatusCode != http.StatusOK {
				t.Fatalf("chat request returned %s", response.Status)
			}
			if selectedModel := response.Header.Get("X-LLM-Router-Model"); selectedModel != call.model {
				t.Fatalf("chat selected model %q, want %q", selectedModel, call.model)
			}
		})
	}

	for index, want := range []string{"code-upstream", "code-upstream", "long-context-upstream", "default-upstream", "long-context-upstream"} {
		if got := <-upstreamModels; got != want {
			t.Fatalf("upstream model %d = %q, want %q", index, got, want)
		}
	}
}
