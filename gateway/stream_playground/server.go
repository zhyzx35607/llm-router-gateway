// Package stream_playground serves the gateway's browser-based streaming chat.
package stream_playground

import (
	"embed"
	"net/http"
	"strings"
)

//go:embed web/index.html web/app.css web/app.js
var assets embed.FS

// NewHandler serves the standalone page and its static assets. Mount it below
// /stream-playground or /vision-playground.
func NewHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "仅支持 GET 和 HEAD 请求", http.StatusMethodNotAllowed)
			return
		}

		path := r.URL.Path
		for _, prefix := range []string{"/stream-playground", "/vision-playground"} {
			if path == prefix || strings.HasPrefix(path, prefix+"/") {
				path = strings.TrimPrefix(path, prefix)
				break
			}
		}
		path = strings.TrimPrefix(path, "/")
		if path == "" {
			path = "index.html"
		}
		var contentType string
		switch path {
		case "index.html":
			contentType = "text/html; charset=utf-8"
		case "app.css":
			contentType = "text/css; charset=utf-8"
		case "app.js":
			contentType = "text/javascript; charset=utf-8"
		default:
			http.NotFound(w, r)
			return
		}
		data, err := assets.ReadFile("web/" + path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodGet {
			_, _ = w.Write(data)
		}
	})
}
