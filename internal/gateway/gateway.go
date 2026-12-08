package gateway

import (
	"bufio"
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/gateway/chat_workspace"
	model_presets "github.com/zhyzx35607/llm-router-gateway/gateway/model_presets"
	"github.com/zhyzx35607/llm-router-gateway/gateway/prompt_batches"
	"github.com/zhyzx35607/llm-router-gateway/gateway/prompt_templates"
	"github.com/zhyzx35607/llm-router-gateway/gateway/provider_health"
	"github.com/zhyzx35607/llm-router-gateway/gateway/route_preview"
	routingpolicies "github.com/zhyzx35607/llm-router-gateway/gateway/routing_policies"
	streamplayground "github.com/zhyzx35607/llm-router-gateway/gateway/stream_playground"
	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
	visionplayground "github.com/zhyzx35607/llm-router-gateway/gateway/vision_playground"
)

//go:embed web/*
var dashboardFiles embed.FS

type Usage struct {
	PromptTokens     int  `json:"prompt_tokens,omitempty"`
	CompletionTokens int  `json:"completion_tokens,omitempty"`
	TotalTokens      int  `json:"total_tokens,omitempty"`
	CachedTokens     *int `json:"cached_tokens,omitempty"`
	inputKnown       bool
	outputKnown      bool
	totalKnown       bool
}

