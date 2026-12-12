package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestCurlAPIUsesIncomingOriginAndRedactsProviderSecret(t *testing.T) {
	const providerSecret = "configured-provider-secret-do-not-return"
	g := New(testConfig("http://upstream.invalid", providerSecret))
	requestBody := `{"model":"local","messages":[{"role":"user","content":"hello"}],"temperature":0,"max_tokens":32,"stream":true}`
	request := httptest.NewRequest(http.MethodPost, "http://internal:8080/dashboard/api/request-curl", strings.NewReader(requestBody))
	request.Header.Set("X-Forwarded-Host", "gateway.example")
	request.Header.Set("X-Forwarded-Proto", "https")
	recorder := httptest.NewRecorder()

	g.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("request-curl status = %d, body: %s", recorder.Code, recorder.Body.String())
	}
	var examples struct {
		Curl       string `json:"curl"`
		Python     string `json:"python"`
		JavaScript string `json:"javascript"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &examples); err != nil {
		t.Fatalf("decode examples: %v", err)
	}
	allExamples := examples.Curl + "\n" + examples.Python + "\n" + examples.JavaScript
	if examples.Curl == "" || examples.Python == "" || examples.JavaScript == "" {
		t.Fatalf("expected all generated examples, got %+v", examples)
	}
	for _, expected := range []string{
		"https://gateway.example/v1/chat/completions",
		"GATEWAY_API_KEY", `"model":"local"`, `"temperature":0`,
		`"max_tokens":32`, `"stream":true`,
	} {
		if !strings.Contains(allExamples, expected) {
			t.Errorf("generated examples do not contain %q:\n%s", expected, allExamples)
		}
	}
	if strings.Contains(recorder.Body.String(), providerSecret) {
		t.Fatal("generated examples exposed the configured provider API key")
	}
}

func TestRequestCurlAPIRejectsUnconfiguredModelWithoutEchoingSecrets(t *testing.T) {
	const providerSecret = "configured-provider-secret-do-not-return"
	g := New(testConfig("http://upstream.invalid", providerSecret))
	request := httptest.NewRequest(http.MethodPost, "http://gateway.example/dashboard/api/request-curl", strings.NewReader(
		`{"model":"unconfigured","messages":[{"role":"user","content":"hello"}]}`,
	))
	recorder := httptest.NewRecorder()

	g.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("unconfigured model status = %d, want %d. body: %s", recorder.Code, http.StatusBadRequest, recorder.Body.String())
	}
	if strings.Contains(recorder.Body.String(), providerSecret) {
		t.Fatal("error response exposed the configured provider API key")
	}
}

func TestRequestCurlAPIRequiresPostAndOneJSONDocument(t *testing.T) {
	g := New(testConfig("http://upstream.invalid", ""))

	getRecorder := httptest.NewRecorder()
	g.ServeHTTP(getRecorder, httptest.NewRequest(http.MethodGet, "http://gateway.example/dashboard/api/request-curl", nil))
	if getRecorder.Code != http.StatusMethodNotAllowed || getRecorder.Header().Get("Allow") != http.MethodPost {
		t.Fatalf("GET status/Allow = %d/%q, want 405/POST", getRecorder.Code, getRecorder.Header().Get("Allow"))
	}

	for _, body := range []string{
		`{"model":"local","messages":[{"role":"user","content":"hello"}]} {}`,
		`{"model":"local","messages":[{"role":"user","content":"hello"}]` + "\n",
	} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "http://gateway.example/dashboard/api/request-curl", strings.NewReader(body))
		g.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusBadRequest {
			t.Errorf("body %q status = %d, want %d", body, recorder.Code, http.StatusBadRequest)
		}
	}
}
