package gateway

import (
	"bufio"
	"bytes"
	"context"
	"embed"
	"encoding/base64"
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
	"unicode/utf8"

	"github.com/zhyzx35607/llm-router-gateway/gateway/audio_transcription"
	"github.com/zhyzx35607/llm-router-gateway/gateway/chat_sessions"
	"github.com/zhyzx35607/llm-router-gateway/gateway/chat_workspace"
	"github.com/zhyzx35607/llm-router-gateway/gateway/key_usage"
	modelaliases "github.com/zhyzx35607/llm-router-gateway/gateway/model_aliases"
	modelfallback "github.com/zhyzx35607/llm-router-gateway/gateway/model_fallback"
	modelfavorites "github.com/zhyzx35607/llm-router-gateway/gateway/model_favorites"
	modelhealthsummary "github.com/zhyzx35607/llm-router-gateway/gateway/model_health_summary"
	modelplayground "github.com/zhyzx35607/llm-router-gateway/gateway/model_playground"
	model_presets "github.com/zhyzx35607/llm-router-gateway/gateway/model_presets"
	projectusage "github.com/zhyzx35607/llm-router-gateway/gateway/project_usage"
	"github.com/zhyzx35607/llm-router-gateway/gateway/prompt_batches"
	"github.com/zhyzx35607/llm-router-gateway/gateway/prompt_library"
	"github.com/zhyzx35607/llm-router-gateway/gateway/prompt_templates"
	"github.com/zhyzx35607/llm-router-gateway/gateway/provider_health"
	"github.com/zhyzx35607/llm-router-gateway/gateway/provider_latency"
	requestcostestimator "github.com/zhyzx35607/llm-router-gateway/gateway/request_cost_estimator"
	"github.com/zhyzx35607/llm-router-gateway/gateway/request_replay"
	requesttemplates "github.com/zhyzx35607/llm-router-gateway/gateway/request_templates"
	"github.com/zhyzx35607/llm-router-gateway/gateway/route_journey"
	"github.com/zhyzx35607/llm-router-gateway/gateway/route_preview"
	routingplayground "github.com/zhyzx35607/llm-router-gateway/gateway/routing_playground"
	routingpolicies "github.com/zhyzx35607/llm-router-gateway/gateway/routing_policies"
	routingpresets "github.com/zhyzx35607/llm-router-gateway/gateway/routing_presets"
	"github.com/zhyzx35607/llm-router-gateway/gateway/speech_generation"
	streamplayground "github.com/zhyzx35607/llm-router-gateway/gateway/stream_playground"
	usagebreakdown "github.com/zhyzx35607/llm-router-gateway/gateway/usage_breakdown"
	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_calendar"
	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_dashboard"
	usageinsights "github.com/zhyzx35607/llm-router-gateway/gateway/usage_insights"
)

//go:embed web/*
var dashboardFiles embed.FS

var usageBreakdownPage = usagebreakdown.NewHandler()
var requestCostEstimatorPage = requestcostestimator.NewHandler()

const requestTemplatesAPIPath = "/dashboard/api/request-templates"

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
	ID               string          `json:"id"`
	CreatedAt        string          `json:"created_at"`
	Project          string          `json:"project,omitempty"`
	RequestedModel   string          `json:"requested_model,omitempty"`
	Profile          string          `json:"profile,omitempty"`
	Model            string          `json:"model"`
	Provider         string          `json:"provider"`
	Upstream         string          `json:"upstream"`
	UpstreamModel    string          `json:"upstream_model"`
	LatencyMS        int64           `json:"latency_ms"`
	FirstTokenMS     *int64          `json:"first_token_ms,omitempty"`
	OutputDurationMS *int64          `json:"output_duration_ms,omitempty"`
	EstimatedCostUSD *float64        `json:"estimated_cost_usd"`
	Fallback         bool            `json:"fallback"`
	StatusCode       int             `json:"status_code"`
	Attempts         []ModelAttempt  `json:"attempts"`
	Usage            *Usage          `json:"usage"`
	Content          string          `json:"content"`
	Status           string          `json:"status"`
	FallbackReason   string          `json:"fallback_reason,omitempty"`
	KeyID            string          `json:"-"`
	ReplayRequest    json.RawMessage `json:"-"`
}

// ModelAttempt records one actual upstream model request in route order.
type ModelAttempt = route_journey.Attempt

type routeDiagnostic struct {
	Model         string `json:"model"`
	Upstream      string `json:"upstream"`
	UpstreamModel string `json:"upstream_model"`
	Attempt       int    `json:"attempt"`
	DurationMS    int64  `json:"duration_ms"`
	Result        string `json:"result"`
	StatusCode    int    `json:"status_code,omitempty"`
}

type Gateway struct {
	audioTranscription  http.Handler
	speechGeneration    http.Handler
	modelByProvider     map[string]map[string]Model
	modelList           []Model
	routingPresets      *routingpresets.Store
	routingRules        *routingplayground.Store
	modelAliases        *modelaliases.Store
	modelFavorites      *modelfavorites.Store
	presets             *model_presets.Store
	modelFallbacks      *modelfallback.Store
	chats               *chat_workspace.Store
	chatSessions        *chat_sessions.Store
	requestTemplates    *requesttemplates.Store
	promptBatches       *prompt_batches.Store
	promptLibrary       *prompt_library.Store
	promptTemplates     *prompt_templates.Store
	usageCosts          *usage_costs.Store
	usageCalendar       *usage_calendar.Calendar
	usageCalendarPage   http.Handler
	usageDashboard      http.Handler
	usageInsights       http.Handler
	modelHealthSummary  http.Handler
	projectUsage        http.Handler
	previewProviders    []route_preview.Provider
	routingProfiles     []routingpolicies.Profile
	client              *http.Client
	modelCompareTimeout time.Duration
	mu                  sync.RWMutex
	recent              []RequestRecord
	healthProviders     []provider_health.Provider
	healthCheckMu       sync.Mutex
	healthMu            sync.RWMutex
	healthReport        *provider_health.Report
}

func New(config Config) *Gateway {
	if config.ModelCompareTimeout <= 0 {
		config.ModelCompareTimeout = 60 * time.Second
	}
	if config.RoutingRuleStore == nil {
		config.RoutingRuleStore = routingplayground.NewMemory()
	}
	if config.RoutingPresetStore == nil {
		config.RoutingPresetStore = routingpresets.NewMemory()
	}
	if config.ModelAliasStore == nil {
		config.ModelAliasStore = modelaliases.NewMemory()
	}
	if config.ModelFavoritesStore == nil {
		config.ModelFavoritesStore = modelfavorites.NewMemory()
	}
	if config.PresetStore == nil {
		config.PresetStore = model_presets.NewMemory()
	}
	if config.ModelFallbackStore == nil {
		defaults := make([]modelfallback.Model, 0)
		for _, provider := range config.Providers {
			for _, model := range provider.Models {
				defaults = append(defaults, modelfallback.Model{Alias: model.Alias, Provider: provider.Name, FallbackModels: model.FallbackModels})
			}
		}
		config.ModelFallbackStore = modelfallback.NewMemory(defaults)
	}
	if config.ChatStore == nil {
		config.ChatStore = chat_workspace.NewMemory()
	}
	if config.ChatSessionStore == nil {
		config.ChatSessionStore = chat_sessions.NewMemory()
	}
	if config.PromptBatchStore == nil {
		config.PromptBatchStore = prompt_batches.NewMemory()
	}
	if config.PromptLibraryStore == nil {
		config.PromptLibraryStore = prompt_library.NewMemory()
	}
	if config.PromptTemplateStore == nil {
		config.PromptTemplateStore = prompt_templates.NewMemory()
		_ = config.PromptTemplateStore.SeedExamples()
	}
	if config.RequestTemplatesStore == nil {
		config.RequestTemplatesStore = requesttemplates.NewMemory()
	}
	_ = config.RequestTemplatesStore.SeedExamples(firstConfiguredModelAlias(config.Providers))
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
	gateway := &Gateway{
		modelByProvider:     byProvider,
		modelList:           models,
		routingPresets:      config.RoutingPresetStore,
		routingRules:        config.RoutingRuleStore,
		modelAliases:        config.ModelAliasStore,
		modelFavorites:      config.ModelFavoritesStore,
		presets:             config.PresetStore,
		modelFallbacks:      config.ModelFallbackStore,
		chats:               config.ChatStore,
		chatSessions:        config.ChatSessionStore,
		requestTemplates:    config.RequestTemplatesStore,
		promptBatches:       config.PromptBatchStore,
		promptLibrary:       config.PromptLibraryStore,
		promptTemplates:     config.PromptTemplateStore,
		usageCosts:          config.UsageCostsStore,
		usageCalendar:       usage_calendar.New(config.UsageCostsStore),
		previewProviders:    previewProviders,
		routingProfiles:     config.RoutingProfiles,
		client:              &http.Client{},
		modelCompareTimeout: config.ModelCompareTimeout,
		healthProviders:     healthProviders,
	}
	gateway.usageDashboard = usage_dashboard.NewHandler(gateway.usageCosts)
	gateway.usageInsights = usageinsights.NewHandler(gateway.usageCosts)
	gateway.modelHealthSummary = modelhealthsummary.NewHandler(gateway.usageCosts)
	gateway.usageCalendarPage = usage_calendar.NewHandler()
	gateway.projectUsage = projectusage.NewHandler(gateway.usageCosts)
	gateway.audioTranscription = audio_transcription.NewHandler(gateway.resolveAudioModels, gateway.client)
	gateway.speechGeneration = speech_generation.NewHandler(gateway.resolveSpeechModels, gateway.client)
	return gateway
}