func (u *Usage) UnmarshalJSON(data []byte) error {
	var raw struct {
		PromptTokens         *int `json:"prompt_tokens"`
		InputTokens          *int `json:"input_tokens"`
		CompletionTokens     *int `json:"completion_tokens"`
		OutputTokens         *int `json:"output_tokens"`
		TotalTokens          *int `json:"total_tokens"`
		CacheReadInputTokens *int `json:"cache_read_input_tokens"`
		CachedInputTokens    *int `json:"cached_input_tokens"`
		CachedTokens         *int `json:"cached_tokens"`
		PromptTokensDetails  struct {
			CachedTokens *int `json:"cached_tokens"`
		} `json:"prompt_tokens_details"`
		InputTokensDetails struct {
			CachedTokens *int `json:"cached_tokens"`
		} `json:"input_tokens_details"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if raw.PromptTokens != nil {
		u.PromptTokens, u.inputKnown = *raw.PromptTokens, true
	} else if raw.InputTokens != nil {
		u.PromptTokens, u.inputKnown = *raw.InputTokens, true
	}
	if raw.CompletionTokens != nil {
		u.CompletionTokens, u.outputKnown = *raw.CompletionTokens, true
	} else if raw.OutputTokens != nil {
		u.CompletionTokens, u.outputKnown = *raw.OutputTokens, true
	}
	if raw.TotalTokens != nil {
		u.TotalTokens, u.totalKnown = *raw.TotalTokens, true
	}
	for _, cached := range []*int{raw.PromptTokensDetails.CachedTokens, raw.InputTokensDetails.CachedTokens, raw.CacheReadInputTokens, raw.CachedInputTokens, raw.CachedTokens} {
		if cached != nil {
			value := *cached
			u.CachedTokens = &value
			break
		}
	}
	return nil
}

func (u Usage) MarshalJSON() ([]byte, error) {
	value := make(map[string]any, 4)
	if u.inputKnown || u.PromptTokens != 0 {
		value["prompt_tokens"] = u.PromptTokens
	}
	if u.outputKnown || u.CompletionTokens != 0 {
		value["completion_tokens"] = u.CompletionTokens
	}
	if u.totalKnown || u.TotalTokens != 0 {
		value["total_tokens"] = u.TotalTokens
	}
	if u.CachedTokens != nil {
		value["cached_tokens"] = *u.CachedTokens
	}
	return json.Marshal(value)
}

type RequestRecord struct {
	ID               string             `json:"id"`
	CreatedAt        string             `json:"created_at"`
	RequestedModel   string             `json:"requested_model,omitempty"`
	Profile          string             `json:"profile,omitempty"`
	Model            string             `json:"model"`
	Provider         string             `json:"provider"`
	Upstream         string             `json:"upstream"`
	UpstreamModel    string             `json:"upstream_model"`
	LatencyMS        int64              `json:"latency_ms"`
	Currency         string             `json:"currency,omitempty"`
	EstimatedCost    *float64           `json:"estimated_cost,omitempty"`
	EstimatedCostUSD *float64           `json:"estimated_cost_usd,omitempty"`
	PriceSnapshot    *usage_costs.Price `json:"-"`
	Fallback         bool               `json:"fallback"`
	StatusCode       int                `json:"status_code"`
	Usage            *Usage             `json:"usage"`
	Content          string             `json:"content"`
	Status           string             `json:"status"`
}

type Gateway struct {
	modelByProvider  map[string]map[string]Model
	modelList        []Model
	presets          *model_presets.Store
	chats            *chat_workspace.Store
	promptBatches    *prompt_batches.Store
	promptTemplates  *prompt_templates.Store
	usageCosts       *usage_costs.Store
	previewProviders []route_preview.Provider
	routingProfiles  []routingpolicies.Profile
	client           *http.Client
	mu               sync.RWMutex
	recent           []RequestRecord
	healthProviders  []provider_health.Provider
	healthCheckMu    sync.Mutex
	healthMu         sync.RWMutex
	healthReport     *provider_health.Report
}

func New(config Config) *Gateway {
	if config.PresetStore == nil {
		config.PresetStore = model_presets.NewMemory()
	}
	if config.ChatStore == nil {
		config.ChatStore = chat_workspace.NewMemory()
	}
	if config.PromptBatchStore == nil {
		config.PromptBatchStore = prompt_batches.NewMemory()
	}
	if config.PromptTemplateStore == nil {
		config.PromptTemplateStore = prompt_templates.NewMemory()
		_ = config.PromptTemplateStore.SeedExamples()
	}
	if config.UsageCostsStore == nil {
		config.UsageCostsStore = usage_costs.NewMemory()
	}
	_ = seedUsagePrices(config.UsageCostsStore, config.Providers)
	models := config.Models()
	byProvider := make(map[string]map[string]Model, len(config.Providers))
	previewProviders := make([]route_preview.Provider, 0, len(config.Providers))
	healthProviders := make([]provider_health.Provider, 0, len(config.Providers))
	for _, provider := range config.Providers {
		healthProvider := provider_health.Provider{
			Name: provider.Name, BaseURL: provider.BaseURL, APIKey: provider.APIKey,
			Models: make([]provider_health.Model, 0, len(provider.Models)),
		}
		previewProvider := route_preview.Provider{Name: provider.Name, Models: make([]route_preview.Model, 0, len(provider.Models))}
		byProvider[provider.Name] = make(map[string]Model, len(provider.Models))
		for _, modelConfig := range provider.Models {
			healthProvider.Models = append(healthProvider.Models, provider_health.Model{
				Alias: modelConfig.Alias, ID: modelConfig.Model, Capabilities: modelConfig.Capabilities,
			})
			model := Model{
				Alias: modelConfig.Alias, Model: modelConfig.Model, Provider: provider,
				Capabilities: modelConfig.Capabilities,
			}
			byProvider[provider.Name][modelConfig.Alias] = model
			previewProvider.Models = append(previewProvider.Models, route_preview.Model{Alias: modelConfig.Alias, UpstreamModel: modelConfig.Model})
		}
		healthProviders = append(healthProviders, healthProvider)
		previewProviders = append(previewProviders, previewProvider)
	}
	return &Gateway{
		modelByProvider:  byProvider,
		modelList:        models,
		presets:          config.PresetStore,
		chats:            config.ChatStore,
		promptBatches:    config.PromptBatchStore,
		promptTemplates:  config.PromptTemplateStore,
		usageCosts:       config.UsageCostsStore,
		previewProviders: previewProviders,
		routingProfiles:  config.RoutingProfiles,
		client:           &http.Client{},
		healthProviders:  healthProviders,
	}
}

func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/vision-playground" || strings.HasPrefix(r.URL.Path, "/vision-playground/"):
		pageRequest := r.Clone(r.Context())
		pageRequest.URL.Path = "/stream-playground" + strings.TrimPrefix(r.URL.Path, "/vision-playground")
		streamplayground.NewHandler().ServeHTTP(w, pageRequest)
	case r.URL.Path == "/stream-playground" || strings.HasPrefix(r.URL.Path, "/stream-playground/"):
		streamplayground.NewHandler().ServeHTTP(w, r)
	case r.URL.Path == "/dashboard/api/usage-costs" && r.Method == http.MethodGet:
		g.handleUsageCosts(w, r)
	case r.URL.Path == "/dashboard/api/usage-costs/prices":
		g.handleUsageCostPrices(w, r)
	case r.URL.Path == "/dashboard/api/usage-costs/export.csv" && r.Method == http.MethodGet:
		g.handleUsageCostsExport(w, r)
	case r.URL.Path == "/dashboard/api/route-preview":
		g.handleRoutePreview(w, r)
	case r.URL.Path == "/dashboard/api/model-compare/models":
		g.handleModelCompareModels(w, r)
	case r.URL.Path == "/dashboard/api/model-compare/run":
		g.handleModelCompareRun(w, r)
	case r.URL.Path == "/dashboard/api/provider-health" && r.Method == http.MethodGet:
		g.handleProviderHealth(w, r)
	case r.URL.Path == "/dashboard/api/provider-health/check" && r.Method == http.MethodPost:
		g.checkProviderHealth(r.Context())
		g.handleProviderHealth(w, r)
	case r.URL.Path == "/dashboard/api/model-presets" || strings.HasPrefix(r.URL.Path, "/dashboard/api/model-presets/"):
		g.handleModelPresets(w, r)
	case r.URL.Path == promptTemplatesPath || strings.HasPrefix(r.URL.Path, promptTemplatesPath+"/"):
		g.handlePromptTemplates(w, r)
	case r.URL.Path == "/dashboard/api/chats" || strings.HasPrefix(r.URL.Path, "/dashboard/api/chats/"):
		g.handleChats(w, r)
	case r.URL.Path == "/dashboard/api/prompt-batches" || strings.HasPrefix(r.URL.Path, "/dashboard/api/prompt-batches/"):
		g.handlePromptBatches(w, r)
	case r.URL.Path == "/v1/models" && r.Method == http.MethodGet:
		g.handleModels(w)
	case r.URL.Path == "/v1/chat/completions" && r.Method == http.MethodPost:
		g.handleChat(w, r)
	case r.URL.Path == "/api/requests" && r.Method == http.MethodGet:
		g.handleRequests(w, r)
	case strings.HasPrefix(r.URL.Path, "/v1/") || strings.HasPrefix(r.URL.Path, "/api/"):
		http.NotFound(w, r)
	case r.URL.Path == "/dashboard" || r.URL.Path == "/dashboard/":
		dashboardRequest := r.Clone(r.Context())
		dashboardRequest.URL.Path = "/"
		g.handleDashboard(w, dashboardRequest)
	default:
		g.handleDashboard(w, r)
	}
}

type modelCompareOption struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Provider      string `json:"provider"`
	Alias         string `json:"alias"`
	UpstreamModel string `json:"upstream_model"`
}

func modelCompareID(model Model) string {
	return url.QueryEscape(model.Provider.Name) + "/" + url.QueryEscape(model.Alias)
}

func (g *Gateway) handleModelCompareModels(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "请求方法不受支持", http.StatusMethodNotAllowed)
		return
	}
	models := make([]modelCompareOption, 0, len(g.modelList))
	for _, model := range g.modelList {
		models = append(models, modelCompareOption{
			ID: modelCompareID(model), Name: model.Alias, Provider: model.Provider.Name,
			Alias: model.Alias, UpstreamModel: model.Model,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": models})
}

type modelCompareRunRequest struct {
	ModelID      string `json:"model_id"`
	Prompt       string `json:"prompt"`
	SystemPrompt string `json:"system_prompt,omitempty"`
}

type modelCompareResult struct {
	ModelID       string `json:"model_id"`
	Name          string `json:"name"`
	Provider      string `json:"provider"`
	Alias         string `json:"alias"`
	UpstreamModel string `json:"upstream_model"`
	LatencyMS     int64  `json:"latency_ms"`
	Response      string `json:"response"`
	Error         string `json:"error,omitempty"`
}

func (g *Gateway) handleModelCompareRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "请求方法不受支持", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var input modelCompareRunRequest
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求内容无效"})
		return
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求内容无效"})
		return
	}
	if strings.TrimSpace(input.Prompt) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请输入要对照的问题"})
		return
	}
	var selected *Model
	for i := range g.modelList {
		if modelCompareID(g.modelList[i]) == input.ModelID {
			selected = &g.modelList[i]
			break
		}
	}
	if selected == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请选择已配置的模型"})
		return
	}

	started := time.Now()
	result := modelCompareResult{
		ModelID: input.ModelID, Name: selected.Alias, Provider: selected.Provider.Name,
		Alias: selected.Alias, UpstreamModel: selected.Model,
	}
	messages := make([]map[string]string, 0, 2)
	if strings.TrimSpace(input.SystemPrompt) != "" {
		messages = append(messages, map[string]string{"role": "system", "content": input.SystemPrompt})
	}
	messages = append(messages, map[string]string{"role": "user", "content": input.Prompt})
	body, err := json.Marshal(map[string]any{
		"model": selected.Model, "messages": messages, "stream": false,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "无法生成模型请求"})
		return
	}
	upstreamURL, err := completionURL(selected.Provider.BaseURL)
	if err != nil {
		result.LatencyMS = time.Since(started).Milliseconds()
		result.Error = "上游地址无效"
		g.addRecord(g.newRecord(requestRoute{Model: *selected, RequestedModel: input.ModelID}, "failed", http.StatusBadGateway, nil, "", time.Since(started)))
		writeJSON(w, http.StatusBadGateway, result)
		return
	}
	request, err := http.NewRequestWithContext(r.Context(), http.MethodPost, upstreamURL, bytes.NewReader(body))
	if err != nil {
		result.LatencyMS = time.Since(started).Milliseconds()
		result.Error = "无法创建上游请求"
		g.addRecord(g.newRecord(requestRoute{Model: *selected, RequestedModel: input.ModelID}, "failed", http.StatusBadGateway, nil, "", time.Since(started)))
		writeJSON(w, http.StatusBadGateway, result)
		return
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	if selected.Provider.APIKey != "" {
		request.Header.Set("Authorization", "Bearer "+selected.Provider.APIKey)
	}
	response, err := g.client.Do(request)
	if err != nil {
		result.LatencyMS = time.Since(started).Milliseconds()
		result.Error = "上游请求失败，请检查网关连接和模型配置"
		g.addRecord(g.newRecord(requestRoute{Model: *selected, RequestedModel: input.ModelID}, "failed", http.StatusBadGateway, nil, "", time.Since(started)))
		writeJSON(w, http.StatusBadGateway, result)
		return
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		result.LatencyMS = time.Since(started).Milliseconds()
		result.Error = fmt.Sprintf("上游返回 HTTP %d", response.StatusCode)
		g.addRecord(g.newRecord(requestRoute{Model: *selected, RequestedModel: input.ModelID}, "failed", response.StatusCode, nil, "", time.Since(started)))
		writeJSON(w, http.StatusBadGateway, result)
		return
	}
	var completion struct {
		Usage   *Usage `json:"usage"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 8<<20)).Decode(&completion); err != nil {
		result.LatencyMS = time.Since(started).Milliseconds()
		result.Error = "上游返回了无效响应"
		g.addRecord(g.newRecord(requestRoute{Model: *selected, RequestedModel: input.ModelID}, "failed", http.StatusBadGateway, nil, "", time.Since(started)))
		writeJSON(w, http.StatusBadGateway, result)
		return
	}
	if len(completion.Choices) > 0 {
		result.Response = completion.Choices[0].Message.Content
	}
	result.LatencyMS = time.Since(started).Milliseconds()
	g.addRecord(g.newRecord(requestRoute{Model: *selected, RequestedModel: input.ModelID}, "completed", response.StatusCode, completion.Usage, result.Response, time.Since(started)))
	writeJSON(w, http.StatusOK, result)
}

