package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	requesttemplates "github.com/zhyzx35607/llm-router-gateway/gateway/request_templates"
)

func TestRequestTemplatesAPICRUDAndPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "request-templates.json")
	store, err := requesttemplates.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	server := New(Config{
		Providers:             []Provider{{Name: "test", Models: []ModelConfig{{Alias: "local", Model: "upstream-local"}}}},
		RequestTemplatesStore: store,
	})
	request := func(method, endpoint, body string) *httptest.ResponseRecorder {
		t.Helper()
		recorder := httptest.NewRecorder()
		server.ServeHTTP(recorder, httptest.NewRequest(method, endpoint, strings.NewReader(body)))
		return recorder
	}

	createResponse := request(http.MethodPost, requestTemplatesAPIPath, `{"name":"Example request","description":"Reusable request","request":{"model":"local","messages":[{"role":"user","content":"hello"}]}}`)
	if createResponse.Code != http.StatusCreated {
		t.Fatalf("create status = %d: %s", createResponse.Code, createResponse.Body)
	}
	var created requesttemplates.Template
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || created.Name != "Example request" {
		t.Fatalf("created template = %+v", created)
	}

	listResponse := request(http.MethodGet, requestTemplatesAPIPath, "")
	if listResponse.Code != http.StatusOK || !strings.Contains(listResponse.Body.String(), created.ID) {
		t.Fatalf("list response = %d: %s", listResponse.Code, listResponse.Body)
	}
	getResponse := request(http.MethodGet, requestTemplatesAPIPath+"/"+created.ID, "")
	if getResponse.Code != http.StatusOK {
		t.Fatalf("get status = %d: %s", getResponse.Code, getResponse.Body)
	}

	updateResponse := request(http.MethodPut, requestTemplatesAPIPath+"/"+created.ID, `{"name":"Updated request","request":{"model":"local","temperature":0.2}}`)
	if updateResponse.Code != http.StatusOK || !strings.Contains(updateResponse.Body.String(), `"name":"Updated request"`) {
		t.Fatalf("update response = %d: %s", updateResponse.Code, updateResponse.Body)
	}

	reopened, err := requesttemplates.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if saved, exists := reopened.Get(created.ID); !exists || saved.Name != "Updated request" {
		t.Fatalf("persisted template = %+v, exists=%t", saved, exists)
	}

	deleteResponse := request(http.MethodDelete, requestTemplatesAPIPath+"/"+created.ID, "")
	if deleteResponse.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d: %s", deleteResponse.Code, deleteResponse.Body)
	}
	deletedStore, err := requesttemplates.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := deletedStore.Get(created.ID); exists {
		t.Fatal("deleted template remains in the store")
	}
}

func TestRequestTemplatesAPIRejectsInvalidBodiesAndMethods(t *testing.T) {
	server := New(Config{})
	request := func(method, endpoint, body string) *httptest.ResponseRecorder {
		t.Helper()
		recorder := httptest.NewRecorder()
		server.ServeHTTP(recorder, httptest.NewRequest(method, endpoint, strings.NewReader(body)))
		return recorder
	}

	for _, body := range []string{
		`{"name":"bad","request":{}`,
		`{"name":"one","request":{}} {}`,
	} {
		response := request(http.MethodPost, requestTemplatesAPIPath, body)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("invalid body status = %d for %q: %s", response.Code, body, response.Body)
		}
	}
	oversized := `{"name":"large","request":{"content":"` + strings.Repeat("x", 1<<20) + `"}}`
	if response := request(http.MethodPost, requestTemplatesAPIPath, oversized); response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body status = %d", response.Code)
	}
	if response := request(http.MethodPut, requestTemplatesAPIPath, `{}`); response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("collection PUT status = %d", response.Code)
	}
	if response := request(http.MethodPost, requestTemplatesAPIPath+"/id", `{}`); response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("item POST status = %d", response.Code)
	}
}

func TestRequestTemplatesAPIRejectsOrOmitsSecrets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "request-templates.json")
	store, err := requesttemplates.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	server := New(Config{RequestTemplatesStore: store})
	secret := "sk-request-template-secret"
	body := `{"name":"Secret test","request":{"model":"local","api_key":"` + secret + `"}}`
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, requestTemplatesAPIPath, strings.NewReader(body)))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("secret template status = %d: %s", recorder.Code, recorder.Body)
	}
	if strings.Contains(recorder.Body.String(), secret) {
		t.Fatal("API response exposed a credential")
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(saved), secret) {
		t.Fatal("request template store persisted a credential")
	}
	if strings.Contains(string(saved), `"name":"Secret test"`) {
		t.Fatal("API persisted a request template containing a credential field")
	}
}

func TestLoadConfigOpensAndSeedsRequestTemplates(t *testing.T) {
	directory := t.TempDir()
	configPath := filepath.Join(directory, "gateway.yaml")
	config := `providers:
  - name: test
    base_url: http://127.0.0.1:1/v1
    models:
      - alias: configured-alias
        model: upstream-model
`
	if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadConfig(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.RequestTemplatesStore == nil {
		t.Fatal("request template store was not loaded")
	}
	if got := len(loaded.RequestTemplatesStore.List()); got == 0 {
		t.Fatal("request template examples were not seeded")
	}
	for _, template := range loaded.RequestTemplatesStore.List() {
		var requestBody map[string]any
		if err := json.Unmarshal(template.Request, &requestBody); err != nil {
			t.Fatalf("decode seeded request: %v", err)
		}
		if model, _ := requestBody["model"].(string); model == "configured-alias" {
			if _, err := os.Stat(filepath.Join(directory, "request-templates.json")); err != nil {
				t.Fatalf("default request template path was not created: %v", err)
			}
			return
		}
	}
	t.Fatal("seeded request examples do not use the first configured model alias")
}
