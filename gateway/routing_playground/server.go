// Package routing_playground serves the browser-based routing rule editor and
// stores ordered request-routing rules.
package routing_playground

import (
	"embed"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
)

//go:embed web/*
var assets embed.FS

// NewHandler serves the routing rule editor and its assets below
// /routing-playground.
func NewHandler() http.Handler {
	web, _ := fs.Sub(assets, "web")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "仅支持 GET 和 HEAD 请求", http.StatusMethodNotAllowed)
			return
		}

		if r.URL.Path != "/routing-playground" && !strings.HasPrefix(r.URL.Path, "/routing-playground/") {
			http.NotFound(w, r)
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/routing-playground")
		name = strings.TrimPrefix(name, "/")
		if name == "" {
			name = "index.html"
		}
		name = path.Clean(name)
		if name == "." || strings.HasPrefix(name, "../") {
			http.NotFound(w, r)
			return
		}
		data, err := fs.ReadFile(web, name)
		if err != nil {
			http.NotFound(w, r)
			return
		}

		contentType := mime.TypeByExtension(path.Ext(name))
		if path.Ext(name) == ".js" {
			contentType = "text/javascript; charset=utf-8"
		} else if path.Ext(name) == ".css" {
			contentType = "text/css; charset=utf-8"
		}
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodGet {
			_, _ = w.Write(data)
		}
	})
}
