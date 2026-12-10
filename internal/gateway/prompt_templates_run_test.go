package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zhyzx35607/llm-router-gateway/gateway/prompt_templates"
)

func TestPromptTemplateRunRendersSavedTemplateThroughConfiguredModel(t *testing.T) {
	templateStore, err := prompt_templates.Open(filepath.Join(t.TempDir(), "templates.json"))
	if err != nil {
		t.Fatal(err)
	}

	type upstreamRequest struct {
		Authorization string `json:"-"`
		Model         string `json:"model"`
		Messages      []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	upstreamRequests := make(chan upstreamRequest, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input upstreamRequest
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Errorf("decode upstream request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		input.Authorization = r.Header.Get("Authorization")
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("upstream path = %q", r.URL.Path)
		}
		upstreamRequests <- input
		writeTestCompletion(w, "summary from configured model")
	}))
	defer upstream.Close()

	config := testConfig(upstream.URL, "test-api-key")
	config.PromptTemplateStore = templateStore
	server := New(config)
	request := func(method, endpoint, body string) *httptest.ResponseRecorder {
		t.Helper()
		recorder := httptest.NewRecorder()
		server.ServeHTTP(recorder, httptest.NewRequest(method, endpoint, strings.NewReader(body)))
		return recorder
	}

	createdResponse := request(http.MethodPost, promptTemplatesPath,
		`{"name":"Team summary","prompt":"Summarize {{subject}} for {{audience}}."}`)
	if createdResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d: %s", createdResponse.Code, createdResponse.Body)
	}
	var created prompt_templates.Template
	if err := json.Unmarshal(createdResponse.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	runResponse := request(http.MethodPost, promptTemplatesPath+"/"+created.ID+"/run",
		`{"model":"local","values":{"subject":"on-call report","audience":"new teammates"}}`)
	if runResponse.Code != http.StatusOK {
		t.Fatalf("run status = %d: %s", runResponse.Code, runResponse.Body)
	}
	var result struct {
		RenderedPrompt string `json:"rendered_prompt"`
		Completion     struct {
			Choices []struct {
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		} `json:"completion"`
	}
	if err := json.Unmarshal(runResponse.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	wantPrompt := "Summarize on-call report for new teammates."
	if result.RenderedPrompt != wantPrompt || len(result.Completion.Choices) != 1 || result.Completion.Choices[0].Message.Content != "summary from configured model" {
		t.Fatalf("run result = %+v", result)
	}
	select {
	case input := <-upstreamRequests:
		if input.Authorization != "Bearer test-api-key" || input.Model != "upstream-model" || len(input.Messages) != 1 ||
			input.Messages[0].Role != "user" || input.Messages[0].Content != wantPrompt {
			t.Fatalf("configured model received request %+v", input)
		}
	default:
		t.Fatal("template run did not send a request to the configured model")
	}
}