func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/routing-playground" || strings.HasPrefix(r.URL.Path, "/routing-playground/"):
		routingplayground.NewHandler().ServeHTTP(w, r)
	case r.URL.Path == "/model-playground" || strings.HasPrefix(r.URL.Path, "/model-playground/"):
		modelplayground.NewHandler().ServeHTTP(w, r)
	case r.URL.Path == "/stream-playground" || strings.HasPrefix(r.URL.Path, "/stream-playground/"):
		streamplayground.NewHandler().ServeHTTP(w, r)
	case r.URL.Path == "/usage-breakdown" || strings.HasPrefix(r.URL.Path, "/usage-breakdown/"):
		usageBreakdownPage.ServeHTTP(w, r)
	case r.URL.Path == "/request-cost-estimator" || strings.HasPrefix(r.URL.Path, "/request-cost-estimator/"):
		requestCostEstimatorPage.ServeHTTP(w, r)
	case r.URL.Path == "/usage-calendar" || strings.HasPrefix(r.URL.Path, "/usage-calendar/"):
		g.usageCalendarPage.ServeHTTP(w, r)
	case r.URL.Path == "/dashboard/api/usage-calendar" && r.Method == http.MethodGet:
		g.handleUsageCalendar(w, r)
	case r.URL.Path == "/dashboard/api/usage-calendar/export.csv" && r.Method == http.MethodGet:
		g.handleUsageCalendarExport(w, r)
	case r.URL.Path == "/dashboard/api/usage-costs" && r.Method == http.MethodGet:
		g.handleUsageCosts(w, r)
	case r.URL.Path == "/dashboard/api/usage-breakdown" && r.Method == http.MethodGet:
		g.handleUsageBreakdown(w, r)
	case r.URL.Path == "/dashboard/api/usage-breakdown/export.csv" && r.Method == http.MethodGet:
		g.handleUsageBreakdownExport(w, r)
	case r.URL.Path == "/dashboard/api/usage-breakdown/requests/export.csv" && r.Method == http.MethodGet:
		g.handleUsageBreakdownRequestsExport(w, r)
	case r.URL.Path == "/dashboard/api/usage-trends" || r.URL.Path == "/dashboard/api/usage-trends/export.csv":
		g.usageDashboard.ServeHTTP(w, r)
	case r.URL.Path == "/dashboard/api/usage-insights" || r.URL.Path == "/dashboard/api/usage-insights/export.csv" || r.URL.Path == "/dashboard/api/usage-insights/export.md":
		g.usageInsights.ServeHTTP(w, r)
	case r.URL.Path == "/dashboard/api/model-health-summary":
		g.modelHealthSummary.ServeHTTP(w, r)
	case r.URL.Path == "/dashboard/api/project-usage":
		g.projectUsage.ServeHTTP(w, r)
	case r.URL.Path == "/dashboard/api/route-usage-summary":
		g.handleRouteUsageSummary(w, r)
	case r.URL.Path == "/dashboard/api/usage-costs/requests" && r.Method == http.MethodGet:
		g.handleUsageCostRequests(w, r)
	case r.URL.Path == "/dashboard/api/usage-costs/prices":
		g.handleUsageCostPrices(w, r)
	case r.URL.Path == "/dashboard/api/usage-costs/requests/export.csv" && r.Method == http.MethodGet:
		g.handleUsageCostRequestsExport(w, r)
	case r.URL.Path == "/dashboard/api/usage-costs/export.csv" && r.Method == http.MethodGet:
		g.handleUsageCostsExport(w, r)
	case r.URL.Path == "/dashboard/api/key-usage/keys":
		g.handleKeyUsageKeys(w, r)
	case r.URL.Path == "/dashboard/api/key-usage" && r.Method == http.MethodGet:
		g.handleKeyUsage(w, r)
	case r.URL.Path == "/dashboard/api/key-usage/export.csv" && r.Method == http.MethodGet:
		g.handleKeyUsageExport(w, r)
	case r.URL.Path == "/dashboard/api/route-preview":
		g.handleRoutePreview(w, r)
	case r.URL.Path == routingRulesAPIPath || strings.HasPrefix(r.URL.Path, routingRulesAPIPath+"/"):
		g.handleRoutingRules(w, r)
	case r.URL.Path == "/dashboard/api/model-compare/models":
		g.handleModelCompareModels(w, r)
	case r.URL.Path == "/dashboard/api/model-compare/run":
		g.handleModelCompareRun(w, r)
	case r.URL.Path == "/dashboard/api/provider-comparison/run":
		g.handleProviderComparisonRun(w, r)
	case r.URL.Path == "/dashboard/api/request-cost-estimator/estimate":
		g.handleRequestCostEstimate(w, r)
	case r.URL.Path == requestCurlAPIPath:
		g.handleRequestCurl(w, r)
	case r.URL.Path == "/dashboard/api/provider-latency/models":
		g.handleProviderLatencyModels(w, r)
	case r.URL.Path == "/dashboard/api/provider-latency/run":
		g.handleProviderLatencyRun(w, r)
	case r.URL.Path == "/dashboard/api/provider-live-probe/models":
		g.handleProviderLiveProbeModels(w, r)
	case r.URL.Path == "/dashboard/api/provider-live-probe":
		g.handleProviderLiveProbe(w, r)
	case r.URL.Path == "/dashboard/api/provider-health" && r.Method == http.MethodGet:
		g.handleProviderHealth(w, r)
	case r.URL.Path == "/dashboard/api/provider-health/check" && r.Method == http.MethodPost:
		g.checkProviderHealth(r.Context())
		g.handleProviderHealth(w, r)
	case r.URL.Path == endpointCheckAPIPath:
		g.handleEndpointCheck(w, r)
	case r.URL.Path == modelHealthCheckAPIPath:
		g.handleModelHealthCheck(w, r)
	case r.URL.Path == "/dashboard/api/model-presets" || strings.HasPrefix(r.URL.Path, "/dashboard/api/model-presets/"):
		g.handleModelPresets(w, r)
	case r.URL.Path == "/dashboard/api/model-favorites":
		g.handleModelFavorites(w, r)
	case r.URL.Path == "/dashboard/api/routing-presets" || strings.HasPrefix(r.URL.Path, "/dashboard/api/routing-presets/"):
		g.handleRoutingPresets(w, r)
	case r.URL.Path == "/dashboard/api/model-aliases" || strings.HasPrefix(r.URL.Path, "/dashboard/api/model-aliases/"):
		g.handleModelAliases(w, r)
	case r.URL.Path == "/dashboard/api/model-fallbacks":
		g.handleModelFallbacks(w, r)
	case r.URL.Path == promptTemplatesPath || strings.HasPrefix(r.URL.Path, promptTemplatesPath+"/"):
		g.handlePromptTemplates(w, r)
	case r.URL.Path == requestTemplatesAPIPath || strings.HasPrefix(r.URL.Path, requestTemplatesAPIPath+"/"):
		g.handleRequestTemplates(w, r)
	case r.URL.Path == promptLibraryPath || strings.HasPrefix(r.URL.Path, promptLibraryPath+"/"):
		g.handlePromptLibrary(w, r)
	case r.URL.Path == "/dashboard/api/chats" || strings.HasPrefix(r.URL.Path, "/dashboard/api/chats/"):
		g.handleChats(w, r)
	case r.URL.Path == chatSessionsPath || strings.HasPrefix(r.URL.Path, chatSessionsPath+"/"):
		g.handleChatSessions(w, r)
	case r.URL.Path == "/dashboard/api/prompt-batches" || strings.HasPrefix(r.URL.Path, "/dashboard/api/prompt-batches/"):
		g.handlePromptBatches(w, r)
	case r.URL.Path == "/v1/models" && r.Method == http.MethodGet:
		g.handleModels(w)
	case r.URL.Path == "/v1/audio/transcriptions":
		g.audioTranscription.ServeHTTP(w, r)
	case r.URL.Path == "/v1/audio/speech":
		g.speechGeneration.ServeHTTP(w, r)
	case r.URL.Path == "/v1/chat/completions" && r.Method == http.MethodPost:
		g.handleChat(w, r)
	case r.URL.Path == "/api/requests" && r.Method == http.MethodGet:
		g.handleRequests(w, r)
	case strings.HasPrefix(r.URL.Path, "/api/requests/") && r.Method == http.MethodGet:
		g.handleRequestDetail(w, r)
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

func (g *Gateway) handleRequestTemplates(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.EscapedPath(), requestTemplatesAPIPath)
	if path == "" {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, map[string]any{"templates": g.requestTemplates.List()})
		case http.MethodPost:
			template, err := decodeRequestTemplate(w, r)
			if err != nil {
				writeRequestTemplateDecodeError(w, err)
				return
			}
			created, err := g.requestTemplates.Create(template)
			if err != nil {
				writeRequestTemplateStoreError(w, err)
				return
			}
			writeJSON(w, http.StatusCreated, created)
		default:
			w.Header().Set("Allow", "GET, POST")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
		return
	}
	if !strings.HasPrefix(path, "/") {
		http.NotFound(w, r)
		return
	}
	encodedID := strings.TrimPrefix(path, "/")
	if encodedID == "" || strings.Contains(encodedID, "/") {
		http.NotFound(w, r)
		return
	}
	id, err := url.PathUnescape(encodedID)
	if err != nil || strings.TrimSpace(id) == "" {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case http.MethodGet:
		template, exists := g.requestTemplates.Get(id)
		if !exists {
			writeRequestTemplateNotFound(w)
			return
		}
		writeJSON(w, http.StatusOK, template)
	case http.MethodPut:
		template, err := decodeRequestTemplate(w, r)
		if err != nil {
			writeRequestTemplateDecodeError(w, err)
			return
		}
		updated, err := g.requestTemplates.Update(id, template)
		if err != nil {
			writeRequestTemplateStoreError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	case http.MethodDelete:
		if err := g.requestTemplates.Delete(id); err != nil {
			writeRequestTemplateStoreError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.Header().Set("Allow", "GET, PUT, DELETE")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func decodeRequestTemplate(w http.ResponseWriter, r *http.Request) (requesttemplates.Template, error) {
	var template requesttemplates.Template
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&template); err != nil {
		return requesttemplates.Template{}, err
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return requesttemplates.Template{}, errors.New("multiple JSON values")
		}
		return requesttemplates.Template{}, err
	}
	return template, nil
}

func writeRequestTemplateDecodeError(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "request body is too large"})
		return
	}
	writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request template body"})
}

func writeRequestTemplateNotFound(w http.ResponseWriter) {
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "request template not found"})
}

func writeRequestTemplateStoreError(w http.ResponseWriter, err error) {
	if errors.Is(err, requesttemplates.ErrNotFound) {
		writeRequestTemplateNotFound(w)
		return
	}
	if errors.Is(err, requesttemplates.ErrInvalid) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request template"})
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not save request template"})
}

func (g *Gateway) resolveAudioModels(r *http.Request, alias string) ([]audio_transcription.Model, error) {
	providerName := strings.TrimSpace(r.Header.Get("X-Router-Provider"))
	if providerName != "" {
		model, exists := g.modelByProvider[providerName][strings.TrimSpace(alias)]
		if !exists {
			return nil, fmt.Errorf("model is not configured for the selected provider")
		}
		return []audio_transcription.Model{{
			UpstreamModel: model.Model,
			BaseURL:       model.Provider.BaseURL,
			APIKey:        model.Provider.APIKey,
		}}, nil
	}

	routes, err := g.routesForRequest(strings.TrimSpace(r.Header.Get("X-Router-Profile")), alias)
	if err != nil {
		return nil, err
	}
	models := make([]audio_transcription.Model, 0, len(routes))
	for _, route := range routes {
		models = append(models, audio_transcription.Model{
			UpstreamModel: route.Model,
			BaseURL:       route.Provider.BaseURL, APIKey: route.Provider.APIKey,
		})
	}
	return models, nil
}

func (g *Gateway) resolveSpeechModels(r *http.Request, alias string) ([]speech_generation.Model, error) {
	providerName := strings.TrimSpace(r.Header.Get("X-Router-Provider"))
	if providerName != "" {
		model, exists := g.modelByProvider[providerName][strings.TrimSpace(alias)]
		if !exists {
			return nil, fmt.Errorf("model is not configured for the selected provider")
		}
		if !model.Capabilities.Speech {
			return nil, fmt.Errorf("selected model does not support speech generation")
		}
		return []speech_generation.Model{{
			UpstreamModel: model.Model,
			BaseURL:       model.Provider.BaseURL,
			APIKey:        model.Provider.APIKey,
		}}, nil
	}

	routes, err := g.routesForRequest(strings.TrimSpace(r.Header.Get("X-Router-Profile")), alias)
	if err != nil {
		return nil, err
	}
	models := make([]speech_generation.Model, 0, len(routes))
	for _, route := range routes {
		if !route.Capabilities.Speech {
			continue
		}
		models = append(models, speech_generation.Model{
			UpstreamModel: route.Model,
			BaseURL:       route.Provider.BaseURL,
			APIKey:        route.Provider.APIKey,
		})
	}
	if len(models) == 0 {
		return nil, fmt.Errorf("no speech-capable route is configured for this model")
	}
	return models, nil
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
	ModelID         string          `json:"model_id"`
	Request         json.RawMessage `json:"request,omitempty"`
	Prompt          string          `json:"prompt"`
	SystemPrompt    string          `json:"system_prompt,omitempty"`
	MaxOutputTokens int             `json:"max_output_tokens,omitempty"`
}

type modelCompareResult struct {
	ModelID          string   `json:"model_id"`
	Name             string   `json:"name"`
	Provider         string   `json:"provider"`
	Alias            string   `json:"alias"`
	UpstreamModel    string   `json:"upstream_model"`
	ActualModel      string   `json:"actual_model"`
	StatusCode       int      `json:"status_code"`
	FirstResponseMS  *int64   `json:"first_response_ms,omitempty"`
	LatencyMS        int64    `json:"latency_ms"`
	Response         string   `json:"response"`
	Usage            *Usage   `json:"usage,omitempty"`
	EstimatedCostUSD *float64 `json:"estimated_cost_usd,omitempty"`
	Error            string   `json:"error,omitempty"`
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
	fullRequest := len(input.Request) > 0
	if !fullRequest && strings.TrimSpace(input.Prompt) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请输入要对照的问题"})
		return
	}
	if !fullRequest && input.MaxOutputTokens < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "最大输出令牌数不能小于零"})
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
	compareRoute := requestRoute{
		Model: *selected, RequestedModel: input.ModelID,
		Project: strings.TrimSpace(r.Header.Get("X-Project")), KeyID: inboundKeyID(r),
	}
	result := modelCompareResult{
		ModelID: input.ModelID, Name: selected.Alias, Provider: selected.Provider.Name,
		Alias: selected.Alias, UpstreamModel: selected.Model, ActualModel: selected.Model,
	}
	writeResult := func(status int) {
		if fullRequest {
			status = http.StatusOK
		}
		writeJSON(w, status, result)
	}
	var body []byte
	var err error
	if fullRequest {
		var requestBody map[string]json.RawMessage
		if err := json.Unmarshal(input.Request, &requestBody); err != nil || requestBody == nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "完整请求内容无效"})
			return
		}
		modelJSON, _ := json.Marshal(selected.Model)
		requestBody["model"] = modelJSON
		body, err = json.Marshal(requestBody)
	} else {
		messages := make([]map[string]string, 0, 2)
		if strings.TrimSpace(input.SystemPrompt) != "" {
			messages = append(messages, map[string]string{"role": "system", "content": input.SystemPrompt})
		}
		messages = append(messages, map[string]string{"role": "user", "content": input.Prompt})
		requestBody := map[string]any{
			"model": selected.Model, "messages": messages, "stream": true,
			"stream_options": map[string]bool{"include_usage": true},
		}
		if input.MaxOutputTokens > 0 {
			requestBody["max_tokens"] = input.MaxOutputTokens
		}
		body, err = json.Marshal(requestBody)
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "无法生成模型请求"})
		return
	}
	upstreamURL, err := completionURL(selected.Provider.BaseURL)
	if err != nil {
		result.LatencyMS = time.Since(started).Milliseconds()
		result.Error = "上游地址无效"
		g.addRecord(g.newRecord(compareRoute, "failed", http.StatusBadGateway, nil, "", time.Since(started)))
		result.StatusCode = http.StatusBadGateway
		writeResult(http.StatusBadGateway)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), g.modelCompareTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, upstreamURL, bytes.NewReader(body))
	if err != nil {
		result.LatencyMS = time.Since(started).Milliseconds()
		result.Error = "无法创建上游请求"
		g.addRecord(g.newRecord(compareRoute, "failed", http.StatusBadGateway, nil, "", time.Since(started)))
		result.StatusCode = http.StatusBadGateway
		writeResult(http.StatusBadGateway)
		return
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	if selected.Provider.APIKey != "" {
		request.Header.Set("Authorization", "Bearer "+selected.Provider.APIKey)
	}
	response, err := g.client.Do(request)
	if err != nil {
		result.LatencyMS = time.Since(started).Milliseconds()
		if ctx.Err() == context.DeadlineExceeded {
			result.StatusCode = http.StatusGatewayTimeout
			result.Error = "上游请求超时，请稍后重试"
			g.addRecord(g.newRecord(compareRoute, "failed", http.StatusGatewayTimeout, nil, "", time.Since(started)))
			writeResult(http.StatusGatewayTimeout)
			return
		}
		if r.Context().Err() != nil {
			return
		}
		result.StatusCode = http.StatusBadGateway
		result.Error = "上游请求失败，请检查网关连接和模型配置"
		g.addRecord(g.newRecord(compareRoute, "failed", http.StatusBadGateway, nil, "", time.Since(started)))
		writeResult(http.StatusBadGateway)
		return
	}
	defer response.Body.Close()
	result.StatusCode = response.StatusCode
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		result.LatencyMS = time.Since(started).Milliseconds()
		if response.StatusCode == http.StatusTooManyRequests {
			result.Error = "上游请求过于频繁，请稍后重试（HTTP 429）"
		} else {
			result.Error = fmt.Sprintf("上游返回 HTTP %d", response.StatusCode)
		}
		g.addRecord(g.newRecord(compareRoute, "failed", response.StatusCode, nil, "", time.Since(started)))
		writeResult(http.StatusBadGateway)
		return
	}
	parsed, err := parseModelCompareResponse(response.Body, started)
	if err != nil {
		result.LatencyMS = time.Since(started).Milliseconds()
		if ctx.Err() == context.DeadlineExceeded {
			result.StatusCode = http.StatusGatewayTimeout
			result.Error = "上游请求超时，请稍后重试"
			g.addRecord(g.newRecord(compareRoute, "failed", http.StatusGatewayTimeout, nil, "", time.Since(started)))
			writeResult(http.StatusGatewayTimeout)
			return
		}
		if r.Context().Err() != nil {
			return
		}
		result.StatusCode = http.StatusBadGateway
		if errors.Is(err, errModelCompareResponseTooLarge) {
			result.Error = "上游响应超过大小限制"
		} else {
			result.Error = "读取上游响应失败"
		}
		g.addRecord(g.newRecord(compareRoute, "failed", http.StatusBadGateway, parsed.usage, "", time.Since(started)))
		writeResult(http.StatusBadGateway)
		return
	}
	if parsed.actualModel != "" {
		result.ActualModel = parsed.actualModel
	}
	if !parsed.valid {
		result.LatencyMS = time.Since(started).Milliseconds()
		result.Error = "上游返回了无效响应"
		g.addRecord(g.newRecord(compareRoute, "failed", http.StatusBadGateway, parsed.usage, "", time.Since(started)))
		writeResult(http.StatusBadGateway)
		return
	}
	result.Response = parsed.content
	result.FirstResponseMS = parsed.firstResponseMS
	result.LatencyMS = time.Since(started).Milliseconds()
	record := g.newRecord(compareRoute, "completed", response.StatusCode, parsed.usage, "", time.Since(started))
	result.Usage = record.Usage
	result.EstimatedCostUSD = record.EstimatedCostUSD
	g.addRecord(record)
	writeJSON(w, http.StatusOK, result)
}