func (g *Gateway) handleRoutePreview(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		type modelOption struct {
			Alias         string `json:"alias"`
			Provider      string `json:"provider"`
			UpstreamModel string `json:"upstream_model"`
		}
		models := make([]modelOption, 0, len(g.modelList))
		for _, model := range g.modelList {
			models = append(models, modelOption{Alias: model.Alias, Provider: model.Provider.Name, UpstreamModel: model.Model})
		}
		type profileOption struct {
			Name string `json:"name"`
		}
		profiles := make([]profileOption, 0, len(g.routingProfiles))
		for _, profile := range g.routingProfiles {
			profiles = append(profiles, profileOption{Name: profile.Name})
		}
		writeJSON(w, http.StatusOK, map[string]any{"models": models, "profiles": profiles})
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
	var input struct {
		Model         string `json:"model"`
		RouterProfile string `json:"router_profile"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	profileName := strings.TrimSpace(r.Header.Get("X-Router-Profile"))
	if profileName == "" {
		profileName = strings.TrimSpace(input.RouterProfile)
	}
	result, err := g.PreviewRoute(profileName, input.Model)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// PreviewRoute evaluates a request against the loaded routing configuration.
func (g *Gateway) PreviewRoute(profileName, requestedModel string) (route_preview.Result, error) {
	return route_preview.Evaluate(profileName, requestedModel, g.routingProfiles, g.previewProviders)
}

func (g *Gateway) handleProviderHealth(w http.ResponseWriter, r *http.Request) {
	g.healthMu.RLock()
	report := g.healthReport
	g.healthMu.RUnlock()
	if report == nil {
		report = g.checkProviderHealth(r.Context())
	}
	writeJSON(w, http.StatusOK, report)
}

func (g *Gateway) checkProviderHealth(ctx context.Context) *provider_health.Report {
	g.healthCheckMu.Lock()
	defer g.healthCheckMu.Unlock()
	report := provider_health.Check(ctx, g.healthProviders)
	g.healthMu.Lock()
	g.healthReport = &report
	g.healthMu.Unlock()
	return &report
}

func (g *Gateway) handleModels(w http.ResponseWriter) {
	type item struct {
		ID           string                       `json:"id"`
		Object       string                       `json:"object"`
		Created      int64                        `json:"created"`
		OwnedBy      string                       `json:"owned_by"`
		Capabilities provider_health.Capabilities `json:"capabilities"`
	}
	data := make([]item, 0, len(g.modelList))
	seen := make(map[string]bool)
	for _, model := range g.modelList {
		if seen[model.Alias] {
			continue
		}
		seen[model.Alias] = true
		data = append(data, item{
			ID: model.Alias, Object: "model", OwnedBy: model.Provider.Name, Capabilities: model.Capabilities,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"object": "list", "data": data})
}

type modelPresetView struct {
	Name          string  `json:"name"`
	Provider      string  `json:"provider"`
	Model         string  `json:"model"`
	UpstreamModel string  `json:"upstream_model"`
	Temperature   float64 `json:"temperature"`
	MaxTokens     int     `json:"max_tokens"`
}

func (g *Gateway) handleModelPresets(w http.ResponseWriter, r *http.Request) {
	const base = "/dashboard/api/model-presets"
	path := strings.TrimPrefix(r.URL.Path, base)
	if path == "/models" && r.Method == http.MethodGet {
		models := make([]modelPresetModel, 0, len(g.modelList))
		for _, model := range g.modelList {
			models = append(models, modelPresetModel{
				ID: model.Alias, Provider: model.Provider.Name, UpstreamModel: model.Model,
				Capabilities: model.Capabilities,
			})
		}
		writeJSON(w, http.StatusOK, map[string]any{"models": models})
		return
	}
	if path == "" {
		switch r.Method {
		case http.MethodGet:
			presets := g.presets.List()
			views := make([]modelPresetView, 0, len(presets))
			for _, preset := range presets {
				views = append(views, g.modelPresetView(preset))
			}
			writeJSON(w, http.StatusOK, map[string]any{"presets": views})
		case http.MethodPost:
			preset, err := g.decodeModelPreset(w, r)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			if err := g.validatePresetTarget(preset); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			if g.hasConfiguredAlias(preset.Name) {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "preset name conflicts with a configured model alias"})
				return
			}
			if err := g.presets.Create(preset); err != nil {
				g.writePresetError(w, err)
				return
			}
			writeJSON(w, http.StatusCreated, g.modelPresetView(preset))
		default:
			w.Header().Set("Allow", "GET, POST")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
		return
	}

	name := strings.TrimPrefix(path, "/")
	if name == path || name == "" {
		http.NotFound(w, r)
		return
	}
	if strings.HasSuffix(name, "/duplicate") && r.Method == http.MethodPost {
		name = strings.TrimSuffix(name, "/duplicate")
		if name == "" || strings.Contains(name, "/") {
			http.NotFound(w, r)
			return
		}
		var input struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
			return
		}
		if g.hasConfiguredAlias(input.Name) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "preset name conflicts with a configured model alias"})
			return
		}
		if err := g.presets.Duplicate(name, input.Name); err != nil {
			g.writePresetError(w, err)
			return
		}
		preset, _ := g.presets.Get(input.Name)
		writeJSON(w, http.StatusCreated, g.modelPresetView(preset))
		return
	}
	if strings.Contains(name, "/") {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case http.MethodPut:
		preset, err := g.decodeModelPreset(w, r)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := g.validatePresetTarget(preset); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if g.hasConfiguredAlias(preset.Name) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "preset name conflicts with a configured model alias"})
			return
		}
		if err := g.presets.Update(name, preset); err != nil {
			g.writePresetError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, g.modelPresetView(preset))
	case http.MethodDelete:
		if err := g.presets.Delete(name); err != nil {
			g.writePresetError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.Header().Set("Allow", "PUT, DELETE")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

type modelPresetModel struct {
	ID            string                       `json:"id"`
	Provider      string                       `json:"provider"`
	UpstreamModel string                       `json:"upstream_model"`
	Capabilities  provider_health.Capabilities `json:"capabilities"`
}

func (g *Gateway) decodeModelPreset(w http.ResponseWriter, r *http.Request) (model_presets.Preset, error) {
	var input struct {
		Name            string  `json:"name"`
		Provider        string  `json:"provider"`
		Model           string  `json:"model"`
		ModelAlias      string  `json:"model_alias"`
		Temperature     float64 `json:"temperature"`
		MaxTokens       int     `json:"max_tokens"`
		MaxOutputTokens int     `json:"max_output_tokens"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input); err != nil {
		return model_presets.Preset{}, fmt.Errorf("invalid request body")
	}
	if input.Model == "" {
		input.Model = input.ModelAlias
	}
	if input.MaxTokens == 0 {
		input.MaxTokens = input.MaxOutputTokens
	}
	return model_presets.Preset{Name: input.Name, Provider: input.Provider, ModelAlias: input.Model, Temperature: input.Temperature, MaxOutputTokens: input.MaxTokens}, nil
}

