package model_compare

import (
	"bufio"
	"bytes"
	"context"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/gateway/request_preview"
)

//go:embed web/*
var dashboard embed.FS

// Config declares the models available to the comparison workspace.
type Config struct {
	Models []Model `json:"models"`
}

// Model is either a local fixture model or an OpenAI-compatible chat route.
type Model struct {
	ID                   string  `json:"id"`
	Name                 string  `json:"name"`
	Provider             string  `json:"provider"`
	Route                string  `json:"route"`
	Model                string  `json:"model,omitempty"`
	BaseURL              string  `json:"base_url,omitempty"`
	APIKeyEnv            string  `json:"api_key_env,omitempty"`
	Style                string  `json:"style,omitempty"`
	DelayMS              int     `json:"delay_ms,omitempty"`
	InputCostPerMillion  float64 `json:"input_cost_per_million,omitempty"`
	OutputCostPerMillion float64 `json:"output_cost_per_million,omitempty"`
}

// Image carries a browser or CLI data URI through to compatible providers.
type Image struct {
	Name     string `json:"name"`
	MIMEType string `json:"mime_type"`
	Data     string `json:"data"`
}

type compareRequest struct {
	Models    []string                  `json:"models"`
	Prompt    string                    `json:"prompt"`
	Messages  []request_preview.Message `json:"messages,omitempty"`
	MaxOutput int                       `json:"max_output,omitempty"`
	Images    []Image                   `json:"images,omitempty"`
}

type previewRequest struct {
	Models    []string                  `json:"models"`
	Messages  []request_preview.Message `json:"messages"`
	MaxOutput int                       `json:"max_output"`
}

type previewModel struct {
	ID                     string   `json:"id"`
	Name                   string   `json:"name"`
	Provider               string   `json:"provider"`
	Route                  string   `json:"route"`
	InputCost              *float64 `json:"input_cost"`
	OutputCostMin          *float64 `json:"output_cost_min"`
	OutputCostMax          *float64 `json:"output_cost_max"`
	TotalCostMin           *float64 `json:"total_cost_min"`
	TotalCostMax           *float64 `json:"total_cost_max"`
	InputPricingAvailable  bool     `json:"input_pricing_available"`
	OutputPricingAvailable bool     `json:"output_pricing_available"`
}

type previewResponse struct {
	InputTokens     int            `json:"input_tokens"`
	MaxOutputTokens int            `json:"max_output_tokens"`
	CountingMethod  string         `json:"counting_method"`
	Limitations     string         `json:"limitations"`
	Currency        string         `json:"currency"`
	Models          []previewModel `json:"models"`
}

// Usage contains provider token counts, or estimates when a route omits them.
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// Result is a single model's comparable response and routing metadata.
type Result struct {
	Model            string  `json:"model"`
	Provider         string  `json:"provider"`
	Route            string  `json:"route"`
	LatencyMS        int64   `json:"latency_ms"`
	Usage            Usage   `json:"usage"`
	EstimatedCostUSD float64 `json:"estimated_cost_usd"`
	Response         string  `json:"response"`
	Error            string  `json:"error"`
}

type event struct {
	Type   string  `json:"type"`
	Model  string  `json:"model,omitempty"`
	Text   string  `json:"text,omitempty"`
	Result *Result `json:"result,omitempty"`
}

// LoadConfig reads and validates the configured comparison models.
func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read model config: %w", err)
	}
	var config Config
	if err := json.Unmarshal(data, &config); err != nil {
		return Config{}, fmt.Errorf("parse model config: %w", err)
	}
	if len(config.Models) == 0 {
		return Config{}, errors.New("model config has no models")
	}
	seen := make(map[string]bool)
	for i := range config.Models {
		model := &config.Models[i]
		if model.ID == "" || model.Name == "" {
			return Config{}, fmt.Errorf("model %d must have an id and name", i)
		}
		if seen[model.ID] {
			return Config{}, fmt.Errorf("duplicate model id %q", model.ID)
		}
		seen[model.ID] = true
		if model.Provider != "fixture" && model.Provider != "openai" {
			return Config{}, fmt.Errorf("model %q has unsupported provider %q", model.ID, model.Provider)
		}
		if model.Route == "" {
			model.Route = model.Provider + "/" + model.ID
		}
		if model.Provider == "openai" {
			if model.Model == "" {
				return Config{}, fmt.Errorf("OpenAI-compatible model %q needs a model", model.ID)
			}
			if _, err := openAIEndpoint(model.BaseURL); err != nil {
				return Config{}, fmt.Errorf("OpenAI-compatible model %q has an invalid base_url", model.ID)
			}
		}
	}
	return config, nil
}

