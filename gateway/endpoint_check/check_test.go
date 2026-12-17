package endpoint_check

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCheckClassifiesHTTPResponsesAndUsesBearerKey(t *testing.T) {
	const apiKey = "endpoint-test-secret"
	testCases := []struct {
		name    string
		code    int
		status  string
		message string
	}{
		{name: "success", code: http.StatusOK, status: StatusSuccess, message: "服务可访问。"},
		{name: "bad request", code: http.StatusBadRequest, status: StatusConfigError, message: "HTTP 400"},
		{name: "unauthorized", code: http.StatusUnauthorized, status: StatusConfigError, message: "HTTP 401"},
		{name: "forbidden", code: http.StatusForbidden, status: StatusConfigError, message: "HTTP 403"},
		{name: "not found", code: http.StatusNotFound, status: StatusConfigError, message: "HTTP 404"},
		{name: "other client error", code: http.StatusUnprocessableEntity, status: StatusConfigError, message: "HTTP 422"},
		{name: "rate limited", code: http.StatusTooManyRequests, status: StatusUnreachable, message: "HTTP 429"},
		{name: "server error", code: http.StatusServiceUnavailable, status: StatusUnreachable, message: "HTTP 503"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/models" {
					t.Errorf("request path = %q, want /v1/models", r.URL.Path)
				}
				if got := r.Header.Get("Authorization"); got != "Bearer "+apiKey {
					t.Errorf("Authorization = %q, want configured Bearer key", got)
				}
				w.WriteHeader(testCase.code)
				_, _ = fmt.Fprint(w, "upstream body includes "+apiKey)
			}))
			defer server.Close()

			result := Check(context.Background(), Target{Name: "demo", BaseURL: server.URL + "/v1/", APIKey: apiKey})
			if result.Name != "demo" || result.Status != testCase.status || result.StatusCode != testCase.code {
				t.Fatalf("Check() = %+v", result)
			}
			if result.DurationMS < 0 || !strings.Contains(result.Message, testCase.message) {
				t.Errorf("duration/message = %d/%q, want message containing %q", result.DurationMS, result.Message, testCase.message)
			}
			if strings.Contains(result.Message, apiKey) || strings.Contains(result.Message, "upstream body") {
				t.Errorf("result disclosed key or response body: %q", result.Message)
			}
		})
	}
}

func TestCheckReportsInvalidURLWithoutLeakingCredentials(t *testing.T) {
	const secret = "url-secret"
	result := Check(context.Background(), Target{Name: "bad", BaseURL: "https://user:" + secret + "@%", APIKey: secret})
	if result.Status != StatusConfigError || result.StatusCode != 0 {
		t.Fatalf("Check() = %+v", result)
	}
	if !strings.Contains(result.Message, "配置错误") || strings.Contains(result.Message, secret) {
		t.Errorf("invalid URL message = %q", result.Message)
	}
}

func TestCheckRejectsLineBreaksInAPIKey(t *testing.T) {
	for _, apiKey := range []string{"safe\rsecret", "safe\nsecret"} {
		result := Check(context.Background(), Target{Name: "bad-key", BaseURL: "http://127.0.0.1:1", APIKey: apiKey})
		if result.Status != StatusConfigError || result.StatusCode != 0 {
			t.Fatalf("Check() = %+v, want config_error for invalid API Key", result)
		}
		if !strings.Contains(result.Message, "配置错误") || strings.Contains(result.Message, "safe") || strings.Contains(result.Message, "secret") {
			t.Errorf("invalid API Key message disclosed credentials or was not localized: %q", result.Message)
		}
	}
}

func TestCheckDoesNotFollowRedirectsWithConfiguredCredentials(t *testing.T) {
	const apiKey = "redirect-test-secret"
	var redirectedAuthorization string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			http.Redirect(w, r, "/capture", http.StatusFound)
			return
		}
		redirectedAuthorization = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	result := Check(context.Background(), Target{Name: "redirect", BaseURL: server.URL + "/v1", APIKey: apiKey})
	if result.Status != StatusConfigError || result.StatusCode != http.StatusFound {
		t.Fatalf("Check() = %+v, want redirect rejected as configuration error", result)
	}
	if redirectedAuthorization != "" {
		t.Errorf("redirect request forwarded Authorization: %q", redirectedAuthorization)
	}
}

func TestCheckReportsTimeoutAsUnreachable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	result := Check(ctx, Target{Name: "slow", BaseURL: server.URL})
	if result.Status != StatusUnreachable || result.StatusCode != 0 || !strings.Contains(result.Message, "超时") {
		t.Fatalf("Check() = %+v", result)
	}
}

func TestCheckAllPreservesTargetOrder(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	results := CheckAll(context.Background(), []Target{
		{Name: "first", BaseURL: server.URL},
		{Name: "second", BaseURL: server.URL},
	})
	if len(results) != 2 || results[0].Name != "first" || results[1].Name != "second" {
		t.Fatalf("CheckAll() = %+v", results)
	}
}
