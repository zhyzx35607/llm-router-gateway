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
		{path: "/vision-playground", contentType: "text/html; charset=utf-8", contains: "视觉与流式调试台"},
		{path: "/vision-playground/app.js", contentType: "text/javascript; charset=utf-8", contains: "image_url"},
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
			if !strings.Contains(response.Body.String(), test.contains) {
				t.Fatalf("response does not contain %q", test.contains)
			}
		})
	}

	request := httptest.NewRequest(http.MethodGet, "/private", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("unknown path status = %d, want %d", response.Code, http.StatusNotFound)
	}
}

func TestPlaygroundUsesGatewayModelAndStreamingChatEndpoints(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/app.js", nil)
	response := httptest.NewRecorder()
	NewHandler().ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("app.js status = %d, want %d", response.Code, http.StatusOK)
	}

	script := response.Body.String()
	for _, contract := range []string{
		"fetch('/v1/models'",
		"fetch('/v1/chat/completions'",
		"stream: true",
	} {
		if !strings.Contains(script, contract) {
			t.Errorf("served playground script does not use gateway contract %q", contract)
		}
	}
}
