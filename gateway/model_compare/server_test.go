package model_compare

import (
	"fmt"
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