// Server exposes the dashboard and model comparison API.
type Server struct {
	models map[string]Model
	list   []Model
	client *http.Client
}

// NewServer creates a server from an already loaded configuration.
func NewServer(config Config) *Server {
	models := make(map[string]Model, len(config.Models))
	for _, model := range config.Models {
		models[model.ID] = model
	}
	return &Server{models: models, list: config.Models, client: &http.Client{Timeout: 2 * time.Minute}}
}

// Handler returns the HTTP handler for the dashboard, model list, and compare API.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	web, _ := fs.Sub(dashboard, "web")
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		name := "index.html"
		if r.URL.Path != "/" {
			name = path.Clean(strings.TrimPrefix(r.URL.Path, "/"))
			if name == "." || strings.HasPrefix(name, "../") {
				http.NotFound(w, r)
				return
			}
		}
		data, err := fs.ReadFile(web, name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		contentType := mime.TypeByExtension(path.Ext(name))
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write(data)
	})
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			methodNotAllowed(w)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/api/models", s.handleModels)
	mux.HandleFunc("/api/request-preview", s.handleRequestPreview)
	mux.HandleFunc("/api/model-compare", s.handleCompare)
	return mux
}

func (s *Server) handleRequestPreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
	var request previewRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		http.Error(w, "invalid preview request: "+err.Error(), http.StatusBadRequest)
		return
	}
	if len(request.Messages) == 0 {
		http.Error(w, "at least one conversation message is required", http.StatusBadRequest)
		return
	}
	selected := make([]request_preview.Model, 0, len(s.list))
	if len(request.Models) == 0 {
		request.Models = make([]string, 0, len(s.list))
		for _, model := range s.list {
			request.Models = append(request.Models, model.ID)
		}
	}
	seen := make(map[string]bool, len(request.Models))
	for _, id := range request.Models {
		model, ok := s.models[id]
		if !ok {
			http.Error(w, "unknown model: "+id, http.StatusBadRequest)
			return
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		selected = append(selected, request_preview.Model{
			ID: model.ID, Name: model.Name, Provider: model.Provider, Route: model.Route,
			InputCostPerMillion:  model.InputCostPerMillion,
			OutputCostPerMillion: model.OutputCostPerMillion,
		})
	}
	preview, err := request_preview.Estimate(request.Messages, request.MaxOutput, selected)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	result := previewResponse{
		InputTokens: preview.InputTokens, MaxOutputTokens: preview.MaxOutputTokens,
		CountingMethod: preview.CountingMethod, Limitations: preview.Limitations,
		Currency: preview.Currency, Models: make([]previewModel, 0, len(preview.Models)),
	}
	for _, model := range preview.Models {
		item := previewModel{
			ID: model.ID, Name: model.Name, Provider: model.Provider, Route: model.Route,
			InputCost: model.InputCost, OutputCostMin: model.OutputCostMin, OutputCostMax: model.OutputCostMax,
			InputPricingAvailable: model.InputPricingAvailable, OutputPricingAvailable: model.OutputPricingAvailable,
		}
		if model.InputPricingAvailable && model.OutputPricingAvailable {
			minimum := *model.InputCost + *model.OutputCostMin
			maximum := *model.InputCost + *model.OutputCostMax
			item.TotalCostMin = &minimum
			item.TotalCostMax = &maximum
		}
		result.Models = append(result.Models, item)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

func (s *Server) handleModels(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	type modelOption struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Provider string `json:"provider"`
		Route    string `json:"route"`
	}
	options := make([]modelOption, 0, len(s.list))
	for _, model := range s.list {
		options = append(options, modelOption{ID: model.ID, Name: model.Name, Provider: model.Provider, Route: model.Route})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"models": options})
}

