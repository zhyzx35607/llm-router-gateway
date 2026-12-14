package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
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
	config := Config{
		Providers:             []Provider{{Name: "test", Models: []ModelConfig{{Alias: "local", Model: "upstream-local"}}}},
		RequestTemplatesStore: store,
	}
	server := New(config)
	request := func(method, endpoint, body string) *httptest.ResponseRecorder {
		t.Helper()
		recorder := httptest.NewRecorder()
		server.ServeHTTP(recorder, httptest.NewRequest(method, endpoint, strings.NewReader(body)))
		return recorder
	}

	createRequest := `{"model":"{{模型}}","messages":[{"role":"user","content":"请根据 {{主题}} 回答 {{长度}}"}],"metadata":{"project":"{{项目名}}"}}`
	createResponse := request(http.MethodPost, requestTemplatesAPIPath, `{"name":"Example request","description":"Reusable request","request":`+createRequest+`}`)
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
	assertRequestTemplateJSON(t, created, createRequest)

	getResponse := request(http.MethodGet, requestTemplatesAPIPath+"/"+created.ID, "")
	if getResponse.Code != http.StatusOK {
		t.Fatalf("get status = %d: %s", getResponse.Code, getResponse.Body)
	}
	var fetched requesttemplates.Template
	if err := json.Unmarshal(getResponse.Body.Bytes(), &fetched); err != nil {
		t.Fatal(err)
	}
	assertRequestTemplateJSON(t, fetched, createRequest)

	updatedRequest := `{"model":"local","messages":[{"role":"user","content":"{{输入内容}}"}],"metadata":{"project":"{{项目名}}","count":"{{数量}}"},"temperature":0.2,"stream":false}`
	updateResponse := request(http.MethodPut, requestTemplatesAPIPath+"/"+created.ID, `{"name":"Updated request","request":`+updatedRequest+`}`)
	if updateResponse.Code != http.StatusOK || !strings.Contains(updateResponse.Body.String(), `"name":"Updated request"`) {
		t.Fatalf("update response = %d: %s", updateResponse.Code, updateResponse.Body)
	}
	var updated requesttemplates.Template
	if err := json.Unmarshal(updateResponse.Body.Bytes(), &updated); err != nil {
		t.Fatal(err)
	}
	assertRequestTemplateJSON(t, updated, updatedRequest)

	reopened, err := requesttemplates.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	config.RequestTemplatesStore = reopened
	server = New(config)
	listResponse := request(http.MethodGet, requestTemplatesAPIPath, "")
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list status = %d: %s", listResponse.Code, listResponse.Body)
	}
	var listed struct {
		Templates []requesttemplates.Template `json:"templates"`
	}
	if err := json.Unmarshal(listResponse.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(listed.Templates, func(template requesttemplates.Template) bool {
		return template.ID == created.ID
	})
	if index == -1 || listed.Templates[index].Name != "Updated request" {
		t.Fatalf("updated template %s missing from reopened list: %s", created.ID, listResponse.Body)
	}
	assertRequestTemplateJSON(t, listed.Templates[index], updatedRequest)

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

func assertRequestTemplateJSON(t *testing.T, template requesttemplates.Template, expected string) {
	t.Helper()
	var got, want any
	if err := json.Unmarshal(template.Request, &got); err != nil {
		t.Fatalf("decode request template JSON: %v", err)
	}
	if err := json.Unmarshal([]byte(expected), &want); err != nil {
		t.Fatalf("decode expected request JSON: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("request template JSON = %s, want %s", template.Request, expected)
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
