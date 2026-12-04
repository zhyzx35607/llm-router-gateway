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

func TestPromptTemplateHandlersRenderAndPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "templates.json")
	store, err := prompt_templates.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	config := testConfig("http://127.0.0.1:1", "")
	config.PromptTemplateStore = store
	server := New(config)

	request := func(method, endpoint, body string) *httptest.ResponseRecorder {
		t.Helper()
		recorder := httptest.NewRecorder()
		server.ServeHTTP(recorder, httptest.NewRequest(method, endpoint, strings.NewReader(body)))
		return recorder
	}
	createdResponse := request(http.MethodPost, promptTemplatesPath, `{"name":"Release note","description":"For readers","prompt":"Write for {{audience}}:\n{{source_text}}"}`)
	if createdResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d: %s", createdResponse.Code, createdResponse.Body)
	}
	var created prompt_templates.Template
	if err := json.Unmarshal(createdResponse.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	renderResponse := request(http.MethodPost, promptTemplatesPath+"/render", `{"prompt":"Write for {{audience}}:\n{{source_text}}","values":{"audience":"new readers","source_text":"line one\nline two"}}`)
	var rendered struct {
		Prompt string `json:"rendered_prompt"`
	}
	if err := json.Unmarshal(renderResponse.Body.Bytes(), &rendered); err != nil {
		t.Fatal(err)
	}
	if renderResponse.Code != http.StatusOK || rendered.Prompt != "Write for new readers:\nline one\nline two" {
		t.Fatalf("render response = %d, %+v", renderResponse.Code, rendered)
	}

	copyResponse := request(http.MethodPost, promptTemplatesPath+"/"+created.ID+"/duplicate", `{"name":"Release note copy"}`)
	if copyResponse.Code != http.StatusCreated {
		t.Fatalf("duplicate status = %d: %s", copyResponse.Code, copyResponse.Body)
	}
	exportResponse := request(http.MethodGet, promptTemplatesPath+"/export", "")
	importResponse := request(http.MethodPost, promptTemplatesPath+"/import", exportResponse.Body.String())
	if exportResponse.Code != http.StatusOK || importResponse.Code != http.StatusCreated {
		t.Fatalf("export/import statuses = %d/%d: %s", exportResponse.Code, importResponse.Code, importResponse.Body)
	}

	if response := request(http.MethodDelete, promptTemplatesPath+"/"+created.ID, ""); response.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d: %s", response.Code, response.Body)
	}
	reopened, err := prompt_templates.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(reopened.List()); got != 3 {
		t.Fatalf("saved templates after import and delete = %d, want 3", got)
	}
}
