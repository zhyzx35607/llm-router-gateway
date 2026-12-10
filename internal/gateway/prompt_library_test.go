package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zhyzx35607/llm-router-gateway/gateway/prompt_library"
)

func TestPromptLibraryAPIStoresEditsAndDeletesTemplates(t *testing.T) {
	store, err := prompt_library.Open(filepath.Join(t.TempDir(), "prompt-library.json"))
	if err != nil {
		t.Fatal(err)
	}
	config := testConfig("http://127.0.0.1:1", "")
	config.PromptLibraryStore = store
	server := New(config)
	request := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		recorder := httptest.NewRecorder()
		server.ServeHTTP(recorder, httptest.NewRequest(method, path, strings.NewReader(body)))
		return recorder
	}

	createdResponse := request(http.MethodPost, promptLibraryPath, `{"name":"摘要","description":"按受众调整","system_prompt":"面向 {{audience}}","user_prompt":"总结：{{text}}"}`)
	if createdResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d: %s", createdResponse.Code, createdResponse.Body)
	}
	var created struct {
		Template prompt_library.Template `json:"template"`
	}
	if err := json.Unmarshal(createdResponse.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Template.ID == "" || strings.Join(created.Template.Variables, ",") != "audience,text" {
		t.Fatalf("created template = %+v", created.Template)
	}

	updatedResponse := request(http.MethodPut, promptLibraryPath+"/"+created.Template.ID, `{"name":"精简摘要","description":"用于比较","system_prompt":"简洁回答","user_prompt":"总结 {{text}}"}`)
	if updatedResponse.Code != http.StatusOK || !strings.Contains(updatedResponse.Body.String(), `"name":"精简摘要"`) {
		t.Fatalf("update response = %d: %s", updatedResponse.Code, updatedResponse.Body)
	}
	listResponse := request(http.MethodGet, promptLibraryPath, "")
	var listed struct {
		Templates []prompt_library.Template `json:"templates"`
	}
	if err := json.Unmarshal(listResponse.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if listResponse.Code != http.StatusOK || len(listed.Templates) != 1 || listed.Templates[0].Name != "精简摘要" {
		t.Fatalf("list response = %d, %+v", listResponse.Code, listed)
	}

	if response := request(http.MethodDelete, promptLibraryPath+"/"+created.Template.ID, ""); response.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d: %s", response.Code, response.Body)
	}
	if got := len(store.List()); got != 0 {
		t.Fatalf("templates after delete = %d, want 0", got)
	}
}
