package gateway

import (
	"bufio"
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

//go:embed web/*
var dashboardFiles embed.FS

type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type RequestRecord struct {
	ID        string `json:"id"`
	CreatedAt string `json:"created_at"`
	Model     string `json:"model"`
	Upstream  string `json:"upstream"`
	LatencyMS int64  `json:"latency_ms"`
	Usage     *Usage `json:"usage"`
	Content   string `json:"content"`
	Status    string `json:"status"`
}

type Gateway struct {
	models    map[string]Model
	modelList []Model
	client    *http.Client
	mu        sync.RWMutex
	recent    []RequestRecord
}

func New(config Config) *Gateway {
	models := config.Models()
	byAlias := make(map[string]Model, len(models))
	for _, model := range models {
		byAlias[model.Alias] = model
	}
	return &Gateway{
		models:    byAlias,
		modelList: models,
		client:    &http.Client{},
	}
}

func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/v1/models" && r.Method == http.MethodGet:
		g.handleModels(w)
	case r.URL.Path == "/v1/chat/completions" && r.Method == http.MethodPost:
		g.handleChat(w, r)
	case r.URL.Path == "/api/requests" && r.Method == http.MethodGet:
		g.handleRequests(w)
	case strings.HasPrefix(r.URL.Path, "/v1/") || strings.HasPrefix(r.URL.Path, "/api/"):
		http.NotFound(w, r)
	default:
		g.handleDashboard(w, r)
	}
}

func (g *Gateway) handleModels(w http.ResponseWriter) {
	type item struct {
		ID      string `json:"id"`
		Object  string `json:"object"`
		Created int64  `json:"created"`
		OwnedBy string `json:"owned_by"`
	}
	data := make([]item, 0, len(g.modelList))
	for _, model := range g.modelList {
		data = append(data, item{ID: model.Alias, Object: "model", OwnedBy: model.Provider.Name})
	}
	writeJSON(w, http.StatusOK, map[string]any{"object": "list", "data": data})
}

func (g *Gateway) handleRequests(w http.ResponseWriter) {
	g.mu.RLock()
	requests := append([]RequestRecord{}, g.recent...)
	g.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{"requests": requests})
}

func (g *Gateway) handleDashboard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/")
	if path == "" {
		path = "index.html"
	}
	data, err := dashboardFiles.ReadFile("web/" + path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	contentType := "text/html; charset=utf-8"
	if strings.HasSuffix(path, ".js") {
		contentType = "text/javascript; charset=utf-8"
	} else if strings.HasSuffix(path, ".css") {
		contentType = "text/css; charset=utf-8"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		_, _ = w.Write(data)
	}
}

func (g *Gateway) handleChat(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	var input map[string]json.RawMessage
	if err := json.Unmarshal(body, &input); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	var alias string
	if err := json.Unmarshal(input["model"], &alias); err != nil || alias == "" {
		http.Error(w, "model must name a configured alias", http.StatusBadRequest)
		return
	}
	model, ok := g.models[alias]
	if !ok {
		http.Error(w, "unknown model alias", http.StatusBadRequest)
		return
	}
	var stream bool
	_ = json.Unmarshal(input["stream"], &stream)
	if stream {
		var options map[string]json.RawMessage
		_ = json.Unmarshal(input["stream_options"], &options)
		if options == nil {
			options = make(map[string]json.RawMessage)
		}
		if _, requested := options["include_usage"]; !requested {
			options["include_usage"] = json.RawMessage("true")
		}
		input["stream_options"], _ = json.Marshal(options)
	}
	upstreamURL, err := completionURL(model.Provider.BaseURL)
	if err != nil {
		http.Error(w, "invalid upstream URL", http.StatusBadGateway)
		return
	}
	input["model"], _ = json.Marshal(model.Model)
	upstreamBody, err := json.Marshal(input)
	if err != nil {
		http.Error(w, "could not encode upstream request", http.StatusBadRequest)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, upstreamURL, bytes.NewReader(upstreamBody))
	if err != nil {
		http.Error(w, "could not create upstream request", http.StatusBadGateway)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if stream {
		req.Header.Set("Accept", "text/event-stream")
	}
	if model.Provider.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+model.Provider.APIKey)
	}
	started := time.Now()
	response, err := g.client.Do(req)
	if err != nil {
		record := g.newRecord(model, "failed", nil, "", time.Since(started))
		g.addRecord(record)
		http.Error(w, "upstream request failed", http.StatusBadGateway)
		return
	}
	defer response.Body.Close()
	if stream && response.StatusCode < 300 {
		g.forwardStream(w, response, model, started)
		return
	}
	g.forwardResponse(w, response, model, started)
}

