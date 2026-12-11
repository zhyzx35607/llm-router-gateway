package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	routingplayground "github.com/zhyzx35607/llm-router-gateway/gateway/routing_playground"
)

func TestChatRequestsUseMatchingRuleAndKeepRequestedModelWhenUnmatched(t *testing.T) {
	upstreamModels := make(chan string, 2)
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
	server := httptest.NewServer(New(Config{
		Providers: []Provider{{
			Name:    "primary",
			BaseURL: upstream.URL + "/v1",
			Models: []ModelConfig{
				{Alias: "default", Model: "default-upstream"},
				{Alias: "code", Model: "code-upstream"},
			},
		}},
		RoutingRuleStore: rules,
	}))
	defer server.Close()

	for _, call := range []struct {
		task         string
		model        string
		previewModel string
	}{
		{task: "coding", model: "code", previewModel: "code"},
		// Unmatched previews leave model selection to the normal gateway routing.
		{task: "chat", model: "default"},
	} {
		previewResponse, err := http.Post(server.URL+"/dashboard/api/routing-rules/preview", "application/json", strings.NewReader(`{"model":"default","task":"`+call.task+`","context_length":20}`))
		if err != nil {
			t.Fatal(err)
		}
		var preview struct {
			Matched       bool   `json:"matched"`
			SelectedModel string `json:"selected_model"`
		}
		decodeErr := json.NewDecoder(previewResponse.Body).Decode(&preview)
		previewResponse.Body.Close()
		if decodeErr != nil || previewResponse.StatusCode != http.StatusOK || preview.SelectedModel != call.previewModel || preview.Matched != (call.task == "coding") {
			t.Fatalf("task %q: preview status %d result %+v error %v; want matched %t selected model %q", call.task, previewResponse.StatusCode, preview, decodeErr, call.task == "coding", call.previewModel)
		}

		body := `{"model":"default","task_tag":"` + call.task + `","messages":[{"role":"user","content":"hello"}]}`
		response, err := http.Post(server.URL+"/v1/chat/completions", "application/json", strings.NewReader(body))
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
	}

	for index, want := range []string{"code-upstream", "default-upstream"} {
		if got := <-upstreamModels; got != want {
			t.Fatalf("upstream model %d = %q, want %q", index, got, want)
		}
	}
}