func (s *Server) handleCompare(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
	var request compareRequest
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&request); err != nil {
		http.Error(w, "invalid comparison request: "+err.Error(), http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(request.Prompt) == "" && len(request.Messages) == 0 {
		http.Error(w, "prompt is required", http.StatusBadRequest)
		return
	}
	if request.MaxOutput < 0 {
		http.Error(w, "max output must be zero or greater", http.StatusBadRequest)
		return
	}
	if len(request.Models) == 0 || len(request.Models) > 8 {
		http.Error(w, "select between 1 and 8 models", http.StatusBadRequest)
		return
	}
	selected := make([]Model, 0, len(request.Models))
	seen := make(map[string]bool)
	for _, id := range request.Models {
		model, ok := s.models[id]
		if !ok {
			http.Error(w, "unknown model: "+id, http.StatusBadRequest)
			return
		}
		if !seen[id] {
			selected = append(selected, model)
			seen[id] = true
		}
	}
	if len(selected) == 0 {
		http.Error(w, "select at least one model", http.StatusBadRequest)
		return
	}
	if err := validateImages(request.Images); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	flusher, canFlush := w.(http.Flusher)
	enc := json.NewEncoder(w)
	ctx := r.Context()
	events := make(chan event, 32)
	for _, model := range selected {
		go func(model Model) {
			result := s.compareOne(ctx, model, request, func(text string) {
				select {
				case events <- event{Type: "delta", Model: model.ID, Text: text}:
				case <-ctx.Done():
				}
			})
			select {
			case events <- event{Type: "result", Result: &result}:
			case <-ctx.Done():
			}
		}(model)
	}
	finished := 0
	for finished < len(selected) {
		select {
		case <-ctx.Done():
			return
		case item := <-events:
			if err := enc.Encode(item); err != nil {
				return
			}
			if canFlush {
				flusher.Flush()
			}
			if item.Type == "result" {
				finished++
			}
		}
	}
	_ = enc.Encode(event{Type: "done"})
	if canFlush {
		flusher.Flush()
	}
}

func validateImages(images []Image) error {
	for _, image := range images {
		if !strings.HasPrefix(strings.ToLower(image.MIMEType), "image/") {
			return fmt.Errorf("%q is not an image", image.Name)
		}
		prefix := "data:" + image.MIMEType + ";base64,"
		if !strings.HasPrefix(image.Data, prefix) {
			return fmt.Errorf("%q must be a base64 image data URI", image.Name)
		}
		if _, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(image.Data, prefix)); err != nil {
			return fmt.Errorf("%q has invalid image data", image.Name)
		}
	}
	return nil
}

func (s *Server) compareOne(ctx context.Context, model Model, request compareRequest, emit func(string)) Result {
	started := time.Now()
	result := Result{Model: model.ID, Provider: model.Provider, Route: model.Route, Response: "", Error: ""}
	var usage Usage
	var response string
	var err error
	prompt := requestPrompt(request)
	switch model.Provider {
	case "fixture":
		response, usage, err = s.runFixture(ctx, model, prompt, emit)
	case "openai":
		response, usage, err = s.runOpenAI(ctx, model, request, emit)
	default:
		err = fmt.Errorf("unsupported provider %q", model.Provider)
	}
	result.LatencyMS = time.Since(started).Milliseconds()
	if err != nil {
		result.Error = err.Error()
		return result
	}
	result.Response = response
	if usage.PromptTokens == 0 {
		usage.PromptTokens = estimateTokens(prompt)
	}
	if usage.CompletionTokens == 0 {
		usage.CompletionTokens = estimateTokens(response)
	}
	if usage.TotalTokens == 0 {
		usage.TotalTokens = usage.PromptTokens + usage.CompletionTokens
	}
	result.Usage = usage
	result.EstimatedCostUSD = (float64(usage.PromptTokens)*model.InputCostPerMillion + float64(usage.CompletionTokens)*model.OutputCostPerMillion) / 1_000_000
	return result
}

func (s *Server) runFixture(ctx context.Context, model Model, prompt string, emit func(string)) (string, Usage, error) {
	var response string
	switch model.Style {
	case "reasoning":
		response = "Reasoning view: consider the question \"" + strings.TrimSpace(prompt) + "\". A useful answer is to identify the key idea, explain why it matters, and give a concrete example."
	case "balanced":
		response = "Balanced answer: " + strings.TrimSpace(prompt) + " — consider both the practical benefit and the trade-off before choosing."
	default:
		response = "Quick take: " + strings.TrimSpace(prompt)
	}
	chunks := splitChunks(response, 24)
	stepDelay := time.Duration(0)
	if model.DelayMS > 0 && len(chunks) > 0 {
		stepDelay = time.Duration(model.DelayMS) * time.Millisecond / time.Duration(len(chunks))
	}
	for i, chunk := range chunks {
		select {
		case <-ctx.Done():
			return "", Usage{}, ctx.Err()
		default:
		}
		emit(chunk)
		if i+1 < len(chunks) && stepDelay > 0 {
			timer := time.NewTimer(stepDelay)
			select {
			case <-timer.C:
			case <-ctx.Done():
				timer.Stop()
				return "", Usage{}, ctx.Err()
			}
		}
	}
	return response, Usage{PromptTokens: estimateTokens(prompt), CompletionTokens: estimateTokens(response)}, nil
}