func (g *Gateway) forwardResponse(w http.ResponseWriter, response *http.Response, model Model, started time.Time) {
	body, err := io.ReadAll(response.Body)
	if err != nil {
		g.addRecord(g.newRecord(model, "failed", nil, "", time.Since(started)))
		http.Error(w, "could not read upstream response", http.StatusBadGateway)
		return
	}
	var result struct {
		Usage   *Usage `json:"usage"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	_ = json.Unmarshal(body, &result)
	content := ""
	if len(result.Choices) > 0 {
		content = result.Choices[0].Message.Content
	}
	status := "completed"
	if response.StatusCode >= 300 {
		status = "failed"
	}
	g.addRecord(g.newRecord(model, status, result.Usage, content, time.Since(started)))
	copyResponseHeaders(w.Header(), response.Header)
	w.WriteHeader(response.StatusCode)
	_, _ = w.Write(body)
}

func (g *Gateway) forwardStream(w http.ResponseWriter, response *http.Response, model Model, started time.Time) {
	copyResponseHeaders(w.Header(), response.Header)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(response.StatusCode)
	flusher, _ := w.(http.Flusher)
	reader := bufio.NewReader(response.Body)
	content := strings.Builder{}
	var usage *Usage
	status := "completed"
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			if _, writeErr := w.Write(line); writeErr != nil {
				status = "failed"
				break
			}
			if flusher != nil {
				flusher.Flush()
			}
			if strings.HasPrefix(string(line), "data:") {
				parseChunk(bytes.TrimSpace(bytes.TrimPrefix(line, []byte("data:"))), &content, &usage)
			}
		}
		if err != nil {
			if err != io.EOF {
				status = "failed"
			}
			break
		}
	}
	g.addRecord(g.newRecord(model, status, usage, content.String(), time.Since(started)))
}

func parseChunk(data []byte, content *strings.Builder, usage **Usage) {
	if len(data) == 0 || bytes.Equal(data, []byte("[DONE]")) {
		return
	}
	var chunk struct {
		Usage   *Usage `json:"usage"`
		Choices []struct {
			Delta struct {
				Content string `json:"content"`
			} `json:"delta"`
			Text string `json:"text"`
		} `json:"choices"`
	}
	if json.Unmarshal(data, &chunk) != nil {
		return
	}
	if chunk.Usage != nil {
		*usage = chunk.Usage
	}
	for _, choice := range chunk.Choices {
		content.WriteString(choice.Delta.Content)
		content.WriteString(choice.Text)
	}
}

func (g *Gateway) newRecord(model Model, status string, usage *Usage, content string, latency time.Duration) RequestRecord {
	if len([]rune(content)) > 12000 {
		content = string([]rune(content)[:12000])
	}
	return RequestRecord{
		ID:        fmt.Sprintf("%d", time.Now().UnixNano()),
		CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Model:     model.Alias,
		Upstream:  displayUpstream(model.Provider),
		LatencyMS: latency.Milliseconds(),
		Usage:     usage,
		Content:   content,
		Status:    status,
	}
}

func (g *Gateway) addRecord(record RequestRecord) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.recent = append([]RequestRecord{record}, g.recent...)
	if len(g.recent) > 50 {
		g.recent = g.recent[:50]
	}
}

func completionURL(base string) (string, error) {
	parsed, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil {
		return "", err
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/") + "/chat/completions"
	return parsed.String(), nil
}

func displayUpstream(provider Provider) string {
	parsed, err := url.Parse(provider.BaseURL)
	if err != nil {
		return provider.Name
	}
	return provider.Name + " (" + parsed.Host + strings.TrimRight(parsed.Path, "/") + ")"
}

func copyResponseHeaders(destination, source http.Header) {
	for _, name := range []string{"Content-Type", "Cache-Control", "X-Request-Id", "Retry-After"} {
		if value := source.Get(name); value != "" {
			destination.Set(name, value)
		}
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