var errModelCompareResponseTooLarge = errors.New("model comparison response exceeds size limit")

type modelCompareParsedResponse struct {
	content         string
	usage           *Usage
	actualModel     string
	firstResponseMS *int64
	valid           bool
}

// Read both completion JSON and SSE, including upstreams that ignore stream:false.
// Parse SSE as it arrives so the prompt-based comparison keeps its first-token timing.
func parseModelCompareResponse(body io.Reader, started time.Time) (result modelCompareParsedResponse, err error) {
	const maxResponseBytes = 8 << 20
	reader := bufio.NewReader(io.LimitReader(body, maxResponseBytes+1))
	var raw bytes.Buffer
	var content strings.Builder
	var sawSSE bool
	consume := func(data []byte) {
		text, usage, model, valid := parseModelCompareChunk(data)
		if !valid {
			return
		}
		result.valid = true
		if usage != nil {
			result.usage = usage
		}
		if model != "" {
			result.actualModel = model
		}
		if text != "" && result.firstResponseMS == nil {
			elapsed := time.Since(started).Milliseconds()
			result.firstResponseMS = &elapsed
		}
		content.WriteString(text)
	}
	for {
		line, readErr := reader.ReadBytes('\n')
		if raw.Len()+len(line) > maxResponseBytes {
			result.content = content.String()
			return result, errModelCompareResponseTooLarge
		}
		raw.Write(line)
		trimmed := bytes.TrimSpace(line)
		if bytes.HasPrefix(trimmed, []byte("data:")) {
			sawSSE = true
			consume(bytes.TrimSpace(bytes.TrimPrefix(trimmed, []byte("data:"))))
		}
		if readErr != nil {
			if readErr != io.EOF {
				result.content = content.String()
				return result, readErr
			}
			break
		}
	}
	if !sawSSE {
		consume(bytes.TrimSpace(raw.Bytes()))
	}
	result.content = content.String()
	return result, nil
}

func parseModelCompareChunk(data []byte) (content string, usage *Usage, model string, valid bool) {
	var chunk struct {
		Model   string `json:"model"`
		Usage   *Usage `json:"usage"`
		Choices []struct {
			Message struct {
				Content json.RawMessage `json:"content"`
				Refusal string          `json:"refusal"`
			} `json:"message"`
			Delta struct {
				Content json.RawMessage `json:"content"`
				Refusal string          `json:"refusal"`
			} `json:"delta"`
			Text string `json:"text"`
		} `json:"choices"`
	}
	if json.Unmarshal(data, &chunk) != nil || (chunk.Choices == nil && chunk.Usage == nil) {
		return "", nil, "", false
	}
	var text strings.Builder
	for _, choice := range chunk.Choices {
		text.WriteString(modelCompareContent(choice.Message.Content))
		text.WriteString(choice.Message.Refusal)
		text.WriteString(modelCompareContent(choice.Delta.Content))
		text.WriteString(choice.Delta.Refusal)
		text.WriteString(choice.Text)
	}
	return text.String(), chunk.Usage, chunk.Model, true
}

func modelCompareContent(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) != nil {
		return ""
	}
	var content strings.Builder
	for _, part := range parts {
		if part.Type == "text" || part.Type == "output_text" || part.Type == "" {
			content.WriteString(part.Text)
		}
	}
	return content.String()
}

type providerComparisonRunRequest struct {
	ModelIDs []string        `json:"model_ids"`
	Request  json.RawMessage `json:"request"`
}

type providerComparisonResult struct {
	ModelID       string `json:"model_id"`
	Name          string `json:"name"`
	Provider      string `json:"provider"`
	UpstreamModel string `json:"upstream_model"`
	StatusCode    int    `json:"status_code"`
	StatusText    string `json:"status_text"`
	Status        string `json:"status"`
	LatencyMS     int64  `json:"latency_ms"`
	Content       string `json:"content"`
	Error         string `json:"error,omitempty"`
}

func (g *Gateway) handleProviderComparisonRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	var input providerComparisonRunRequest
	if err := decoder.Decode(&input); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "request body is too large"})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	var requestFields map[string]json.RawMessage
	if len(input.Request) == 0 || json.Unmarshal(input.Request, &requestFields) != nil || requestFields == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "request must be a JSON object"})
		return
	}
	if len(input.ModelIDs) < 2 || len(input.ModelIDs) > 4 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "select between 2 and 4 models"})
		return
	}

	selected := make([]Model, 0, len(input.ModelIDs))
	seen := make(map[string]struct{}, len(input.ModelIDs))
	for _, modelID := range input.ModelIDs {
		if _, exists := seen[modelID]; exists {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "model IDs must be unique"})
			return
		}
		seen[modelID] = struct{}{}
		var match *Model
		for index := range g.modelList {
			if modelCompareID(g.modelList[index]) == modelID {
				match = &g.modelList[index]
				break
			}
		}
		if match == nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "model ID is not configured"})
			return
		}
		selected = append(selected, *match)
	}

	results := make([]providerComparisonResult, 0, len(selected))
	for _, model := range selected {
		results = append(results, g.runProviderComparison(r, model, requestFields))
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

func (g *Gateway) runProviderComparison(r *http.Request, model Model, requestFields map[string]json.RawMessage) providerComparisonResult {
	started := time.Now()
	result := providerComparisonResult{
		ModelID: modelCompareID(model), Name: model.Alias, Provider: model.Provider.Name,
		UpstreamModel: model.Model, StatusCode: http.StatusBadGateway,
		StatusText: http.StatusText(http.StatusBadGateway), Status: "failed",
	}
	setError := func(message string) providerComparisonResult {
		result.LatencyMS = time.Since(started).Milliseconds()
		result.Error = message
		return result
	}

	requestObject := make(map[string]json.RawMessage, len(requestFields)+1)
	for key, value := range requestFields {
		requestObject[key] = value
	}
	modelJSON, err := json.Marshal(model.Model)
	if err != nil {
		return setError("could not prepare upstream request")
	}
	requestObject["model"] = modelJSON
	body, err := json.Marshal(requestObject)
	if err != nil {
		return setError("could not prepare upstream request")
	}
	upstreamURL, err := completionURL(model.Provider.BaseURL)
	if err != nil {
		return setError("invalid upstream URL")
	}
	request, err := http.NewRequestWithContext(r.Context(), http.MethodPost, upstreamURL, bytes.NewReader(body))
	if err != nil {
		return setError("could not create upstream request")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	if model.Provider.APIKey != "" {
		request.Header.Set("Authorization", "Bearer "+model.Provider.APIKey)
	}
	response, err := g.client.Do(request)
	if err != nil {
		return setError("upstream request failed")
	}
	defer response.Body.Close()
	result.StatusCode = response.StatusCode
	result.StatusText = http.StatusText(response.StatusCode)
	if result.StatusText == "" {
		result.StatusText = "Upstream response"
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		result.LatencyMS = time.Since(started).Milliseconds()
		result.Error = fmt.Sprintf("上游返回 HTTP %d", response.StatusCode)
		return result
	}

	const maxResponseBytes = 8 << 20
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		result.StatusCode = http.StatusBadGateway
		result.StatusText = http.StatusText(http.StatusBadGateway)
		return setError("failed to read upstream response")
	}
	if len(responseBody) > maxResponseBytes {
		result.StatusCode = http.StatusBadGateway
		result.StatusText = http.StatusText(http.StatusBadGateway)
		return setError("upstream response is too large")
	}
	contentType := strings.ToLower(strings.TrimSpace(strings.Split(response.Header.Get("Content-Type"), ";")[0]))
	if contentType == "text/event-stream" {
		content, valid := parseProviderComparisonSSE(responseBody)
		if !valid {
			result.StatusCode = http.StatusBadGateway
			result.StatusText = http.StatusText(http.StatusBadGateway)
			return setError("upstream returned an invalid response")
		}
		result.Content = content
	} else {
		content, valid := parseProviderComparisonJSON(responseBody)
		if !valid {
			result.StatusCode = http.StatusBadGateway
			result.StatusText = http.StatusText(http.StatusBadGateway)
			return setError("upstream returned an invalid response")
		}
		result.Content = content
	}
	result.Status = "success"
	result.LatencyMS = time.Since(started).Milliseconds()
	return result
}

func parseProviderComparisonSSE(data []byte) (string, bool) {
	content := &strings.Builder{}
	var usage *Usage
	var eventData []string
	valid := false
	flushEvent := func() {
		if len(eventData) == 0 {
			return
		}
		_, eventValid := parseChunk([]byte(strings.Join(eventData, "\n")), content, &usage)
		valid = valid || eventValid
		eventData = eventData[:0]
	}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 4096), len(data)+1)
	for scanner.Scan() {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		if line == "" {
			flushEvent()
			continue
		}
		if strings.HasPrefix(line, "data:") {
			value := strings.TrimPrefix(line, "data:")
			eventData = append(eventData, strings.TrimPrefix(value, " "))
		}
	}
	if scanner.Err() != nil {
		return "", false
	}
	flushEvent()
	return content.String(), valid
}

