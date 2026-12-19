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
	requestBody := `{"model":"local","messages":[{"role":"user","content":"hello"}],"temperature":0,"max_tokens":32,"stream":true,"tools":[{"type":"function","function":{"name":"lookup","parameters":{"type":"object"}}}],"response_format":{"type":"json_object"},"vendor_options":{"reasoning_effort":"high","metadata":{"trace":true}}}`
	request := httptest.NewRequest(http.MethodPost, "http://internal:8080/dashboard/api/request-curl", strings.NewReader(requestBody))
	request.Header.Set("Origin", "https://gateway.example")
	request.Header.Set("X-Forwarded-Host", "attacker.example")
	request.Header.Set("X-Forwarded-Proto", "http")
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
	for exampleName, example := range map[string]string{
		"cURL": examples.Curl, "Python": examples.Python, "JavaScript": examples.JavaScript,
	} {
		if !strings.Contains(example, "https://gateway.example/v1/chat/completions") {
			t.Errorf("%s example does not use the incoming origin:\n%s", exampleName, example)
		}
	}
	for _, expected := range []string{
		"https://gateway.example/v1/chat/completions",
		"GATEWAY_API_KEY", `"model":"local"`, `"temperature":0`,
		`"max_tokens":32`, `"stream":true`,
		`"tools":[{"type":"function","function":{"name":"lookup","parameters":{"type":"object"}}}]`,
		`"response_format":{"type":"json_object"}`,
		`"vendor_options":{"reasoning_effort":"high","metadata":{"trace":true}}`,
	} {
		if !strings.Contains(allExamples, expected) {
			t.Errorf("generated examples do not contain %q:\n%s", expected, allExamples)
		}
	}
	if strings.Contains(recorder.Body.String(), "upstream.invalid") {
		t.Fatal("generated examples exposed the configured provider URL")
	}
	if strings.Contains(recorder.Body.String(), providerSecret) {
		t.Fatal("generated examples exposed the configured provider API key")
	}
}

func TestRequestCurlAPIIgnoresForwardedHeadersWithoutBrowserOrigin(t *testing.T) {
	g := New(testConfig("http://upstream.invalid", ""))
	request := httptest.NewRequest(http.MethodPost, "http://internal:8080/dashboard/api/request-curl", strings.NewReader(
		`{"model":"local","messages":[{"role":"user","content":"hello"}]}`,
	))
	request.Header.Set("X-Forwarded-Host", "attacker.example")
	request.Header.Set("X-Forwarded-Proto", "https")
	recorder := httptest.NewRecorder()

	g.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("request-curl status = %d, body: %s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "http://internal:8080/v1/chat/completions") {
		t.Fatalf("generated examples trusted forwarded headers: %s", recorder.Body.String())
	}
}

func TestRequestCurlAPIRejectsCredentialFields(t *testing.T) {
	g := New(testConfig("http://upstream.invalid", ""))
	for _, test := range []struct {
		name string
		body string
	}{
		{"top-level API key", `{"model":"local","messages":[{"role":"user","content":"hello"}],"api_key":"user-secret"}`},
		{"header authorization", `{"model":"local","messages":[{"role":"user","content":"hello","headers":{"Authorization":"user-secret"}}]}`},
		{"nested cookie", `{"model":"local","messages":[{"role":"user","content":"hello"}],"vendor_options":{"session_cookie":"user-secret"}}`},
		{"auth token", `{"model":"local","messages":[{"role":"user","content":"hello"}],"vendor_options":{"auth_token":"user-secret"}}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodPost, "http://gateway.example/dashboard/api/request-curl", strings.NewReader(test.body))
			g.ServeHTTP(recorder, request)
			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d. body: %s", recorder.Code, http.StatusBadRequest, recorder.Body.String())
			}
			if strings.Contains(recorder.Body.String(), "user-secret") {
				t.Fatal("error response exposed a credential value")
			}
		})
	}
}

func TestRequestCurlOriginRejectsInvalidOrigins(t *testing.T) {
	for _, origin := range []string{
		"null", "javascript://gateway.example", "https://user:secret@gateway.example",
		"https://gateway.example/path", "https://gateway.example/?query=1", "https://gateway.example#fragment",
	} {
		if got := requestCurlOrigin(origin); got != "" {
			t.Errorf("requestCurlOrigin(%q) = %q, want empty", origin, got)
		}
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

func TestRequestCurlAPIValidatesChatInput(testingContext *testing.T) {
	server := New(testConfig("http://upstream.invalid", ""))
	const userMessage = `{"role":"user","content":"hello"}`
	for _, test := range []struct {
		name       string
		body       string
		wantStatus int
	}{
		{"missing messages", `{"model":"local"}`, http.StatusBadRequest},
		{"system only", `{"model":"local","messages":[{"role":"system","content":"hello"}]}`, http.StatusBadRequest},
		{"missing content", `{"model":"local","messages":[{"role":"user"}]}`, http.StatusBadRequest},
		{"blank user message", `{"model":"local","messages":[{"role":"user","content":" \t\n"}]}`, http.StatusBadRequest},
		{"empty user content parts", `{"model":"local","messages":[{"role":"user","content":[]}]}`, http.StatusBadRequest},
		{"invalid numeric user content", `{"model":"local","messages":[{"role":"user","content":1}]}`, http.StatusBadRequest},
		{"valid structured user content", `{"model":"local","messages":[{"role":"user","content":[{"type":"text","text":"hello"}]}]}`, http.StatusOK},
		{"low temperature", `{"model":"local","messages":[` + userMessage + `],"temperature":-0.1}`, http.StatusBadRequest},
		{"high temperature", `{"model":"local","messages":[` + userMessage + `],"temperature":2.1}`, http.StatusBadRequest},
		{"zero tokens", `{"model":"local","messages":[` + userMessage + `],"max_tokens":0}`, http.StatusBadRequest},
		{"negative tokens", `{"model":"local","messages":[` + userMessage + `],"max_tokens":-1}`, http.StatusBadRequest},
		{"optional fields omitted", `{"model":"local","messages":[{"role":"user","content":""},` + userMessage + `]}`, http.StatusOK},
		{"valid boundaries", `{"model":"local","messages":[` + userMessage + `],"temperature":2,"max_tokens":1}`, http.StatusOK},
	} {
		testingContext.Run(test.name, func(subtest *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodPost, requestCurlAPIPath, strings.NewReader(test.body))
			server.ServeHTTP(recorder, request)
			if recorder.Code != test.wantStatus {
				subtest.Fatalf("status = %d, want %d. body: %s", recorder.Code, test.wantStatus, recorder.Body.String())
			}
		})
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
