package model_playground

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlerServesEmbeddedPlaygroundAssets(t *testing.T) {
	handler := NewHandler()
	tests := []struct {
		path        string
		contentType string
		contains    string
	}{
		{"/model-playground/", "text/html; charset=utf-8", "模型试用"},
		{"/model-playground/app.js", "text/javascript; charset=utf-8", "v1/chat/completions"},
		{"/model-playground/app.css", "text/css; charset=utf-8", ".result-card"},
	}

	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodGet, test.path, nil)
			handler.ServeHTTP(response, request)

			if response.Code != http.StatusOK {
				t.Fatalf("GET %s status = %d", test.path, response.Code)
			}
			if got := response.Header().Get("Content-Type"); got != test.contentType {
				t.Fatalf("GET %s content type = %q", test.path, got)
			}
			if response.Header().Get("Cache-Control") != "no-cache" {
				t.Fatalf("GET %s cache control = %q", test.path, response.Header().Get("Cache-Control"))
			}
			if !strings.Contains(response.Body.String(), test.contains) {
				t.Fatalf("GET %s body does not contain %q", test.path, test.contains)
			}
		})
	}
}

func TestHandlerSupportsHeadAndRejectsOtherMethodsAndUnknownAssets(t *testing.T) {
	handler := NewHandler()
	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
		wantBody   bool
	}{
		{"head", http.MethodHead, "/model-playground/", http.StatusOK, false},
		{"unsupported method", http.MethodPost, "/model-playground/", http.StatusMethodNotAllowed, true},
		{"missing asset", http.MethodGet, "/model-playground/missing.js", http.StatusNotFound, true},
		{"traversal", http.MethodGet, "/model-playground/../README.md", http.StatusNotFound, true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			request := httptest.NewRequest(test.method, test.path, nil)
			handler.ServeHTTP(response, request)

			if response.Code != test.wantStatus {
				t.Fatalf("%s %s status = %d", test.method, test.path, response.Code)
			}
			if (response.Body.Len() > 0) != test.wantBody {
				t.Fatalf("%s %s body length = %d", test.method, test.path, response.Body.Len())
			}
			if test.method == http.MethodPost && response.Header().Get("Allow") != "GET, HEAD" {
				t.Fatalf("Allow header = %q", response.Header().Get("Allow"))
			}
		})
	}
}