func (s *Server) runOpenAI(ctx context.Context, model Model, request compareRequest, emit func(string)) (string, Usage, error) {
	messages := make([]map[string]any, 0, len(request.Messages)+1)
	if len(request.Messages) > 0 {
		for _, message := range request.Messages {
			messages = append(messages, map[string]any{"role": message.Role, "content": message.Content})
		}
	} else {
		messages = append(messages, map[string]any{"role": "user", "content": request.Prompt})
	}
	if len(request.Images) > 0 {
		userMessage := -1
		for i := len(messages) - 1; i >= 0; i-- {
			if messages[i]["role"] == "user" {
				userMessage = i
				break
			}
		}
		if userMessage == -1 {
			messages = append(messages, map[string]any{"role": "user", "content": request.Prompt})
			userMessage = len(messages) - 1
		}
		parts := []map[string]any{}
		if text, ok := messages[userMessage]["content"].(string); ok && text != "" {
			parts = append(parts, map[string]any{"type": "text", "text": text})
		}
		for _, image := range request.Images {
			parts = append(parts, map[string]any{"type": "image_url", "image_url": map[string]string{"url": image.Data}})
		}
		messages[userMessage]["content"] = parts
	}
	providerRequest := map[string]any{
		"model":          model.Model,
		"messages":       messages,
		"stream":         true,
		"stream_options": map[string]bool{"include_usage": true},
	}
	if request.MaxOutput > 0 {
		providerRequest["max_tokens"] = request.MaxOutput
	}
	body, err := json.Marshal(providerRequest)
	if err != nil {
		return "", Usage{}, err
	}
	endpoint, err := openAIEndpoint(model.BaseURL)
	if err != nil {
		return "", Usage{}, err
	}
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", Usage{}, errors.New("could not build provider request")
	}
	httpRequest.Header.Set("Content-Type", "application/json")
	httpRequest.Header.Set("Accept", "text/event-stream")
	if model.APIKeyEnv != "" {
		if key := os.Getenv(model.APIKeyEnv); key != "" {
			httpRequest.Header.Set("Authorization", "Bearer "+key)
		}
	}
	response, err := s.client.Do(httpRequest)
	if err != nil {
		return "", Usage{}, errors.New("provider request failed")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", Usage{}, fmt.Errorf("provider returned HTTP %d", response.StatusCode)
	}
	var output strings.Builder
	var usage Usage
	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			break
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
			Usage *struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
				TotalTokens      int `json:"total_tokens"`
			} `json:"usage"`
		}
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return "", Usage{}, fmt.Errorf("invalid provider stream: %w", err)
		}
		if chunk.Usage != nil {
			usage = Usage{PromptTokens: chunk.Usage.PromptTokens, CompletionTokens: chunk.Usage.CompletionTokens, TotalTokens: chunk.Usage.TotalTokens}
		}
		for _, choice := range chunk.Choices {
			if choice.Delta.Content != "" {
				output.WriteString(choice.Delta.Content)
				emit(choice.Delta.Content)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return "", Usage{}, fmt.Errorf("read provider stream: %w", err)
	}
	return output.String(), usage, nil
}

func openAIEndpoint(baseURL string) (string, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", errors.New("invalid OpenAI-compatible base URL")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/") + "/chat/completions"
	return parsed.String(), nil
}

func requestPrompt(request compareRequest) string {
	if strings.TrimSpace(request.Prompt) != "" {
		return request.Prompt
	}
	var transcript strings.Builder
	for _, message := range request.Messages {
		if transcript.Len() > 0 {
			transcript.WriteString("\n\n")
		}
		transcript.WriteString(message.Role)
		transcript.WriteString(": ")
		transcript.WriteString(message.Content)
	}
	return transcript.String()
}

func estimateTokens(value string) int {
	count := len([]rune(value)) / 4
	if count < 1 {
		return 1
	}
	return count
}

func splitChunks(value string, size int) []string {
	runes := []rune(value)
	chunks := make([]string, 0, (len(runes)+size-1)/size)
	for len(runes) > 0 {
		count := size
		if count > len(runes) {
			count = len(runes)
		}
		chunks = append(chunks, string(runes[:count]))
		runes = runes[count:]
	}
	return chunks
}

func methodNotAllowed(w http.ResponseWriter) {
	w.Header().Set("Allow", "GET, POST")
	http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
}