func (g *Gateway) validatePresetTarget(preset model_presets.Preset) error {
	if _, exists := g.modelByProvider[preset.Provider][preset.ModelAlias]; !exists {
		return fmt.Errorf("model alias %q is not configured for provider %q", preset.ModelAlias, preset.Provider)
	}
	return nil
}

func (g *Gateway) hasConfiguredAlias(alias string) bool {
	alias = strings.TrimSpace(alias)
	for _, model := range g.modelList {
		if strings.EqualFold(alias, model.Alias) {
			return true
		}
	}
	return false
}

func (g *Gateway) modelPresetView(preset model_presets.Preset) modelPresetView {
	model := g.modelByProvider[preset.Provider][preset.ModelAlias]
	return modelPresetView{Name: preset.Name, Provider: preset.Provider, Model: preset.ModelAlias, UpstreamModel: model.Model, Temperature: preset.Temperature, MaxTokens: preset.MaxOutputTokens}
}

func (g *Gateway) writePresetError(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	if errors.Is(err, model_presets.ErrNotFound) {
		status = http.StatusNotFound
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func (g *Gateway) handleRequests(w http.ResponseWriter, r *http.Request) {
	cutoff, err := requestCutoff(r.URL.Query().Get("range"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	g.mu.RLock()
	requests := make([]RequestRecord, 0, len(g.recent))
	for _, request := range g.recent {
		createdAt, parseErr := time.Parse(time.RFC3339Nano, request.CreatedAt)
		if parseErr == nil && (cutoff.IsZero() || !createdAt.Before(cutoff)) {
			requests = append(requests, request)
		}
	}
	g.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{"requests": requests})
}

const usagePricingBasis = "单价按每百万令牌填写，币种由你指定。每条历史请求使用发生时保存的单价和币种，不做汇率换算；缓存输入单价未填写时按普通输入单价计算。上游未返回缓存令牌数时，已知输入令牌按普通输入单价估算。上游未返回完整输入/输出用量的请求显示为用量未知，不计入费用。旧记录没有发生时价格快照时显示未配置价格。"

func (g *Gateway) handleUsageCosts(w http.ResponseWriter, r *http.Request) {
	from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")
	provider, model := r.URL.Query().Get("provider"), r.URL.Query().Get("model")
	rows, err := g.usageCosts.FilteredSummary(from, to, provider, model)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "日期范围无效，请使用 YYYY-MM-DD，且开始日期不能晚于结束日期。"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"pricing_basis": usagePricingBasis,
		"prices":        g.usagePriceList(),
		"currencies":    usageCurrencies(g.usageCosts.Prices()),
		"days":          rows,
	})
}

func usageCurrencies(prices []usage_costs.Price) []string {
	seen := map[string]bool{}
	for _, price := range prices {
		currency := strings.ToUpper(strings.TrimSpace(price.Currency))
		if currency != "" {
			seen[currency] = true
		}
	}
	result := make([]string, 0, len(seen))
	for currency := range seen {
		result = append(result, currency)
	}
	sort.Strings(result)
	return result
}

func (g *Gateway) usagePriceList() []usage_costs.Price {
	prices := g.usageCosts.Prices()
	byKey := make(map[string]usage_costs.Price, len(prices)+len(g.modelList))
	for _, price := range prices {
		byKey[price.Provider+"\x00"+price.Model] = price
	}
	for _, model := range g.modelList {
		key := model.Provider.Name + "\x00" + model.Alias
		if _, exists := byKey[key]; exists {
			continue
		}
		if _, exists := byKey["\x00"+model.Alias]; exists {
			continue
		}
		byKey[key] = usage_costs.Price{Model: model.Alias, Provider: model.Provider.Name}
	}
	result := make([]usage_costs.Price, 0, len(byKey))
	for _, price := range byKey {
		result = append(result, price)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Model == result[j].Model {
			return result[i].Provider < result[j].Provider
		}
		return result[i].Model < result[j].Model
	})
	return result
}

