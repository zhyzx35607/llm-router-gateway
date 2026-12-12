package gateway

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	requestcurl "github.com/zhyzx35607/llm-router-gateway/gateway/request_curl"
)

const requestCurlAPIPath = "/dashboard/api/request-curl"

func (g *Gateway) handleRequestCurl(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不受支持"})
		return
	}

	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	var input requestcurl.Request
	if err := decoder.Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求内容无效"})
		return
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求内容无效"})
		return
	}
	if !g.hasConfiguredModelAlias(input.Model) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请选择已配置的模型"})
		return
	}

	examples, err := requestcurl.Generate(requestCurlBaseURL(r), input)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无法生成请求示例"})
		return
	}
	writeJSON(w, http.StatusOK, examples)
}

func (g *Gateway) hasConfiguredModelAlias(alias string) bool {
	for _, model := range g.modelList {
		if model.Alias == alias {
			return true
		}
	}
	return false
}

func requestCurlBaseURL(r *http.Request) string {
	host := firstForwardedValue(r.Header.Get("X-Forwarded-Host"))
	if host == "" {
		host = r.Host
	}
	if host == "" && r.URL != nil {
		host = r.URL.Host
	}
	if host == "" {
		return ""
	}

	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	} else if r.URL != nil && (r.URL.Scheme == "http" || r.URL.Scheme == "https") {
		scheme = r.URL.Scheme
	}
	if forwardedProto := firstForwardedValue(r.Header.Get("X-Forwarded-Proto")); forwardedProto == "http" || forwardedProto == "https" {
		scheme = forwardedProto
	}

	return scheme + "://" + host
}

func firstForwardedValue(value string) string {
	if comma := strings.IndexByte(value, ','); comma >= 0 {
		value = value[:comma]
	}
	return strings.TrimSpace(value)
}
