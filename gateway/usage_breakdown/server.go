// Package usage_breakdown serves the standalone usage and cost breakdown page.
package usage_breakdown

import (
	"embed"
	"net/http"
	"strings"
)

//go:embed web/*
var assets embed.FS

// NewHandler serves the page and static assets at /usage-breakdown/.
func NewHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "仅支持 GET 和 HEAD 请求", http.StatusMethodNotAllowed)
			return
		}

		name := strings.TrimPrefix(r.URL.Path, "/usage-breakdown")
		var contentType string
		switch name {
		case "", "/", "/index.html":
			name, contentType = "/index.html", "text/html; charset=utf-8"
		case "/app.css":
			contentType = "text/css; charset=utf-8"
		case "/app.js":
			contentType = "text/javascript; charset=utf-8"
		default:
			http.NotFound(w, r)
			return
		}
		data, err := assets.ReadFile("web" + name)
		if err != nil {
			http.NotFound(w, r)
			return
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