func parseProviderComparisonJSON(data []byte) (string, bool) {
	var response struct {
		Choices []struct {
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
			Text string `json:"text"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(data, &response); err != nil || response.Choices == nil {
		return "", false
	}
	var content strings.Builder
	for _, choice := range response.Choices {
		if len(choice.Message.Content) > 0 && string(choice.Message.Content) != "null" {
			var text string
			if err := json.Unmarshal(choice.Message.Content, &text); err == nil {
				content.WriteString(text)
				continue
			}
			var parts []struct {
				Text string `json:"text"`
			}
			if json.Unmarshal(choice.Message.Content, &parts) == nil {
				for _, part := range parts {
					content.WriteString(part.Text)
				}
			}
		} else {
			content.WriteString(choice.Text)
		}
	}
	return content.String(), true
}

type providerLatencyOption struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Provider      string `json:"provider"`
	UpstreamModel string `json:"upstream_model"`
}

func (g *Gateway) handleProviderLatencyModels(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "请求方法不受支持", http.StatusMethodNotAllowed)
		return
	}
	models := make([]providerLatencyOption, 0, len(g.modelList))
	for _, model := range g.modelList {
		models = append(models, providerLatencyOption{
			ID: modelCompareID(model), Name: model.Alias,
			Provider: model.Provider.Name, UpstreamModel: model.Model,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": models})
}

type providerLatencyRunRequest struct {
	ModelIDs     []string `json:"model_ids"`
	Prompt       string   `json:"prompt"`
	SystemPrompt string   `json:"system_prompt,omitempty"`
}

func (g *Gateway) handleProviderLatencyRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "请求方法不受支持", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	var input providerLatencyRunRequest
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
	if len(input.ModelIDs) == 0 || len(input.ModelIDs) > 8 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请选择 1 到 8 个模型"})
		return
	}
	selected := make([]Model, 0, len(input.ModelIDs))
	seen := make(map[string]bool, len(input.ModelIDs))
	for _, modelID := range input.ModelIDs {
		if seen[modelID] {
			continue
		}
		seen[modelID] = true
		var selectedModel *Model
		for index := range g.modelList {
			if modelCompareID(g.modelList[index]) == modelID {
				selectedModel = &g.modelList[index]
				break
			}
		}
		if selectedModel == nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请选择已配置的模型"})
			return
		}
		selected = append(selected, *selectedModel)
	}
	if len(selected) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请选择至少一个模型"})
		return
	}
	latencyModels := make([]provider_latency.Model, 0, len(selected))
	for _, model := range selected {
		latencyModels = append(latencyModels, provider_latency.Model{
			ID: modelCompareID(model), Name: model.Alias, Provider: model.Provider.Name,
			UpstreamModel: model.Model, BaseURL: model.Provider.BaseURL, APIKey: model.Provider.APIKey,
		})
	}
	results := provider_latency.Compare(r.Context(), g.client, latencyModels, input.Prompt, input.SystemPrompt)
	for index, result := range results {
		model := selected[index]
		route := requestRoute{Model: model, RequestedModel: result.ModelID, KeyID: inboundKeyID(r)}
		status, statusCode := "completed", result.StatusCode
		if result.Status != "success" {
			status = "failed"
			if statusCode < 100 {
				statusCode = http.StatusBadGateway
			}
		}
		g.addRecord(g.newRecord(route, status, statusCode, nil, result.Content, time.Duration(result.TotalMS)*time.Millisecond))
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

type providerLiveProbeModel struct {
	Alias string `json:"alias"`
	Model string `json:"model"`
}

type providerLiveProbeProvider struct {
	Name   string                   `json:"name"`
	Models []providerLiveProbeModel `json:"models"`
}

type providerLiveProbeRequest struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Message  string `json:"message"`
	Stream   bool   `json:"stream"`
}

type providerLiveProbeResult struct {
	Content    string `json:"content"`
	ElapsedMS  int64  `json:"elapsed_ms"`
	StatusCode int    `json:"status_code"`
	Error      string `json:"error,omitempty"`
}

type providerLiveProbeStreamEvent struct {
	Delta      string `json:"delta,omitempty"`
	Error      string `json:"error,omitempty"`
	Done       bool   `json:"done,omitempty"`
	ElapsedMS  int64  `json:"elapsed_ms,omitempty"`
	StatusCode int    `json:"status_code,omitempty"`
}

func (g *Gateway) handleProviderLiveProbeModels(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	providers := make([]providerLiveProbeProvider, 0)
	providerIndexes := make(map[string]int)
	for _, model := range g.modelList {
		index, exists := providerIndexes[model.Provider.Name]
		if !exists {
			index = len(providers)
			providerIndexes[model.Provider.Name] = index
			providers = append(providers, providerLiveProbeProvider{
				Name: model.Provider.Name, Models: make([]providerLiveProbeModel, 0),
			})
		}
		providers[index].Models = append(providers[index].Models, providerLiveProbeModel{
			Alias: model.Alias, Model: model.Model,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"providers": providers})
}

func (g *Gateway) handleProviderLiveProbe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	const maxRequestBytes = 64 << 10
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var input providerLiveProbeRequest
	if err := decoder.Decode(&input); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "request body is too large"})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if strings.TrimSpace(input.Provider) == "" || strings.TrimSpace(input.Model) == "" || strings.TrimSpace(input.Message) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "provider, model, and message are required"})
		return
	}

	selected, err := g.providerLiveProbeModel(input.Provider, input.Model)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	g.runProviderLiveProbe(w, r, *selected, input)
}

func (g *Gateway) providerLiveProbeModel(providerName, requestedModel string) (*Model, error) {
	for index := range g.modelList {
		model := &g.modelList[index]
		if model.Provider.Name == providerName && model.Alias == requestedModel {
			return model, nil
		}
	}
	var selected *Model
	for index := range g.modelList {
		model := &g.modelList[index]
		if model.Provider.Name != providerName || model.Model != requestedModel {
			continue
		}
		if selected != nil {
			return nil, errors.New("model is ambiguous for this provider; use its alias")
		}
		selected = model
	}
	if selected == nil {
		return nil, errors.New("provider and model are not configured")
	}
	return selected, nil
}

func (g *Gateway) runProviderLiveProbe(w http.ResponseWriter, r *http.Request, model Model, input providerLiveProbeRequest) {
	const (
		maxProbeDuration     = 2 * time.Minute
		defaultProbeDuration = 60 * time.Second
		maxResponseBytes     = 8 << 20
	)
	timeout := g.modelCompareTimeout
	if timeout <= 0 {
		timeout = defaultProbeDuration
	}
	if timeout > maxProbeDuration {
		timeout = maxProbeDuration
	}
	started := time.Now()
	finish := func(statusCode int, content, message string) providerLiveProbeResult {
		return providerLiveProbeResult{
			Content: content, ElapsedMS: time.Since(started).Milliseconds(), StatusCode: statusCode, Error: message,
		}
	}
	writeFailure := func(statusCode int, message string) {
		if input.Stream {
			writeProviderLiveProbeSSE(w, providerLiveProbeStreamEvent{
				Error: message, Done: true, ElapsedMS: time.Since(started).Milliseconds(), StatusCode: statusCode,
			})
			return
		}
		writeJSON(w, http.StatusOK, finish(statusCode, "", message))
	}

	upstreamURL, err := completionURL(model.Provider.BaseURL)
	if err != nil {
		writeFailure(http.StatusBadGateway, "invalid upstream URL")
		return
	}
	requestBody, err := json.Marshal(map[string]any{
		"model":    model.Model,
		"messages": []map[string]string{{"role": "user", "content": input.Message}},
		"stream":   input.Stream,
	})
	if err != nil {
		writeFailure(http.StatusInternalServerError, "could not prepare upstream request")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, upstreamURL, bytes.NewReader(requestBody))
	if err != nil {
		writeFailure(http.StatusBadGateway, "could not create upstream request")
		return
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	if input.Stream {
		request.Header.Set("Accept", "text/event-stream, application/json")
	}
	if model.Provider.APIKey != "" {
		request.Header.Set("Authorization", "Bearer "+model.Provider.APIKey)
	}
	response, err := g.client.Do(request)
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		statusCode, message := http.StatusBadGateway, "upstream request failed"
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			statusCode, message = http.StatusGatewayTimeout, "upstream request timed out"
		} else if err.Error() != "" {
			message = redactProviderLiveProbeSecret(err.Error(), model.Provider.APIKey)
		}
		writeFailure(statusCode, message)
		return
	}
	defer response.Body.Close()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		body, readErr := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
		message := providerLiveProbeUpstreamError(response.StatusCode, body, model.Provider.APIKey)
		if readErr != nil {
			message = "upstream returned an error and its response could not be read"
		}
		if int64(len(body)) > maxResponseBytes {
			message = "upstream returned an error response that is too large"
		}
		writeFailure(response.StatusCode, message)
		return
	}

	contentType := strings.ToLower(strings.TrimSpace(strings.Split(response.Header.Get("Content-Type"), ";")[0]))
	if input.Stream {
		if contentType == "text/event-stream" {
			g.streamProviderLiveProbe(w, r, ctx, response.Body, started, response.StatusCode, model.Provider.APIKey, maxResponseBytes)
			return
		}
		body, readErr := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
		if readErr != nil {
			statusCode, message := providerLiveProbeReadFailure(ctx, readErr)
			writeFailure(statusCode, message)
			return
		}
		if int64(len(body)) > maxResponseBytes {
			writeFailure(response.StatusCode, "upstream response is too large")
			return
		}
		content, valid := parseProviderComparisonJSON(body)
		if !valid {
			if message := providerLiveProbeResponseError(body, model.Provider.APIKey); message != "" {
				writeFailure(response.StatusCode, message)
			} else {
				writeFailure(response.StatusCode, "upstream returned an invalid completion response")
			}
			return
		}
		if content != "" {
			writeProviderLiveProbeSSE(w, providerLiveProbeStreamEvent{Delta: redactProviderLiveProbeSecret(content, model.Provider.APIKey)})
		}
		writeProviderLiveProbeSSE(w, providerLiveProbeStreamEvent{
			Done: true, ElapsedMS: time.Since(started).Milliseconds(), StatusCode: response.StatusCode,
		})
		return
	}

	body, readErr := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if readErr != nil {
		statusCode, message := providerLiveProbeReadFailure(ctx, readErr)
		writeFailure(statusCode, message)
		return
	}
	if int64(len(body)) > maxResponseBytes {
		writeJSON(w, http.StatusOK, finish(response.StatusCode, "", "upstream response is too large"))
		return
	}
	content, valid := parseProviderComparisonJSON(body)
	if !valid {
		message := providerLiveProbeResponseError(body, model.Provider.APIKey)
		if message == "" {
			message = "upstream returned an invalid completion response"
		}
		writeJSON(w, http.StatusOK, finish(response.StatusCode, "", message))
		return
	}
	writeJSON(w, http.StatusOK, finish(response.StatusCode, redactProviderLiveProbeSecret(content, model.Provider.APIKey), ""))
}

func (g *Gateway) streamProviderLiveProbe(w http.ResponseWriter, r *http.Request, ctx context.Context, body io.Reader, started time.Time, upstreamStatus int, secret string, maxResponseBytes int) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
	writeTerminal := func(statusCode int, message string) {
		writeProviderLiveProbeSSE(w, providerLiveProbeStreamEvent{
			Error: message, Done: true, ElapsedMS: time.Since(started).Milliseconds(), StatusCode: statusCode,
		})
	}
	flusher, canFlush := w.(http.Flusher)
	emit := func(event providerLiveProbeStreamEvent) {
		writeProviderLiveProbeSSE(w, event)
		if canFlush {
			flusher.Flush()
		}
	}

	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	var responseBytes int
	var eventData []string
	var sawValidChunk bool
	var eventError string
	var done bool
	secretRedactor := newProviderLiveProbeSecretRedactor(secret)
	emitDelta := func(delta string) {
		if redacted := secretRedactor.Write(delta); redacted != "" {
			emit(providerLiveProbeStreamEvent{Delta: redacted})
		}
	}
	flushEvent := func() {
		if len(eventData) == 0 {
			return
		}
		data := []byte(strings.Join(eventData, "\n"))
		eventData = eventData[:0]
		if bytes.Equal(bytes.TrimSpace(data), []byte("[DONE]")) {
			done = true
			return
		}
		if upstreamError := providerLiveProbeResponseError(data, secret); upstreamError != "" {
			eventError = upstreamError
			return
		}
		delta, _, _, valid := parseModelCompareChunk(data)
		if !valid {
			return
		}
		sawValidChunk = true
		if delta != "" {
			emitDelta(delta)
		}
	}
	for scanner.Scan() {
		line := scanner.Bytes()
		responseBytes += len(line) + 1
		if responseBytes > maxResponseBytes {
			eventError = "upstream response is too large"
			break
		}
		trimmed := strings.TrimSuffix(string(line), "\r")
		if trimmed == "" {
			flushEvent()
			if done || eventError != "" {
				break
			}
			continue
		}
		if strings.HasPrefix(trimmed, "data:") {
			value := strings.TrimPrefix(trimmed, "data:")
			eventData = append(eventData, strings.TrimPrefix(value, " "))
		}
	}
	if !done && eventError == "" {
		flushEvent()
	}
	if r.Context().Err() != nil {
		return
	}
	if remaining := secretRedactor.Finish(); remaining != "" {
		emit(providerLiveProbeStreamEvent{Delta: remaining})
	}
	if eventError != "" {
		writeTerminal(upstreamStatus, eventError)
		return
	}
	if scanErr := scanner.Err(); scanErr != nil {
		statusCode, message := providerLiveProbeReadFailure(ctx, scanErr)
		writeTerminal(statusCode, message)
		return
	}
	if !sawValidChunk {
		writeTerminal(upstreamStatus, "upstream returned an invalid streaming response")
		return
	}
	writeTerminal(upstreamStatus, "")
}

func writeProviderLiveProbeSSE(w http.ResponseWriter, event providerLiveProbeStreamEvent) {
	w.Header().Set("Content-Type", "text/event-stream")
	data, err := json.Marshal(event)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
}

func providerLiveProbeReadFailure(ctx context.Context, err error) (int, string) {
	if (ctx != nil && errors.Is(ctx.Err(), context.DeadlineExceeded)) || errors.Is(err, context.DeadlineExceeded) {
		return http.StatusGatewayTimeout, "upstream request timed out"
	}
	return http.StatusBadGateway, "could not read upstream response"
}

func providerLiveProbeResponseError(body []byte, secret string) string {
	var response struct {
		Error json.RawMessage `json:"error"`
	}
	if json.Unmarshal(body, &response) != nil || len(response.Error) == 0 || string(response.Error) == "null" {
		return ""
	}
	var detail string
	if json.Unmarshal(response.Error, &detail) == nil {
		return redactProviderLiveProbeSecret(detail, secret)
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(response.Error, &fields) == nil {
		for _, fieldName := range []string{"message", "detail", "code", "type"} {
			var value string
			if json.Unmarshal(fields[fieldName], &value) == nil && strings.TrimSpace(value) != "" {
				if detail != "" {
					detail += ": "
				}
				detail += value
			}
		}
	}
	if detail == "" {
		detail = string(body)
	}
	return redactProviderLiveProbeSecret(detail, secret)
}

func providerLiveProbeUpstreamError(statusCode int, body []byte, secret string) string {
	detail := providerLiveProbeResponseError(body, secret)
	if detail == "" {
		detail = redactProviderLiveProbeSecret(strings.TrimSpace(string(body)), secret)
	}
	if detail == "" {
		return fmt.Sprintf("upstream returned HTTP %d", statusCode)
	}
	if len(detail) > 4096 {
		detail = detail[:4096]
	}
	return fmt.Sprintf("upstream returned HTTP %d: %s", statusCode, detail)
}

func redactProviderLiveProbeSecret(value, secret string) string {
	for _, candidate := range providerLiveProbeSecretCandidates(secret) {
		value = strings.ReplaceAll(value, candidate, "[redacted]")
	}
	return value
}

type providerLiveProbeSecretRedactor struct {
	candidates []string
	pending    string
}

func newProviderLiveProbeSecretRedactor(secret string) *providerLiveProbeSecretRedactor {
	return &providerLiveProbeSecretRedactor{candidates: providerLiveProbeSecretCandidates(secret)}
}

func providerLiveProbeSecretCandidates(secret string) []string {
	if secret == "" {
		return nil
	}
	candidates := make([]string, 0, 3)
	for _, candidate := range []string{secret, url.QueryEscape(secret), url.PathEscape(secret)} {
		if candidate == "" {
			continue
		}
		duplicate := false
		for _, existing := range candidates {
			if candidate == existing {
				duplicate = true
				break
			}
		}
		if !duplicate {
			candidates = append(candidates, candidate)
		}
	}
	return candidates
}

func (redactor *providerLiveProbeSecretRedactor) Write(value string) string {
	if len(redactor.candidates) == 0 {
		return value
	}
	redactor.pending += value
	var output strings.Builder
	for redactor.pending != "" {
		matched := ""
		for _, candidate := range redactor.candidates {
			if len(candidate) > len(matched) && strings.HasPrefix(redactor.pending, candidate) {
				matched = candidate
			}
		}
		if matched != "" {
			output.WriteString("[redacted]")
			redactor.pending = redactor.pending[len(matched):]
			continue
		}
		partial := false
		for _, candidate := range redactor.candidates {
			if len(redactor.pending) < len(candidate) && strings.HasPrefix(candidate, redactor.pending) {
				partial = true
				break
			}
		}
		if partial {
			break
		}
		_, size := utf8.DecodeRuneInString(redactor.pending)
		output.WriteString(redactor.pending[:size])
		redactor.pending = redactor.pending[size:]
	}
	return output.String()
}

func (redactor *providerLiveProbeSecretRedactor) Finish() string {
	if redactor.pending == "" {
		return ""
	}
	redactor.pending = ""
	return "[redacted]"
}

type routePreviewComparisonResult struct {
	RequestedModel  string                         `json:"requested_model"`
	Profile         string                         `json:"profile,omitempty"`
	Matched         bool                           `json:"matched"`
	MatchedRule     string                         `json:"matched_rule,omitempty"`
	Reason          string                         `json:"reason,omitempty"`
	Selected        *route_preview.Hop             `json:"selected,omitempty"`
	Fallback        []route_preview.Hop            `json:"fallback"`
	UnmatchedReason *route_preview.UnmatchedReason `json:"unmatched_reason,omitempty"`
}

type routePreviewModelComparison struct {
	RequestedModel string                         `json:"requested_model"`
	Comparisons    []routePreviewComparisonResult `json:"comparisons"`
}

func comparisonResultForRoutePreview(result route_preview.Result) routePreviewComparisonResult {
	comparison := routePreviewComparisonResult{
		RequestedModel:  result.RequestedModel,
		Profile:         result.Profile,
		Matched:         result.Matched,
		MatchedRule:     result.MatchedRule,
		Reason:          result.Reason,
		Fallback:        result.Fallback,
		UnmatchedReason: result.UnmatchedReason,
	}
	if result.Matched {
		comparison.Selected = &result.Selected
	}
	return comparison
}

func (g *Gateway) compareRoutePreviewProfiles(requestedModel string) ([]routePreviewComparisonResult, error) {
	comparisons := make([]routePreviewComparisonResult, 0, len(g.routingProfiles))
	for _, profile := range g.routingProfiles {
		result := route_preview.Explain(profile.Name, requestedModel, g.routingProfiles, g.previewProviders)
		if result.Matched {
			var err error
			result, err = g.addConfiguredPreviewFallbacks(result)
			if err != nil {
				return nil, err
			}
		}
		comparisons = append(comparisons, comparisonResultForRoutePreview(result))
	}
	return comparisons, nil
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
		Model           string   `json:"model"`
		Models          []string `json:"models"`
		RouterProfile   string   `json:"router_profile"`
		CompareProfiles bool     `json:"compare_profiles"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return
	}
	if input.CompareProfiles {
		if len(input.Models) > 0 && strings.TrimSpace(input.Model) != "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "provide either model or models, not both"})
			return
		}
		if len(input.Models) > 0 {
			modelComparisons := make([]routePreviewModelComparison, 0, len(input.Models))
			for _, model := range input.Models {
				comparisons, err := g.compareRoutePreviewProfiles(model)
				if err != nil {
					writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
					return
				}
				modelComparisons = append(modelComparisons, routePreviewModelComparison{
					RequestedModel: strings.TrimSpace(model),
					Comparisons:    comparisons,
				})
			}
			response := map[string]any{"model_comparisons": modelComparisons}
			if len(g.routingProfiles) == 0 {
				response["message"] = "尚未配置路由策略，无法进行比较。"
			}
			writeJSON(w, http.StatusOK, response)
			return
		}
		comparisons, err := g.compareRoutePreviewProfiles(input.Model)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if len(g.routingProfiles) == 0 {
			writeJSON(w, http.StatusOK, map[string]any{
				"requested_model": strings.TrimSpace(input.Model),
				"message":         "尚未配置路由策略，无法进行比较。",
				"comparisons":     comparisons,
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"requested_model": strings.TrimSpace(input.Model),
			"comparisons":     comparisons,
		})
		return
	}
	if len(input.Models) > 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "models requires compare_profiles"})
		return
	}
	providerName := strings.TrimSpace(r.Header.Get("X-Router-Provider"))
	if providerName != "" {
		requestedModel := strings.TrimSpace(input.Model)
		model, configured := g.modelByProvider[providerName][requestedModel]
		if !configured {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "所选服务商未配置该模型"})
			return
		}
		result := route_preview.Result{
			RequestedModel: requestedModel,
			Matched:        true,
			MatchedRule:    "direct model alias",
			Reason:         fmt.Sprintf("按固定服务商 %q 选择，并验证该服务商配置了请求模型别名。", model.Provider.Name),
			Selected: route_preview.Hop{
				Provider:      model.Provider.Name,
				Model:         model.Alias,
				UpstreamModel: model.Model,
			},
			Fallback: []route_preview.Hop{},
		}
		writeJSON(w, http.StatusOK, result)
		return
	}
	profileName := strings.TrimSpace(r.Header.Get("X-Router-Profile"))
	if profileName == "" {
		profileName = strings.TrimSpace(input.RouterProfile)
	}
	result := route_preview.Explain(profileName, input.Model, g.routingProfiles, g.previewProviders)
	if !result.Matched {
		writeJSON(w, http.StatusOK, result)
		return
	}
	result, err := g.addConfiguredPreviewFallbacks(result)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// PreviewRoute evaluates a request against the loaded routing configuration.
