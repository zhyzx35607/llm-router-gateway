package gateway

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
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
	hasUserMessage := slices.ContainsFunc(input.Messages, func(message requestcurl.Message) bool {
		return message.Role == "user" && hasRequestMessageContent(message.Content)
	})
	if !hasUserMessage {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请输入用户消息"})
		return
	}
	if input.Temperature != nil && (*input.Temperature < 0 || *input.Temperature > 2) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "temperature 必须在 0 到 2 之间"})
		return
	}
	if input.MaxTokens != nil && *input.MaxTokens <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "max_tokens 必须是正整数"})
		return
	}

	examples, err := requestcurl.Generate(requestCurlBaseURL(r), input)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无法生成请求示例"})
		return
	}
	writeJSON(w, http.StatusOK, examples)
}

func hasRequestMessageContent(content any) bool {
	switch value := content.(type) {
	case nil:
		return false
	case string:
		return strings.TrimSpace(value) != ""
	case []any:
		return len(value) > 0
	default:
		return false
	}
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
	if origin := requestCurlOrigin(r.Header.Get("Origin")); origin != "" {
		return origin
	}

	host := r.Host
	if host == "" {
		if r.URL != nil {
			host = r.URL.Host
		}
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

	return scheme + "://" + host
}

func requestCurlOrigin(value string) string {
	origin, err := url.Parse(strings.TrimSpace(value))
	if err != nil || (origin.Scheme != "http" && origin.Scheme != "https") ||
		origin.Host == "" || origin.User != nil || (origin.Path != "" && origin.Path != "/") ||
		origin.RawQuery != "" || origin.Fragment != "" {
		return ""
	}
	return origin.Scheme + "://" + origin.Host
}