func (g *Gateway) handleUsageCostPrices(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		w.Header().Set("Allow", http.MethodPut)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var price usage_costs.Price
	if err := json.NewDecoder(r.Body).Decode(&price); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无效的价格数据"})
		return
	}
	price.Model = strings.TrimSpace(price.Model)
	price.Provider = strings.TrimSpace(price.Provider)
	configured := false
	for _, model := range g.modelList {
		if model.Alias == price.Model && (price.Provider == "" || model.Provider.Name == price.Provider) {
			configured = true
			break
		}
	}
	if !configured {
		for _, saved := range g.usageCosts.Prices() {
			if saved.Model == price.Model && saved.Provider == price.Provider {
				configured = true
				break
			}
		}
	}
	if !configured {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "模型未配置"})
		return
	}
	if (price.InputCostPer1MTokens == nil) != (price.OutputCostPer1MTokens == nil) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "输入和输出单价必须同时填写，或同时留空以清除价格"})
		return
	}
	if price.InputCostPer1MTokens == nil && price.CachedInputCostPer1MTokens != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "填写缓存单价前请先填写输入和输出单价"})
		return
	}
	for _, rate := range []*float64{price.InputCostPer1MTokens, price.OutputCostPer1MTokens, price.CachedInputCostPer1MTokens} {
		if rate != nil && (math.IsNaN(*rate) || math.IsInf(*rate, 0) || *rate < 0) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "单价必须是有限的非负数字。"})
			return
		}
	}
	if err := g.usageCosts.SetPrice(price); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "保存模型单价失败，请重试。"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"prices": g.usagePriceList()})
}