func (g *Gateway) PreviewRoute(profileName, requestedModel string) (route_preview.Result, error) {
	result := route_preview.Explain(profileName, requestedModel, g.routingProfiles, g.previewProviders)
	if result.UnmatchedReason != nil {
		return route_preview.Result{}, errors.New(result.UnmatchedReason.Message)
	}
	return g.addConfiguredPreviewFallbacks(result)
}

func (g *Gateway) addConfiguredPreviewFallbacks(result route_preview.Result) (route_preview.Result, error) {
	configuredFallbacks, err := g.configuredFallbackModels(g.modelByProvider[result.Selected.Provider][result.Selected.Model])
	if err != nil {
		return route_preview.Result{}, err
	}
	fallbacks := make([]route_preview.Hop, 0, len(configuredFallbacks)+len(result.Fallback))
	seen := map[string]bool{routeHopKey(result.Selected.Provider, result.Selected.Model): true}
	for _, model := range configuredFallbacks {
		key := routeHopKey(model.Provider.Name, model.Alias)
		if !seen[key] {
			seen[key] = true
			fallbacks = append(fallbacks, route_preview.Hop{
				Provider: model.Provider.Name, Model: model.Alias, UpstreamModel: model.Model,
			})
		}
	}
	for _, hop := range result.Fallback {
		key := routeHopKey(hop.Provider, hop.Model)
		if !seen[key] {
			seen[key] = true
			fallbacks = append(fallbacks, hop)
		}
	}
	result.Fallback = fallbacks
	return result, nil
}

