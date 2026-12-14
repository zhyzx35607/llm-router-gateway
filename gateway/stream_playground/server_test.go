package stream_playground

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlerServesPageAssetsAndRejectsUnknownPaths(t *testing.T) {
	handler := NewHandler()
	for _, test := range []struct {
		path        string
		contentType string
		contains    string
	}{
		{path: "/", contentType: "text/html; charset=utf-8", contains: "流式调试台"},
		{path: "/app.js", contentType: "text/javascript; charset=utf-8", contains: "stream: true"},
		{path: "/app.css", contentType: "text/css; charset=utf-8", contains: ".conversation"},
		{path: "/stream-playground", contentType: "text/html; charset=utf-8", contains: "流式调试台"},
		{path: "/stream-playground/app.js", contentType: "text/javascript; charset=utf-8", contains: "stream: true"},
	} {
		t.Run(test.path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, test.path, nil)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
			}
			if got := response.Header().Get("Content-Type"); got != test.contentType {
				t.Fatalf("content type = %q, want %q", got, test.contentType)
			}
			if got := response.Header().Get("Cache-Control"); got != "no-cache" {
				t.Fatalf("cache control = %q, want %q", got, "no-cache")
			}
			if !strings.Contains(response.Body.String(), test.contains) {
				t.Fatalf("response does not contain %q", test.contains)
			}
		})
	}

	t.Run("HEAD", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodHead, "/app.js", nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
		}
		if got := response.Header().Get("Content-Type"); got != "text/javascript; charset=utf-8" {
			t.Fatalf("content type = %q, want %q", got, "text/javascript; charset=utf-8")
		}
		if got := response.Header().Get("Cache-Control"); got != "no-cache" {
			t.Fatalf("cache control = %q, want %q", got, "no-cache")
		}
		if response.Body.Len() != 0 {
			t.Fatalf("HEAD response body = %q, want empty", response.Body.String())
		}
	})

	t.Run("unsupported method", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodPost, "/", nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want %d", response.Code, http.StatusMethodNotAllowed)
		}
		if got := response.Header().Get("Allow"); got != "GET, HEAD" {
			t.Fatalf("Allow = %q, want %q", got, "GET, HEAD")
		}
	})

	for _, path := range []string{"/private", "/stream-playground/private"} {
		t.Run("unknown path "+path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, path, nil)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusNotFound {
				t.Fatalf("unknown path status = %d, want %d", response.Code, http.StatusNotFound)
			}
		})
	}
}