func (g *Gateway) handleUsageCostsExport(w http.ResponseWriter, r *http.Request) {
	rows, err := g.usageCosts.FilteredSummary(r.URL.Query().Get("from"), r.URL.Query().Get("to"), r.URL.Query().Get("provider"), r.URL.Query().Get("model"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "日期范围无效，请使用 YYYY-MM-DD，且开始日期不能晚于结束日期。"})
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="usage-costs.csv"; filename*=UTF-8''`+url.PathEscape("用量账单.csv"))
	if err := usage_costs.WriteCSV(w, rows); err != nil {
		log.Printf("write usage-cost CSV: %v", err)
	}
}

func requestCutoff(timeRange string) (time.Time, error) {
	switch timeRange {
	case "", "all":
		return time.Time{}, nil
	case "1h":
		return time.Now().Add(-time.Hour), nil
	case "24h":
		return time.Now().Add(-24 * time.Hour), nil
	case "7d":
		return time.Now().Add(-7 * 24 * time.Hour), nil
	default:
		return time.Time{}, fmt.Errorf("unsupported request time range %q", timeRange)
	}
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
		var sizeError *http.MaxBytesError
		if errors.As(err, &sizeError) {
			http.Error(w, "完整请求不能超过 8 MiB，请缩小图片或新建对话", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "请求内容读取失败", http.StatusBadRequest)
		return
	}
	var input map[string]json.RawMessage
	if err := json.Unmarshal(body, &input); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	var alias string
	if modelData, exists := input["model"]; exists {
		if err := json.Unmarshal(modelData, &alias); err != nil {
			http.Error(w, "model must be a string", http.StatusBadRequest)
			return
		}
	}
	profileName := strings.TrimSpace(r.Header.Get("X-Router-Profile"))
	if profileName == "" {
		if profileData, exists := input["router_profile"]; exists {
			if err := json.Unmarshal(profileData, &profileName); err != nil {
				http.Error(w, "router_profile must be a string", http.StatusBadRequest)
				return
			}
			profileName = strings.TrimSpace(profileName)
		}
	}
	delete(input, "router_profile")
	requestedModel := strings.TrimSpace(alias)
	var routes []Model
	if !g.hasConfiguredAlias(requestedModel) {
		if preset, ok := g.presets.Get(requestedModel); ok {
			model, configured := g.modelByProvider[preset.Provider][preset.ModelAlias]
			if !configured {
				http.Error(w, fmt.Sprintf("model preset %q refers to a model that is no longer configured", preset.Name), http.StatusBadRequest)
				return
			}
			if err := model_presets.ApplyDefaults(input, preset); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			routes = []Model{model}
			profileName = ""
		} else {
			var err error
			routes, err = g.routesForRequest(profileName, requestedModel)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		}
	} else {
		var err error
		routes, err = g.routesForRequest(profileName, requestedModel)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	hasImages, err := visionplayground.CheckMessages(input["messages"])
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if hasImages {
		if !routes[0].Capabilities.Vision {
			http.Error(w, fmt.Sprintf("模型 %q 未配置图片能力，请选择已配置 capabilities.vision 为 true 的视觉模型", routes[0].Alias), http.StatusBadRequest)
			return
		}
		visionRoutes := make([]Model, 0, len(routes))
		for _, model := range routes {
			if model.Capabilities.Vision {
				visionRoutes = append(visionRoutes, model)
			}
		}
		routes = visionRoutes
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
	started := time.Now()
	for index, model := range routes {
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
		route := requestRoute{Model: model, Profile: profileName, RequestedModel: alias, Fallback: index > 0}
		response, err := g.client.Do(req)
		if err != nil {
			if index < len(routes)-1 {
				continue
			}
			g.addRecord(g.newRecord(route, "failed", http.StatusBadGateway, nil, "", time.Since(started)))
			http.Error(w, "upstream request failed", http.StatusBadGateway)
			return
		}
		if index < len(routes)-1 && (response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= http.StatusInternalServerError) {
			_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 1<<20))
			_ = response.Body.Close()
			continue
		}
		if stream && response.StatusCode < 300 {
			g.forwardStream(w, response, route, started)
			_ = response.Body.Close()
			return
		}
		g.forwardResponse(w, response, route, started)
		_ = response.Body.Close()
		return
	}
}

type requestRoute struct {
	Model          Model
	Profile        string
	RequestedModel string
	Fallback       bool
}

func (g *Gateway) routesForRequest(profileName, requestedModel string) ([]Model, error) {
	preview, err := g.PreviewRoute(profileName, requestedModel)
	if err != nil {
		return nil, err
	}
	choices := append([]route_preview.Hop{preview.Selected}, preview.Fallback...)
	routes := make([]Model, 0, len(choices))
	for _, choice := range choices {
		model, ok := g.modelByProvider[choice.Provider][choice.Model]
		if !ok {
			return nil, fmt.Errorf("route preview selected an unknown model")
		}
		routes = append(routes, model)
	}
	return routes, nil
}

func (g *Gateway) forwardResponse(w http.ResponseWriter, response *http.Response, route requestRoute, started time.Time) {
	body, err := io.ReadAll(response.Body)
	if err != nil {
		g.addRecord(g.newRecord(route, "failed", http.StatusBadGateway, nil, "", time.Since(started)))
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
	record := g.newRecord(route, status, response.StatusCode, result.Usage, content, time.Since(started))
	if record.EstimatedCost != nil {
		w.Header().Set("X-Estimated-Cost", strconv.FormatFloat(*record.EstimatedCost, 'f', -1, 64))
		w.Header().Set("X-Estimated-Cost-Currency", record.Currency)
		if record.Currency == "USD" {
			w.Header().Set("X-Estimated-Cost-USD", strconv.FormatFloat(*record.EstimatedCost, 'f', -1, 64))
		}
	}
	g.addRecord(record)
	copyResponseHeaders(w.Header(), response.Header)
	w.WriteHeader(response.StatusCode)
	_, _ = w.Write(body)
}

func (g *Gateway) forwardStream(w http.ResponseWriter, response *http.Response, route requestRoute, started time.Time) {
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
	g.addRecord(g.newRecord(route, status, response.StatusCode, usage, content.String(), time.Since(started)))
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

func (g *Gateway) newRecord(route requestRoute, status string, statusCode int, usage *Usage, content string, latency time.Duration) RequestRecord {
	if len([]rune(content)) > 12000 {
		content = string([]rune(content)[:12000])
	}
	model := route.Model
	var priceSnapshot *usage_costs.Price
	if price, ok := g.usageCosts.PriceFor(model.Provider.Name, model.Alias); ok {
		priceSnapshot = &price
	}
	var normalizedUsage *usage_costs.Usage
	if usage != nil {
		normalizedUsage = &usage_costs.Usage{}
		if usage.inputKnown {
			value := int64(usage.PromptTokens)
			normalizedUsage.InputTokens = &value
		}
		if usage.outputKnown {
			value := int64(usage.CompletionTokens)
			normalizedUsage.OutputTokens = &value
		}
		if usage.CachedTokens != nil {
			value := int64(*usage.CachedTokens)
			normalizedUsage.CachedInputTokens = &value
		}
	}
	estimatedCost := usage_costs.EstimateCost(normalizedUsage, priceSnapshot)
	currency := ""
	if priceSnapshot != nil {
		currency = priceSnapshot.Currency
	}
	var estimatedCostUSD *float64
	if currency == "USD" {
		estimatedCostUSD = estimatedCost
	}
	createdAt := time.Now().UTC().Format(time.RFC3339Nano)
	return RequestRecord{
		ID:               fmt.Sprintf("%d", time.Now().UnixNano()),
		CreatedAt:        createdAt,
		RequestedModel:   route.RequestedModel,
		Profile:          route.Profile,
		Model:            model.Alias,
		Provider:         model.Provider.Name,
		Upstream:         displayUpstream(model.Provider),
		UpstreamModel:    model.Model,
		LatencyMS:        latency.Milliseconds(),
		Currency:         currency,
		EstimatedCost:    estimatedCost,
		EstimatedCostUSD: estimatedCostUSD,
		PriceSnapshot:    priceSnapshot,
		Fallback:         route.Fallback,
		StatusCode:       statusCode,
		Usage:            usage,
		Content:          content,
		Status:           status,
	}
}

func (g *Gateway) addRecord(record RequestRecord) {
	var usage *usage_costs.Usage
	if record.Usage != nil {
		usage = &usage_costs.Usage{}
		if record.Usage.inputKnown {
			value := int64(record.Usage.PromptTokens)
			usage.InputTokens = &value
		}
		if record.Usage.outputKnown {
			value := int64(record.Usage.CompletionTokens)
			usage.OutputTokens = &value
		}
		if record.Usage.CachedTokens != nil {
			value := int64(*record.Usage.CachedTokens)
			usage.CachedInputTokens = &value
		}
	}
	if err := g.usageCosts.Append(usage_costs.Record{
		ID: record.ID, CreatedAt: record.CreatedAt, Model: record.Model,
		Provider: record.Provider, Usage: usage, PriceSnapshot: record.PriceSnapshot, CapturePriceSnapshot: true,
	}); err != nil {
		log.Printf("persist usage-cost record: %v", err)
	}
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