func (g *Gateway) handleProviderHealth(w http.ResponseWriter, r *http.Request) {
	g.healthMu.RLock()
	report := g.healthReport
	g.healthMu.RUnlock()
	if report == nil {
		report = &provider_health.Report{Providers: []provider_health.ProviderResult{}}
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
	SystemPrompt  string  `json:"system_prompt,omitempty"`
}

func (g *Gateway) handleModelFallbacks(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"models": g.modelFallbacks.List()})
	case http.MethodPut:
		var input struct {
			Model          string   `json:"model"`
			Provider       string   `json:"provider"`
			FallbackModels []string `json:"fallback_models"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求数据格式不正确"})
			return
		}
		alias, provider := strings.TrimSpace(input.Model), strings.TrimSpace(input.Provider)
		var primary Model
		matches := 0
		for _, model := range g.modelList {
			if !strings.EqualFold(model.Alias, alias) || provider != "" && !strings.EqualFold(model.Provider.Name, provider) {
				continue
			}
			primary = model
			matches++
		}
		if alias == "" || matches == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请选择已配置的首选模型"})
			return
		}
		if matches > 1 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "首选模型别名不唯一，请同时提供 provider"})
			return
		}
		fallbacks := make([]string, 0, len(input.FallbackModels))
		seen := make(map[string]bool, len(input.FallbackModels))
		for _, requestedAlias := range input.FallbackModels {
			requestedAlias = strings.TrimSpace(requestedAlias)
			key := strings.ToLower(requestedAlias)
			if requestedAlias == "" || seen[key] {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "备用模型不能为空或重复"})
				return
			}
			seen[key] = true
			var fallback Model
			fallbackMatches := 0
			for _, model := range g.modelList {
				if strings.EqualFold(model.Alias, requestedAlias) {
					fallback = model
					fallbackMatches++
				}
			}
			if fallbackMatches == 0 {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("备用模型 %q 未配置", requestedAlias)})
				return
			}
			if fallbackMatches > 1 {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("备用模型别名 %q 不唯一", requestedAlias)})
				return
			}
			if strings.EqualFold(primary.Alias, fallback.Alias) && strings.EqualFold(primary.Provider.Name, fallback.Provider.Name) {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "首选模型不能作为自己的备用模型"})
				return
			}
			fallbacks = append(fallbacks, fallback.Alias)
		}
		updated := modelfallback.Model{Alias: primary.Alias, Provider: primary.Provider.Name, FallbackModels: fallbacks}
		if err := g.modelFallbacks.Set(updated); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "保存备用模型失败"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"model": updated})
	default:
		w.Header().Set("Allow", "GET, PUT")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (g *Gateway) handleModelPresets(w http.ResponseWriter, r *http.Request) {
	const base = "/dashboard/api/model-presets"
	path := strings.TrimPrefix(r.URL.Path, base)
	if path == "/import" {
		g.importModelPresets(w, r)
		return
	}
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
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "预设名称与已配置的模型别名冲突"})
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
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求数据格式不正确"})
			return
		}
		if g.hasConfiguredAlias(input.Name) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "预设名称与已配置的模型别名冲突"})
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
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "预设名称与已配置的模型别名冲突"})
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

func (g *Gateway) handleModelAliases(w http.ResponseWriter, r *http.Request) {
	const base = "/dashboard/api/model-aliases"
	path := strings.TrimPrefix(r.URL.EscapedPath(), base)
	if path == "" {
		switch r.Method {
		case http.MethodGet:
			models := make([]modelAliasTarget, 0, len(g.modelList))
			for _, model := range g.modelList {
				models = append(models, modelAliasTarget{
					Alias: model.Alias, Provider: model.Provider.Name, UpstreamModel: model.Model,
				})
			}
			writeJSON(w, http.StatusOK, map[string]any{"aliases": g.modelAliases.List(), "models": models})
		case http.MethodPost:
			alias, err := decodeModelAlias(w, r)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			if err := g.validateModelAlias(alias, ""); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			if err := g.modelAliases.Create(alias); err != nil {
				g.writeModelAliasError(w, err)
				return
			}
			created, _ := g.modelAliases.Get(alias.Name)
			writeJSON(w, http.StatusCreated, created)
		default:
			w.Header().Set("Allow", "GET, POST")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
		return
	}
	if !strings.HasPrefix(path, "/") {
		http.NotFound(w, r)
		return
	}
	encodedName := strings.TrimPrefix(path, "/")
	if encodedName == "" || strings.Contains(encodedName, "/") {
		http.NotFound(w, r)
		return
	}
	name, err := url.PathUnescape(encodedName)
	if err != nil || strings.TrimSpace(name) == "" {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case http.MethodPut:
		alias, err := decodeModelAlias(w, r)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := g.validateModelAlias(alias, name); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := g.modelAliases.Update(name, alias); err != nil {
			g.writeModelAliasError(w, err)
			return
		}
		updated, _ := g.modelAliases.Get(alias.Name)
		writeJSON(w, http.StatusOK, updated)
	case http.MethodDelete:
		if err := g.modelAliases.Delete(name); err != nil {
			g.writeModelAliasError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.Header().Set("Allow", "PUT, DELETE")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

type modelAliasTarget struct {
	Alias         string `json:"alias"`
	Provider      string `json:"provider"`
	UpstreamModel string `json:"upstream_model"`
}

func decodeModelAlias(w http.ResponseWriter, r *http.Request) (modelaliases.Alias, error) {
	var alias modelaliases.Alias
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&alias); err != nil {
		return modelaliases.Alias{}, fmt.Errorf("请求数据格式不正确")
	}
	return alias, nil
}

func (g *Gateway) validateModelAlias(alias modelaliases.Alias, oldName string) error {
	provider := strings.TrimSpace(alias.Provider)
	modelAlias := strings.TrimSpace(alias.ModelAlias)
	if _, exists := g.modelByProvider[provider][modelAlias]; !exists {
		return fmt.Errorf("服务商“%s”未配置模型“%s”", provider, modelAlias)
	}
	name := strings.TrimSpace(alias.Name)
	if oldName == "" || !strings.EqualFold(name, oldName) {
		if g.hasConfiguredAlias(name) {
			return fmt.Errorf("模型别名与已配置的模型名称冲突")
		}
		if _, exists := g.presets.Get(name); exists {
			return fmt.Errorf("模型别名与预设名称冲突")
		}
	}
	return nil
}

func (g *Gateway) writeModelAliasError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	message := "保存模型别名失败，请稍后重试"
	if errors.Is(err, modelaliases.ErrNotFound) {
		status = http.StatusNotFound
		message = err.Error()
	} else if errors.Is(err, modelaliases.ErrExists) || errors.Is(err, modelaliases.ErrInvalid) {
		status = http.StatusBadRequest
		message = err.Error()
	}
	writeJSON(w, status, map[string]string{"error": message})
}

func (g *Gateway) importModelPresets(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
	data, err := io.ReadAll(r.Body)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无法读取导入文件，请确认文件大小不超过 8 MB"})
		return
	}
	var inputs []struct {
		Name            string  `json:"name"`
		Provider        string  `json:"provider"`
		Model           string  `json:"model"`
		ModelAlias      string  `json:"model_alias"`
		Temperature     float64 `json:"temperature"`
		MaxTokens       int     `json:"max_tokens"`
		MaxOutputTokens int     `json:"max_output_tokens"`
		SystemPrompt    string  `json:"system_prompt"`
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		err = json.Unmarshal(trimmed, &inputs)
	} else {
		var body struct {
			Presets []struct {
				Name            string  `json:"name"`
				Provider        string  `json:"provider"`
				Model           string  `json:"model"`
				ModelAlias      string  `json:"model_alias"`
				Temperature     float64 `json:"temperature"`
				MaxTokens       int     `json:"max_tokens"`
				MaxOutputTokens int     `json:"max_output_tokens"`
				SystemPrompt    string  `json:"system_prompt"`
			} `json:"presets"`
		}
		err = json.Unmarshal(trimmed, &body)
		inputs = body.Presets
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "预设 JSON 格式无效"})
		return
	}
	presets := make([]model_presets.Preset, len(inputs))
	for i, input := range inputs {
		model := input.Model
		if model == "" {
			model = input.ModelAlias
		}
		maxTokens := input.MaxTokens
		if maxTokens == 0 {
			maxTokens = input.MaxOutputTokens
		}
		presets[i] = model_presets.Preset{
			Name: input.Name, Provider: input.Provider, ModelAlias: model,
			Temperature: input.Temperature, MaxOutputTokens: maxTokens, SystemPrompt: input.SystemPrompt,
		}
		if err := g.validatePresetTarget(presets[i]); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if g.hasConfiguredAlias(presets[i].Name) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "预设名称与已配置的模型别名冲突"})
			return
		}
	}
	imported, err := g.presets.Import(presets)
	if err != nil {
		g.writePresetError(w, err)
		return
	}
	views := make([]modelPresetView, 0, len(imported))
	for _, preset := range imported {
		views = append(views, g.modelPresetView(preset))
	}
	writeJSON(w, http.StatusCreated, map[string]any{"presets": views})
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
		SystemPrompt    string  `json:"system_prompt"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&input); err != nil {
		return model_presets.Preset{}, fmt.Errorf("请求数据格式不正确")
	}
	if input.Model == "" {
		input.Model = input.ModelAlias
	}
	if input.MaxTokens == 0 {
		input.MaxTokens = input.MaxOutputTokens
	}
	return model_presets.Preset{Name: input.Name, Provider: input.Provider, ModelAlias: input.Model, Temperature: input.Temperature, MaxOutputTokens: input.MaxTokens, SystemPrompt: input.SystemPrompt}, nil
}

func (g *Gateway) validatePresetTarget(preset model_presets.Preset) error {
	if _, exists := g.modelByProvider[preset.Provider][preset.ModelAlias]; !exists {
		return fmt.Errorf("服务商“%s”未配置模型“%s”", preset.Provider, preset.ModelAlias)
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
	return modelPresetView{Name: preset.Name, Provider: preset.Provider, Model: preset.ModelAlias, UpstreamModel: model.Model, Temperature: preset.Temperature, MaxTokens: preset.MaxOutputTokens, SystemPrompt: preset.SystemPrompt}
}

func (g *Gateway) writePresetError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	message := "保存预设失败，请稍后重试"
	if errors.Is(err, model_presets.ErrNotFound) {
		status = http.StatusNotFound
		message = err.Error()
	} else if errors.Is(err, model_presets.ErrExists) || errors.Is(err, model_presets.ErrInvalid) {
		status = http.StatusBadRequest
		message = err.Error()
	}
	writeJSON(w, status, map[string]string{"error": message})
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

func (g *Gateway) handleRequestDetail(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/api/requests/")
	if id == "" || strings.Contains(id, "/") {
		http.NotFound(w, r)
		return
	}
	g.mu.RLock()
	var found *RequestRecord
	for index := range g.recent {
		if g.recent[index].ID == id {
			record := g.recent[index]
			found = &record
			break
		}
	}
	g.mu.RUnlock()
	if found == nil {
		stored, ok := g.usageCosts.RequestByID(id)
		if !ok {
			http.NotFound(w, r)
			return
		}
		record := RequestRecord{
			ID: stored.ID, CreatedAt: stored.CreatedAt, Project: stored.Project,
			Model: stored.Model, Provider: stored.Provider,
			Attempts:         stored.Attempts,
			EstimatedCostUSD: stored.EstimatedCostUSD,
			StatusCode:       stored.StatusCode, Status: stored.Status,
		}
		if count := len(stored.Attempts); count > 0 {
			record.UpstreamModel = stored.Attempts[count-1].UpstreamModel
			if count > 1 {
				record.Fallback = true
				record.FallbackReason = stored.Attempts[count-2].Reason
			}
		}
		if stored.LatencyMS != nil {
			record.LatencyMS = *stored.LatencyMS
		}
		record.FirstTokenMS = stored.FirstTokenMS
		record.OutputDurationMS = stored.OutputDurationMS
		if stored.Usage != nil {
			record.Usage = &Usage{}
			if stored.Usage.InputTokens != nil {
				record.Usage.PromptTokens = int(*stored.Usage.InputTokens)
				record.Usage.inputKnown = true
			}
			if stored.Usage.OutputTokens != nil {
				record.Usage.CompletionTokens = int(*stored.Usage.OutputTokens)
				record.Usage.outputKnown = true
			}
			if stored.Usage.TotalTokens != nil {
				record.Usage.TotalTokens = int(*stored.Usage.TotalTokens)
				record.Usage.totalKnown = true
			}
			if stored.Usage.CachedInputTokens != nil {
				cached := int(*stored.Usage.CachedInputTokens)
				record.Usage.CachedTokens = &cached
			}
		}
		found = &record
	}
	var replayRequest json.RawMessage
	var replayRequestCurlJSON []byte
	if len(found.ReplayRequest) > 0 {
		replayRequest = found.ReplayRequest
		cleanRequest, err := request_replay.SanitizeRequestJSON(replayRequest)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not sanitize request replay snapshot"})
			return
		}
		var replayRequestForCurl map[string]json.RawMessage
		if err := json.Unmarshal(cleanRequest, &replayRequestForCurl); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not read request replay snapshot"})
			return
		}
		delete(replayRequestForCurl, "router_provider")
		if err := redactReplayMessagesForCurl(replayRequestForCurl); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not redact request replay messages"})
			return
		}
		var replayRequestCurlJSONBuffer bytes.Buffer
		replayRequestCurlJSONEncoder := json.NewEncoder(&replayRequestCurlJSONBuffer)
		replayRequestCurlJSONEncoder.SetEscapeHTML(false)
		err = replayRequestCurlJSONEncoder.Encode(replayRequestForCurl)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not encode request replay snapshot"})
			return
		}
		replayRequestCurlJSON = bytes.TrimSuffix(replayRequestCurlJSONBuffer.Bytes(), []byte("\n"))
	}
	writeJSONWithoutHTMLEscaping(w, http.StatusOK, map[string]any{
		"request":                  found,
		"replay_request":           replayRequest,
		"replay_request_curl_json": string(replayRequestCurlJSON),
	})
}

const replayMessagePlaceholder = "<REPLACE_WITH_MESSAGE>"

func redactReplayMessagesForCurl(replayRequest map[string]json.RawMessage) error {
	rawMessages, ok := replayRequest["messages"]
	if !ok {
		return nil
	}
	var messages []json.RawMessage
	if err := json.Unmarshal(rawMessages, &messages); err != nil {
		return err
	}
	for index, rawMessage := range messages {
		var message map[string]json.RawMessage
		if err := json.Unmarshal(rawMessage, &message); err != nil {
			return err
		}
		if message == nil {
			continue
		}
		if _, ok := message["content"]; !ok {
			continue
		}
		message["content"] = json.RawMessage(`"<REPLACE_WITH_MESSAGE>"`)
		var messageBuffer bytes.Buffer
		messageEncoder := json.NewEncoder(&messageBuffer)
		messageEncoder.SetEscapeHTML(false)
		if err := messageEncoder.Encode(message); err != nil {
			return err
		}
		messages[index] = bytes.TrimSuffix(messageBuffer.Bytes(), []byte("\n"))
	}
	if messages == nil {
		return nil
	}
	var messagesBuffer bytes.Buffer
	messagesEncoder := json.NewEncoder(&messagesBuffer)
	messagesEncoder.SetEscapeHTML(false)
	if err := messagesEncoder.Encode(messages); err != nil {
		return err
	}
	replayRequest["messages"] = bytes.TrimSuffix(messagesBuffer.Bytes(), []byte("\n"))
	return nil
}

const usagePricingBasis = "所有费用均以 USD 估算，按当前保存的每千令牌单价回算所选日期；缓存输入单价未填写时按普通输入单价计算。上游未返回缓存令牌数时，已知输入令牌按普通输入单价估算。上游未返回完整输入/输出用量的请求显示为用量未知，不计入费用。"

func (g *Gateway) usageBreakdown(r *http.Request) (usage_costs.Breakdown, error) {
	return g.usageCosts.UsageBreakdown(
		r.URL.Query().Get("from"),
		r.URL.Query().Get("to"),
		r.URL.Query().Get("model"),
		r.URL.Query().Get("client_id"),
	)
}

func (g *Gateway) handleUsageBreakdown(w http.ResponseWriter, r *http.Request) {
	result, err := g.usageBreakdown(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "筛选条件无效，请检查日期范围和客户端标识。"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"summary":       result.Summary,
		"models":        result.Models,
		"clients":       result.Clients,
		"rows":          result.Rows,
		"requests":      result.Requests,
		"pricing_basis": usagePricingBasis,
	})
}

func (g *Gateway) handleUsageBreakdownExport(w http.ResponseWriter, r *http.Request) {
	result, err := g.usageBreakdown(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "筛选条件无效，请检查日期范围和客户端标识。"})
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="usage-breakdown.csv"; filename*=UTF-8''`+url.PathEscape("客户端用量汇总.csv"))
	if err := usage_costs.WriteBreakdownCSV(w, result.Rows); err != nil {
		log.Printf("write usage breakdown CSV: %v", err)
	}
}

func (g *Gateway) handleUsageBreakdownRequestsExport(w http.ResponseWriter, r *http.Request) {
	result, err := g.usageBreakdown(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "筛选条件无效，请检查日期范围和客户端标识。"})
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="usage-breakdown-requests.csv"; filename*=UTF-8''`+url.PathEscape("客户端用量请求明细.csv"))
	if err := usage_costs.WriteBreakdownRequestCSV(w, result.Requests); err != nil {
		log.Printf("write usage breakdown request CSV: %v", err)
	}
}

func (g *Gateway) handleUsageCosts(w http.ResponseWriter, r *http.Request) {
	from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")
	rows, err := g.usageCosts.Summary(from, to)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "日期范围无效，请使用 YYYY-MM-DD，且开始日期不能晚于结束日期。"})
		return
	}
	model := strings.TrimSpace(r.URL.Query().Get("model"))
	if model != "" {
		filtered := rows[:0]
		for _, row := range rows {
			if row.Model == model {
				filtered = append(filtered, row)
			}
		}
		rows = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"currency":      "USD",
		"pricing_basis": usagePricingBasis,
		"prices":        g.usagePriceList(),
		"days":          rows,
	})
}

func (g *Gateway) handleUsageCalendar(w http.ResponseWriter, r *http.Request) {
	rows, err := g.usageCalendar.SummaryForModel(
		r.URL.Query().Get("from"),
		r.URL.Query().Get("to"),
		r.URL.Query().Get("model"),
	)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "日期范围无效，请使用 YYYY-MM-DD，且开始日期不能晚于结束日期。"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"currency":      "USD",
		"time_zone":     usage_calendar.TimeZone,
		"pricing_basis": usagePricingBasis,
		"prices":        g.usagePriceList(),
		"days":          rows,
	})
}

func (g *Gateway) handleUsageCalendarExport(w http.ResponseWriter, r *http.Request) {
	rows, err := g.usageCalendar.SummaryForModel(
		r.URL.Query().Get("from"),
		r.URL.Query().Get("to"),
		r.URL.Query().Get("model"),
	)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "日期范围无效，请使用 YYYY-MM-DD，且开始日期不能晚于结束日期。"})
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="usage-calendar.csv"; filename*=UTF-8''`+url.PathEscape("每日模型用量.csv"))
	if err := usage_calendar.WriteCSV(w, rows); err != nil {
		log.Printf("write usage-calendar CSV: %v", err)
	}
}

func (g *Gateway) handleUsageCostRequests(w http.ResponseWriter, r *http.Request) {
	requests, err := g.usageCosts.Requests(
		r.URL.Query().Get("from"),
		r.URL.Query().Get("to"),
		strings.TrimSpace(r.URL.Query().Get("model")),
	)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "日期范围无效，请使用 YYYY-MM-DD，且开始日期不能晚于结束日期。"})
		return
	}
	for i := range requests {
		requests[i].KeyID = ""
	}
	writeJSON(w, http.StatusOK, map[string]any{"requests": requests})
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
	if (price.InputUSDPer1K == nil) != (price.OutputUSDPer1K == nil) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "输入和输出单价必须同时填写，或同时留空以清除价格"})
		return
	}
	if price.InputUSDPer1K == nil && price.CachedInputUSDPer1K != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "填写缓存单价前请先填写输入和输出单价"})
		return
	}
	for _, rate := range []*float64{price.InputUSDPer1K, price.OutputUSDPer1K, price.CachedInputUSDPer1K} {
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
	rows, err := g.usageCosts.Summary(r.URL.Query().Get("from"), r.URL.Query().Get("to"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "日期范围无效，请使用 YYYY-MM-DD，且开始日期不能晚于结束日期。"})
		return
	}
	model := strings.TrimSpace(r.URL.Query().Get("model"))
	if model != "" {
		filtered := rows[:0]
		for _, row := range rows {
			if row.Model == model {
				filtered = append(filtered, row)
			}
		}
		rows = filtered
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="usage-costs.csv"; filename*=UTF-8''`+url.PathEscape("用量账单.csv"))
	if err := usage_costs.WriteCSV(w, rows); err != nil {
		log.Printf("write usage-cost CSV: %v", err)
	}
}

func (g *Gateway) handleUsageCostRequestsExport(w http.ResponseWriter, r *http.Request) {
	requests, err := g.usageCosts.Requests(
		r.URL.Query().Get("from"),
		r.URL.Query().Get("to"),
		strings.TrimSpace(r.URL.Query().Get("model")),
	)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "日期范围无效，请使用 YYYY-MM-DD，且开始日期不能晚于结束日期。"})
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="usage-cost-requests.csv"; filename*=UTF-8''`+url.PathEscape("用量请求明细.csv"))
	if err := usage_costs.WriteRequestCSV(w, requests); err != nil {
		log.Printf("write usage request CSV: %v", err)
	}
}

func (g *Gateway) handleKeyUsageKeys(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "请求方法不受支持", http.StatusMethodNotAllowed)
		return
	}
	keys, err := g.usageCosts.KeyUsageKeysInRange(r.URL.Query().Get("from"), r.URL.Query().Get("to"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "日期范围无效，请使用 YYYY-MM-DD，且开始日期不能晚于结束日期。"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"keys": keys})
}

func (g *Gateway) handleKeyUsage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "请求方法不受支持", http.StatusMethodNotAllowed)
		return
	}
	result, err := g.usageCosts.KeyUsage(
		r.URL.Query().Get("key_id"), r.URL.Query().Get("from"), r.URL.Query().Get("to"),
	)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "日期范围或密钥标识无效"})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (g *Gateway) handleKeyUsageExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "请求方法不受支持", http.StatusMethodNotAllowed)
		return
	}
	if r.URL.Query().Get("key_id") == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请选择一个密钥后再导出明细"})
		return
	}
	result, err := g.usageCosts.KeyUsage(
		r.URL.Query().Get("key_id"), r.URL.Query().Get("from"), r.URL.Query().Get("to"),
	)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "日期范围或密钥标识无效"})
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="key-usage.csv"; filename*=UTF-8''`+url.PathEscape("密钥用量.csv"))
	if err := usage_costs.WriteKeyUsageCSV(w, result.Records); err != nil {
		log.Printf("write key-usage CSV: %v", err)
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
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	var input map[string]json.RawMessage
	if err := json.Unmarshal(body, &input); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}
	if input == nil {
		http.Error(w, "request body must be a JSON object", http.StatusBadRequest)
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
	var requestedPreset string
	if presetData, exists := input["router_preset"]; exists {
		if err := json.Unmarshal(presetData, &requestedPreset); err != nil {
			http.Error(w, "router_preset must be a string", http.StatusBadRequest)
			return
		}
	}
	delete(input, "router_preset")
	requestedModel := strings.TrimSpace(alias)
	requestedProvider := strings.TrimSpace(r.Header.Get("X-Router-Provider"))
	project := strings.TrimSpace(r.Header.Get("X-Project"))
	taskTag := strings.TrimSpace(r.Header.Get("X-Router-Task"))
	if taskData, exists := input["task_tag"]; exists {
		if err := json.Unmarshal(taskData, &taskTag); err != nil {
			http.Error(w, "task_tag 必须是字符串", http.StatusBadRequest)
			return
		}
	}
	contextLength, err := routingContextLength(input)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	delete(input, "task_tag")
	delete(input, "context_length")
	selectedRule, matchedRule := g.routingRules.Select(routingplayground.Input{
		Model: requestedModel, Task: taskTag, ContextLength: contextLength,
	})
	var routes []Model
	var selectedPreset routingpresets.Preset
	applyPreset := false
	if !matchedRule && requestedPreset != "" {
		var exists bool
		selectedPreset, exists = g.routingPresets.Get(requestedPreset)
		if !exists {
			http.Error(w, "未找到请求指定的路由方案", http.StatusBadRequest)
			return
		}
		applyPreset = true
	} else if !matchedRule && (requestedModel == "" || strings.EqualFold(requestedModel, "auto")) {
		selectedPreset, applyPreset = g.routingPresets.Active()
	}
	if matchedRule {
		routes, err = g.routesForRequest("", selectedRule.Model)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		profileName = ""
		requestedProvider = ""
	} else if applyPreset {
		var routeErr error
		routes, routeErr = g.routingPresetRoutes(selectedPreset)
		if routeErr != nil {
			http.Error(w, routeErr.Error(), http.StatusBadRequest)
			return
		}
		profileName = selectedPreset.RouterProfile
		requestedProvider = selectedPreset.Provider
		if selectedPreset.Temperature != nil {
			input["temperature"], _ = json.Marshal(*selectedPreset.Temperature)
		}
		if selectedPreset.MaxTokens != nil {
			input["max_tokens"], _ = json.Marshal(*selectedPreset.MaxTokens)
		}
	} else if configuredAlias, exists := g.modelAliases.Get(requestedModel); exists {
		if !configuredAlias.Enabled {
			http.Error(w, "模型别名已停用", http.StatusBadRequest)
			return
		}
		model, configured := g.modelByProvider[configuredAlias.Provider][configuredAlias.ModelAlias]
		if !configured {
			http.Error(w, "模型别名引用的模型未配置", http.StatusBadRequest)
			return
		}
		var routeErr error
		routes, routeErr = g.routesForModel(model, nil)
		if routeErr != nil {
			http.Error(w, routeErr.Error(), http.StatusBadRequest)
			return
		}
		profileName = ""
	} else if !g.hasConfiguredAlias(requestedModel) {
		if preset, ok := g.presets.Get(requestedModel); ok {
			model, configured := g.modelByProvider[preset.Provider][preset.ModelAlias]
			if !configured {
				http.Error(w, fmt.Sprintf("预设“%s”引用的模型已不在当前配置中", preset.Name), http.StatusBadRequest)
				return
			}
			if err := model_presets.ApplyDefaults(input, preset); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			var routeErr error
			routes, routeErr = g.routesForModel(model, nil)
			if routeErr != nil {
				http.Error(w, routeErr.Error(), http.StatusBadRequest)
				return
			}
			profileName = ""
		} else if requestedProvider != "" {
			http.Error(w, "所选服务商未配置该模型", http.StatusBadRequest)
			return
		} else {
			var err error
			routes, err = g.routesForRequest(profileName, requestedModel)
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		}
	} else if requestedProvider != "" {
		model, configured := g.modelByProvider[requestedProvider][requestedModel]
		if !configured {
			http.Error(w, "所选服务商未配置该模型", http.StatusBadRequest)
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
	var stream bool
	_ = json.Unmarshal(input["stream"], &stream)
	started := time.Now()
	keyID := inboundKeyID(r)
	lastFailureReason := ""
	attempts := make([]ModelAttempt, 0, len(routes))
	replayProvider := ""
	if len(routes) == 1 {
		replayProvider = routes[0].Provider.Name
	}
	replayRequest := request_replay.Capture(input, routes[0].Alias, profileName, replayProvider)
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
	for index, model := range routes {
		if r.Context().Err() != nil {
			return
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
		attempts = append(attempts, ModelAttempt{Model: model.Alias, Provider: model.Provider.Name, UpstreamModel: model.Model, Outcome: "failed"})
		attempt := &attempts[len(attempts)-1]
		route := requestRoute{
			RequestID: fmt.Sprintf("%d", time.Now().UnixNano()),
			Model:     model, Profile: profileName, RequestedModel: alias, Project: project,
			Fallback: index > 0, FallbackReason: lastFailureReason, KeyID: keyID,
			Attempts:      attempts,
			diagnostics:   r.Header.Get("X-Gateway-Trial-Diagnostics") == "1",
			ReplayRequest: replayRequest,
		}
		route.attemptStarted = time.Now()
		response, err := g.client.Do(req)
		if err != nil {
			attempt.LatencyMS = time.Since(route.attemptStarted).Milliseconds()
			attempt.Reason = "上游网络请求失败"
			if r.Context().Err() != nil {
				return
			}
			if index < len(routes)-1 {
				lastFailureReason = attempt.Reason
				continue
			}
			setRouteHeaders(w, route)
			setRouteDiagnostics(w, route)
			g.addRecord(g.newRecord(route, "failed", http.StatusBadGateway, nil, "", time.Since(started)))
			http.Error(w, "upstream request failed", http.StatusBadGateway)
			return
		}
		attempt.StatusCode = response.StatusCode
		attempt.Outcome = "completed"
		if response.StatusCode >= 300 {
			attempt.Outcome = "failed"
			attempt.Reason = fmt.Sprintf("上游返回 HTTP %d", response.StatusCode)
		}
		if index < len(routes)-1 && r.Context().Err() == nil && (response.StatusCode == http.StatusRequestTimeout || response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= http.StatusInternalServerError) {
			lastFailureReason = attempt.Reason
			_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 1<<20))
			attempt.LatencyMS = time.Since(route.attemptStarted).Milliseconds()
			_ = response.Body.Close()
			if r.Context().Err() != nil {
				return
			}
			continue
		}
		if stream && response.StatusCode < 300 {
			attempt.Outcome = "streaming"
			if !g.forwardStream(w, response, started, route) {
				_ = response.Body.Close()
				if r.Context().Err() != nil {
					return
				}
				if index < len(routes)-1 {
					lastFailureReason = attempt.Reason
					continue
				}
				setRouteHeaders(w, route)
				setRouteDiagnostics(w, route)
				g.addRecord(g.newRecord(route, "failed", http.StatusBadGateway, nil, "", time.Since(started)))
				http.Error(w, "could not read upstream response", http.StatusBadGateway)
				return
			}
			_ = response.Body.Close()
			return
		}
		if err := g.forwardResponse(w, response, route, started); err != nil {
			if r.Context().Err() != nil {
				_ = response.Body.Close()
				return
			}
			if index < len(routes)-1 {
				_ = response.Body.Close()
				lastFailureReason = attempt.Reason
				continue
			}
			setRouteHeaders(w, route)
			setRouteDiagnostics(w, route)
			g.addRecord(g.newRecord(route, "failed", http.StatusBadGateway, nil, "", time.Since(started)))
			http.Error(w, "could not read upstream response", http.StatusBadGateway)
		}
		_ = response.Body.Close()
		return
	}
}

type requestRoute struct {
	RequestID      string
	Model          Model
	Profile        string
	RequestedModel string
	Project        string
	Fallback       bool
	FallbackReason string
	Attempts       []ModelAttempt
	attemptStarted time.Time
	diagnostics    bool
	KeyID          string
	ReplayRequest  json.RawMessage
}

func (route requestRoute) finishResponse(finishedAt time.Time, readFailed bool) {
	if len(route.Attempts) == 0 {
		return
	}
	attempt := &route.Attempts[len(route.Attempts)-1]
	attempt.LatencyMS = finishedAt.Sub(route.attemptStarted).Milliseconds()
	if readFailed {
		attempt.Outcome = "failed"
		attempt.Reason = "上游响应读取失败"
	} else if attempt.Outcome == "streaming" {
		attempt.Outcome = "completed"
	}
}

func inboundKeyID(r *http.Request) string {
	if id := key_usage.IDFromRequest(r); id != "" {
		return id
	}
	return key_usage.UnkeyedID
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

func routeHopKey(provider, alias string) string {
	return strings.ToLower(strings.TrimSpace(provider)) + "\x00" + strings.ToLower(strings.TrimSpace(alias))
}

func (g *Gateway) routesForModel(primary Model, policyFallback []Model) ([]Model, error) {
	configured, err := g.configuredFallbackModels(primary)
	if err != nil {
		return nil, err
	}
	routes := make([]Model, 0, 1+len(configured)+len(policyFallback))
	routes = append(routes, primary)
	seen := map[string]bool{routeHopKey(primary.Provider.Name, primary.Alias): true}
	for _, model := range append(configured, policyFallback...) {
		key := routeHopKey(model.Provider.Name, model.Alias)
		if !seen[key] {
			seen[key] = true
			routes = append(routes, model)
		}
	}
	return routes, nil
}

func (g *Gateway) configuredFallbackModels(primary Model) ([]Model, error) {
	if g.modelFallbacks == nil {
		return nil, nil
	}
	configured, ok := g.modelFallbacks.Get(primary.Provider.Name, primary.Alias)
	if !ok || len(configured.FallbackModels) == 0 {
		return nil, nil
	}
	fallbacks := make([]Model, 0, len(configured.FallbackModels))
	for _, alias := range configured.FallbackModels {
		var match *Model
		for index := range g.modelList {
			if strings.EqualFold(g.modelList[index].Alias, alias) {
				if match != nil {
					return nil, fmt.Errorf("fallback alias %q is ambiguous", alias)
				}
				match = &g.modelList[index]
			}
		}
		if match == nil {
			return nil, fmt.Errorf("fallback alias %q is not configured", alias)
		}
		fallbacks = append(fallbacks, *match)
	}
	return fallbacks, nil
}

func (g *Gateway) forwardResponse(w http.ResponseWriter, response *http.Response, route requestRoute, started time.Time) error {
	body, err := io.ReadAll(response.Body)
	route.finishResponse(time.Now(), err != nil)
	if err != nil {
		return err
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
	if record.EstimatedCostUSD != nil {
		w.Header().Set("X-Estimated-Cost-USD", strconv.FormatFloat(*record.EstimatedCostUSD, 'f', -1, 64))
	}
	copyResponseHeaders(w.Header(), response.Header)
	setRouteHeaders(w, route)
	setRouteDiagnostics(w, route)
	g.addRecord(record)
	w.WriteHeader(response.StatusCode)
	_, _ = w.Write(body)
	return nil
}

func (g *Gateway) forwardStream(w http.ResponseWriter, response *http.Response, started time.Time, route requestRoute) bool {
	reader := bufio.NewReader(response.Body)
	line, err := reader.ReadBytes('\n')
	lineReadAt := time.Now()
	if len(line) == 0 && err != nil {
		// No stream bytes were sent to the client, so the caller can still retry.
		route.finishResponse(lineReadAt, true)
		return false
	}
	if len(route.Attempts) > 0 {
		route.Attempts[len(route.Attempts)-1].LatencyMS = lineReadAt.Sub(route.attemptStarted).Milliseconds()
	}
	copyResponseHeaders(w.Header(), response.Header)
	setRouteHeaders(w, route)
	setRouteDiagnostics(w, route)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(response.StatusCode)
	flusher, _ := w.(http.Flusher)
	content := strings.Builder{}
	var usage *Usage
	var firstTokenMS *int64
	var firstContentAt time.Time
	var eventData strings.Builder
	var eventDataAt time.Time
	eventHasData := false
	status := "completed"
	for {
		if len(line) > 0 {
			if _, writeErr := w.Write(line); writeErr != nil {
				status = "failed"
				break
			}
			if flusher != nil {
				flusher.Flush()
			}
			if line[len(line)-1] == '\n' {
				if bytes.Equal(line, []byte("\n")) || bytes.Equal(line, []byte("\r\n")) {
					if eventHasData {
						hasContent, _ := parseChunk([]byte(eventData.String()), &content, &usage)
						if hasContent && firstTokenMS == nil {
							elapsed := eventDataAt.Sub(started).Milliseconds()
							firstTokenMS = &elapsed
							firstContentAt = eventDataAt
						}
					}
					eventData.Reset()
					eventDataAt = time.Time{}
					eventHasData = false
				} else if bytes.HasPrefix(line, []byte("data:")) {
					if eventHasData {
						eventData.WriteByte('\n')
					} else {
						eventDataAt = lineReadAt
					}
					eventData.Write(bytes.TrimSpace(bytes.TrimPrefix(line, []byte("data:"))))
					eventHasData = true
				}
			}
		}
		if err != nil {
			if err != io.EOF || len(line) > 0 && line[len(line)-1] != '\n' || eventHasData {
				status = "failed"
			}
			break
		}
		line, err = reader.ReadBytes('\n')
		lineReadAt = time.Now()
	}
	finishedAt := time.Now()
	route.finishResponse(finishedAt, status != "completed")
	record := g.newRecord(route, status, response.StatusCode, usage, content.String(), finishedAt.Sub(started))
	record.FirstTokenMS = firstTokenMS
	if !firstContentAt.IsZero() {
		outputDurationMS := finishedAt.Sub(firstContentAt).Milliseconds()
		record.OutputDurationMS = &outputDurationMS
	}
	g.addRecord(record)
	return true
}

func parseChunk(data []byte, content *strings.Builder, usage **Usage) (hasContent, valid bool) {
	if len(data) == 0 || bytes.Equal(data, []byte("[DONE]")) {
		return false, false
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
		return false, false
	}
	if chunk.Usage != nil {
		*usage = chunk.Usage
	}
	for _, choice := range chunk.Choices {
		if choice.Delta.Content != "" || choice.Text != "" {
			hasContent = true
		}
		content.WriteString(choice.Delta.Content)
		content.WriteString(choice.Text)
	}
	return hasContent, true
}

func (g *Gateway) newRecord(route requestRoute, status string, statusCode int, usage *Usage, content string, latency time.Duration) RequestRecord {
	requestID := route.RequestID
	if requestID == "" {
		requestID = fmt.Sprintf("%d", time.Now().UnixNano())
	}
	if len([]rune(content)) > 12000 {
		content = string([]rune(content)[:12000])
	}
	model := route.Model
	var estimatedCost *float64
	if usage != nil && usage.inputKnown && usage.outputKnown {
		if inputRate, outputRate, cachedInputRate, configured := g.modelCosts(model); configured {
			cached := 0
			if usage.CachedTokens != nil {
				cached = *usage.CachedTokens
			}
			if usage.PromptTokens >= 0 && usage.CompletionTokens >= 0 && cached >= 0 && cached <= usage.PromptTokens {
				inputCost := float64(usage.PromptTokens-cached) * inputRate
				if cachedInputRate == nil {
					inputCost += float64(cached) * inputRate
				} else {
					inputCost += float64(cached) * *cachedInputRate
				}
				cost := (inputCost + float64(usage.CompletionTokens)*outputRate) / 1000
				estimatedCost = &cost
			}
		}
	}
	return RequestRecord{
		ID:               requestID,
		CreatedAt:        time.Now().UTC().Format(time.RFC3339Nano),
		Project:          route.Project,
		RequestedModel:   route.RequestedModel,
		Profile:          route.Profile,
		Model:            model.Alias,
		Provider:         model.Provider.Name,
		Upstream:         displayUpstream(model.Provider),
		UpstreamModel:    model.Model,
		LatencyMS:        latency.Milliseconds(),
		EstimatedCostUSD: estimatedCost,
		Fallback:         route.Fallback,
		FallbackReason:   route.FallbackReason,
		StatusCode:       statusCode,
		Attempts:         route.Attempts,
		Usage:            usage,
		Content:          content,
		Status:           status,
		KeyID:            route.KeyID,
		ReplayRequest:    route.ReplayRequest,
	}
}

func setRouteHeaders(w http.ResponseWriter, route requestRoute) {
	w.Header().Set("X-LLM-Router-Request-ID", route.RequestID)
	w.Header().Set("X-LLM-Router-Requested-Model", route.RequestedModel)
	w.Header().Set("X-LLM-Router-Model", route.Model.Alias)
	w.Header().Set("X-LLM-Router-Provider", route.Model.Provider.Name)
	w.Header().Set("X-LLM-Router-Upstream-Model", route.Model.Model)
	w.Header().Set("X-LLM-Router-Fallback", strconv.FormatBool(route.Fallback))
}

func setRouteDiagnostics(w http.ResponseWriter, route requestRoute) {
	if !route.diagnostics {
		return
	}
	details := make([]routeDiagnostic, 0, len(route.Attempts))
	for index, attempt := range route.Attempts {
		result := "failure"
		switch attempt.Outcome {
		case "completed":
			result = "success"
		case "streaming":
			result = "streaming"
		}
		duration := attempt.LatencyMS
		if duration < 0 {
			duration = 0
		}
		details = append(details, routeDiagnostic{
			Model: attempt.Model, Upstream: attempt.Provider, UpstreamModel: attempt.UpstreamModel, Attempt: index + 1,
			DurationMS: duration, Result: result, StatusCode: attempt.StatusCode,
		})
	}
	encoded, err := json.Marshal(details)
	if err != nil {
		return
	}
	w.Header().Set("X-Gateway-Trial-Route-Details", base64.RawURLEncoding.EncodeToString(encoded))
}

func (g *Gateway) modelCosts(model Model) (inputRate, outputRate float64, cachedInputRate *float64, configured bool) {
	var fallback *usage_costs.Price
	for _, price := range g.usageCosts.Prices() {
		if price.Model != model.Alias {
			continue
		}
		if price.Provider == model.Provider.Name {
			if price.InputUSDPer1K == nil || price.OutputUSDPer1K == nil {
				return 0, 0, nil, false
			}
			return *price.InputUSDPer1K, *price.OutputUSDPer1K, price.CachedInputUSDPer1K, true
		}
		if price.Provider == "" {
			fallback = &price
		}
	}
	if fallback != nil && fallback.InputUSDPer1K != nil && fallback.OutputUSDPer1K != nil {
		return *fallback.InputUSDPer1K, *fallback.OutputUSDPer1K, fallback.CachedInputUSDPer1K, true
	}
	return 0, 0, nil, false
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
		if record.Usage.totalKnown || record.Usage.TotalTokens != 0 {
			value := int64(record.Usage.TotalTokens)
			usage.TotalTokens = &value
		}
		if record.Usage.CachedTokens != nil {
			value := int64(*record.Usage.CachedTokens)
			usage.CachedInputTokens = &value
		}
	}
	if err := g.usageCosts.Append(usage_costs.Record{
		ID: record.ID, CreatedAt: record.CreatedAt, Project: record.Project, Model: record.Model,
		LatencyMS: &record.LatencyMS, FirstTokenMS: record.FirstTokenMS,
		OutputDurationMS: record.OutputDurationMS,
		Provider:         record.Provider, Usage: usage, KeyID: record.KeyID,
		Status: record.Status, StatusCode: record.StatusCode,
		Attempts: record.Attempts,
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

func writeJSONWithoutHTMLEscaping(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(value)
}
