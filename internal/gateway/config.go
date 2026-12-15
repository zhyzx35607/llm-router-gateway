package gateway

import (
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/gateway/chat_sessions"
	"github.com/zhyzx35607/llm-router-gateway/gateway/chat_workspace"
	"github.com/zhyzx35607/llm-router-gateway/gateway/key_usage"
	modelaliases "github.com/zhyzx35607/llm-router-gateway/gateway/model_aliases"
	modelfallback "github.com/zhyzx35607/llm-router-gateway/gateway/model_fallback"
	modelfavorites "github.com/zhyzx35607/llm-router-gateway/gateway/model_favorites"
	model_presets "github.com/zhyzx35607/llm-router-gateway/gateway/model_presets"
	"github.com/zhyzx35607/llm-router-gateway/gateway/prompt_batches"
	"github.com/zhyzx35607/llm-router-gateway/gateway/prompt_library"
	"github.com/zhyzx35607/llm-router-gateway/gateway/prompt_templates"
	"github.com/zhyzx35607/llm-router-gateway/gateway/provider_health"
	requesttemplates "github.com/zhyzx35607/llm-router-gateway/gateway/request_templates"
	routingplayground "github.com/zhyzx35607/llm-router-gateway/gateway/routing_playground"
	routingpolicies "github.com/zhyzx35607/llm-router-gateway/gateway/routing_policies"
	routingpresets "github.com/zhyzx35607/llm-router-gateway/gateway/routing_presets"
	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
	"gopkg.in/yaml.v3"
)

type Config struct {
	Address               string
	ModelCompareTimeout   time.Duration
	Providers             []Provider
	RoutingProfiles       []routingpolicies.Profile
	RoutingPresetStore    *routingpresets.Store
	RoutingRuleStore      *routingplayground.Store
	PresetStore           *model_presets.Store
	ModelFallbackStore    *modelfallback.Store
	ChatStore             *chat_workspace.Store
	ChatSessionStore      *chat_sessions.Store
	PromptBatchStore      *prompt_batches.Store
	PromptLibraryStore    *prompt_library.Store
	PromptTemplateStore   *prompt_templates.Store
	RequestTemplatesStore *requesttemplates.Store
	UsageCostsStore       *usage_costs.Store
	ModelAliasStore       *modelaliases.Store
	ModelFavoritesStore   *modelfavorites.Store
}

type Provider struct {
	Name    string        `yaml:"name"`
	BaseURL string        `yaml:"base_url"`
	APIKey  string        `yaml:"api_key"`
	Models  []ModelConfig `yaml:"models"`
}

type ModelConfig struct {
	Alias                      string                       `yaml:"alias"`
	Model                      string                       `yaml:"model"`
	Capabilities               provider_health.Capabilities `yaml:"capabilities"`
	InputCostPer1KTokens       *float64                     `yaml:"input_cost_per_1k_tokens"`
	OutputCostPer1KTokens      *float64                     `yaml:"output_cost_per_1k_tokens"`
	CachedInputCostPer1KTokens *float64                     `yaml:"cached_input_cost_per_1k_tokens"`
	FallbackModels             []string                     `yaml:"fallback_models"`
}

type fileConfig struct {
	Server struct {
		Address               string `yaml:"address"`
		ModelCompareTimeoutMS int64  `yaml:"model_compare_timeout_ms"`
	} `yaml:"server"`
	Providers         []Provider `yaml:"providers"`
	RoutingProfiles   string     `yaml:"routing_profiles"`
	RoutingPresets    string     `yaml:"routing_presets"`
	RoutingPlayground string     `yaml:"routing_playground"`
	ModelPresets      string     `yaml:"model_presets"`
	ModelAliases      string     `yaml:"model_aliases"`
	ModelFavorites    string     `yaml:"model_favorites"`
	ModelFallbacks    string     `yaml:"model_fallbacks"`
	ChatWorkspace     string     `yaml:"chat_workspace"`
	ChatSessions      string     `yaml:"chat_sessions"`
	PromptBatches     string     `yaml:"prompt_batches"`
	PromptLibrary     string     `yaml:"prompt_library"`
	PromptTemplates   string     `yaml:"prompt_templates"`
	RequestTemplates  string     `yaml:"request_templates"`
	UsageCosts        string     `yaml:"usage_costs"`
	KeyUsage          string     `yaml:"key_usage"`
}

type Model struct {
	Alias        string
	Model        string
	Provider     Provider
	Capabilities provider_health.Capabilities
}

func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	var raw fileConfig
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return Config{}, fmt.Errorf("parse config: %w", err)
	}
	if raw.Server.Address == "" {
		raw.Server.Address = ":8080"
	}
	const defaultModelCompareTimeoutMS = int64(60_000)
	const maxModelCompareTimeoutMS = int64(1<<63-1) / int64(time.Millisecond)
	if raw.Server.ModelCompareTimeoutMS == 0 {
		raw.Server.ModelCompareTimeoutMS = defaultModelCompareTimeoutMS
	}
	if raw.Server.ModelCompareTimeoutMS < 0 || raw.Server.ModelCompareTimeoutMS > maxModelCompareTimeoutMS {
		return Config{}, fmt.Errorf("server.model_compare_timeout_ms must be a positive duration in milliseconds")
	}
	if len(raw.Providers) == 0 {
		return Config{}, fmt.Errorf("config must define at least one provider")
	}
	seenProviders := make(map[string]bool)
	for i := range raw.Providers {
		provider := &raw.Providers[i]
		provider.APIKey = os.ExpandEnv(provider.APIKey)
		name := strings.TrimSpace(provider.Name)
		if name == "" {
			return Config{}, fmt.Errorf("provider %d must have a name", i+1)
		}
		if name != provider.Name {
			return Config{}, fmt.Errorf("provider name %q must not contain surrounding whitespace", provider.Name)
		}
		if seenProviders[strings.ToLower(name)] {
			return Config{}, fmt.Errorf("provider name %q is configured more than once", provider.Name)
		}
		seenProviders[strings.ToLower(name)] = true
		parsedURL, err := url.Parse(provider.BaseURL)
		if err != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") || parsedURL.Host == "" || parsedURL.User != nil {
			return Config{}, fmt.Errorf("provider %q must have an HTTP(S) base_url without embedded credentials", provider.Name)
		}
		if len(provider.Models) == 0 {
			return Config{}, fmt.Errorf("provider %q must define at least one model", provider.Name)
		}
		seenAliases := make([]string, 0, len(provider.Models))
		for _, model := range provider.Models {
			alias := strings.TrimSpace(model.Alias)
			if alias == "" || strings.TrimSpace(model.Model) == "" {
				return Config{}, fmt.Errorf("provider %q models require alias and model", provider.Name)
			}
			if alias != model.Alias {
				return Config{}, fmt.Errorf("model alias %q for provider %q must not contain surrounding whitespace", model.Alias, provider.Name)
			}
			for _, rate := range []*float64{model.InputCostPer1KTokens, model.OutputCostPer1KTokens, model.CachedInputCostPer1KTokens} {
				if rate != nil && (math.IsNaN(*rate) || math.IsInf(*rate, 0) || *rate < 0) {
					return Config{}, fmt.Errorf("provider %q model %q token costs must be finite and non-negative", provider.Name, model.Alias)
				}
			}
			if model.CachedInputCostPer1KTokens != nil && (model.InputCostPer1KTokens == nil || model.OutputCostPer1KTokens == nil) {
				return Config{}, fmt.Errorf("provider %q model %q cached input cost requires input and output costs", provider.Name, model.Alias)
			}
			for _, seenAlias := range seenAliases {
				if strings.EqualFold(alias, seenAlias) {
					return Config{}, fmt.Errorf("model alias %q is configured more than once for provider %q", model.Alias, provider.Name)
				}
			}
			seenAliases = append(seenAliases, alias)
		}
	}

	fallbackDefaults := make([]modelfallback.Model, 0)
	for _, provider := range raw.Providers {
		for _, model := range provider.Models {
			fallbackDefaults = append(fallbackDefaults, modelfallback.Model{
				Alias: model.Alias, Provider: provider.Name, FallbackModels: model.FallbackModels,
			})
		}
	}
	if err := validateFallbackReferences(fallbackDefaults, raw.Providers); err != nil {
		return Config{}, err
	}
	fallbacksPath := raw.ModelFallbacks
	if fallbacksPath == "" {
		fallbacksPath = "model-fallbacks.json"
	}
	if !filepath.IsAbs(fallbacksPath) {
		fallbacksPath = filepath.Join(filepath.Dir(path), fallbacksPath)
	}
	fallbacks, err := modelfallback.Open(fallbacksPath, fallbackDefaults)
	if err != nil {
		return Config{}, fmt.Errorf("open model fallbacks: %w", err)
	}
	if err := validateFallbackReferences(fallbacks.List(), raw.Providers); err != nil {
		return Config{}, err
	}
	modelAliasesPath := raw.ModelAliases
	if modelAliasesPath == "" {
		modelAliasesPath = "model-aliases.json"
	}
	if !filepath.IsAbs(modelAliasesPath) {
		modelAliasesPath = filepath.Join(filepath.Dir(path), modelAliasesPath)
	}
	modelAliases, err := modelaliases.Open(modelAliasesPath)
	if err != nil {
		return Config{}, fmt.Errorf("打开模型别名：%w", err)
	}
	if err := validateModelAliasReferences(modelAliases.List(), raw.Providers); err != nil {
		return Config{}, err
	}
	modelFavoritesPath := raw.ModelFavorites
	if modelFavoritesPath == "" {
		modelFavoritesPath = "model-favorites.json"
	}
	if !filepath.IsAbs(modelFavoritesPath) {
		modelFavoritesPath = filepath.Join(filepath.Dir(path), modelFavoritesPath)
	}
	modelFavorites, err := modelfavorites.Open(modelFavoritesPath)
	if err != nil {
		return Config{}, fmt.Errorf("打开常用模型：%w", err)
	}
	routingRulesPath := raw.RoutingPlayground
	if routingRulesPath == "" {
		routingRulesPath = "routing-rules.json"
	}
	if !filepath.IsAbs(routingRulesPath) {
		routingRulesPath = filepath.Join(filepath.Dir(path), routingRulesPath)
	}
	routingRules, err := routingplayground.Open(routingRulesPath)
	if err != nil {
		return Config{}, fmt.Errorf("打开路由规则：%w", err)
	}
	var profiles []routingpolicies.Profile
	if raw.RoutingProfiles != "" {
		profilesPath := raw.RoutingProfiles
		if !filepath.IsAbs(profilesPath) {
			profilesPath = filepath.Join(filepath.Dir(path), profilesPath)
		}
		profileFile, err := os.Open(profilesPath)
		if err != nil {
			return Config{}, fmt.Errorf("open routing profiles: %w", err)
		}
		profiles, err = routingpolicies.Load(profileFile)
		closeErr := profileFile.Close()
		if err != nil {
			return Config{}, err
		}
		if closeErr != nil {
			return Config{}, fmt.Errorf("close routing profiles: %w", closeErr)
		}
	}
	routingPresetsPath := raw.RoutingPresets
	if routingPresetsPath == "" {
		routingPresetsPath = "routing-presets.json"
	}
	if !filepath.IsAbs(routingPresetsPath) {
		routingPresetsPath = filepath.Join(filepath.Dir(path), routingPresetsPath)
	}
	routingPresets, err := routingpresets.Open(routingPresetsPath)
	if err != nil {
		return Config{}, fmt.Errorf("open routing presets: %w", err)
	}
	if err := validateRoutingPresets(routingPresets.List(), raw.Providers, profiles); err != nil {
		return Config{}, err
	}
	presetsPath := raw.ModelPresets
	if presetsPath == "" {
		presetsPath = "model-presets.json"
	}
	if !filepath.IsAbs(presetsPath) {
		presetsPath = filepath.Join(filepath.Dir(path), presetsPath)
	}
	presets, err := model_presets.Open(presetsPath)
	if err != nil {
		return Config{}, fmt.Errorf("open model presets: %w", err)
	}
	chatWorkspacePath := raw.ChatWorkspace
	if chatWorkspacePath == "" {
		chatWorkspacePath = "chat-workspace.json"
	}
	if !filepath.IsAbs(chatWorkspacePath) {
		chatWorkspacePath = filepath.Join(filepath.Dir(path), chatWorkspacePath)
	}
	chats, err := chat_workspace.Open(chatWorkspacePath)
	if err != nil {
		return Config{}, fmt.Errorf("open chat workspace: %w", err)
	}
	chatSessionsPath := raw.ChatSessions
	if chatSessionsPath == "" {
		chatSessionsPath = "chat-sessions.json"
	}
	if !filepath.IsAbs(chatSessionsPath) {
		chatSessionsPath = filepath.Join(filepath.Dir(path), chatSessionsPath)
	}
	chatSessions, err := chat_sessions.Open(chatSessionsPath)
	if err != nil {
		return Config{}, fmt.Errorf("open chat sessions: %w", err)
	}
	promptBatchesPath := raw.PromptBatches
	if promptBatchesPath == "" {
		promptBatchesPath = "prompt-batches.json"
	}
	if !filepath.IsAbs(promptBatchesPath) {
		promptBatchesPath = filepath.Join(filepath.Dir(path), promptBatchesPath)
	}
	promptBatches, err := prompt_batches.Open(promptBatchesPath)
	if err != nil {
		return Config{}, fmt.Errorf("open prompt batches: %w", err)
	}
	promptLibraryPath := raw.PromptLibrary
	if promptLibraryPath == "" {
		promptLibraryPath = "prompt-library.json"
	}
	if !filepath.IsAbs(promptLibraryPath) {
		promptLibraryPath = filepath.Join(filepath.Dir(path), promptLibraryPath)
	}
	promptLibrary, err := prompt_library.Open(promptLibraryPath)
	if err != nil {
		return Config{}, fmt.Errorf("open prompt library: %w", err)
	}
	promptTemplatesPath := raw.PromptTemplates
	if promptTemplatesPath == "" {
		promptTemplatesPath = "prompt-templates.json"
	}
	if !filepath.IsAbs(promptTemplatesPath) {
		promptTemplatesPath = filepath.Join(filepath.Dir(path), promptTemplatesPath)
	}
	promptTemplates, err := prompt_templates.Open(promptTemplatesPath)
	if err != nil {
		return Config{}, fmt.Errorf("open prompt templates: %w", err)
	}
	if err := promptTemplates.SeedExamples(); err != nil {
		return Config{}, fmt.Errorf("seed prompt templates: %w", err)
	}
	requestTemplatesPath := raw.RequestTemplates
	if requestTemplatesPath == "" {
		requestTemplatesPath = "request-templates.json"
	}
	if !filepath.IsAbs(requestTemplatesPath) {
		requestTemplatesPath = filepath.Join(filepath.Dir(path), requestTemplatesPath)
	}
	requestTemplates, err := requesttemplates.Open(requestTemplatesPath)
	if err != nil {
		return Config{}, fmt.Errorf("open request templates: %w", err)
	}
	if err := requestTemplates.SeedExamples(firstConfiguredModelAlias(raw.Providers)); err != nil {
		return Config{}, fmt.Errorf("seed request templates: %w", err)
	}
	usageCostsPath := raw.UsageCosts
	if usageCostsPath == "" {
		usageCostsPath = "usage-costs.json"
	}
	if !filepath.IsAbs(usageCostsPath) {
		usageCostsPath = filepath.Join(filepath.Dir(path), usageCostsPath)
	}
	usageCosts, err := usage_costs.Open(usageCostsPath)
	if err != nil {
		return Config{}, fmt.Errorf("open usage costs: %w", err)
	}
	if err := seedUsagePrices(usageCosts, raw.Providers); err != nil {
		_ = usageCosts.Close()
		return Config{}, fmt.Errorf("seed usage prices: %w", err)
	}
	keyUsagePath := raw.KeyUsage
	if keyUsagePath == "" {
		keyUsagePath = "key-usage.jsonl"
	}
	if !filepath.IsAbs(keyUsagePath) {
		keyUsagePath = filepath.Join(filepath.Dir(path), keyUsagePath)
	}
	if _, err := os.Stat(keyUsagePath); err == nil {
		legacyKeyUsage, err := key_usage.Open(keyUsagePath)
		if err != nil {
			_ = usageCosts.Close()
			return Config{}, fmt.Errorf("open legacy key usage: %w", err)
		}
		legacyRecords := legacyKeyUsage.Records()
		closeErr := legacyKeyUsage.Close()
		if closeErr != nil {
			_ = usageCosts.Close()
			return Config{}, fmt.Errorf("close legacy key usage: %w", closeErr)
		}
		if err := usageCosts.ImportLegacyKeyUsage(legacyRecords); err != nil {
			_ = usageCosts.Close()
			return Config{}, fmt.Errorf("migrate legacy key usage: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		_ = usageCosts.Close()
		return Config{}, fmt.Errorf("check legacy key usage: %w", err)
	}
	return Config{Address: raw.Server.Address, ModelCompareTimeout: time.Duration(raw.Server.ModelCompareTimeoutMS) * time.Millisecond, Providers: raw.Providers, RoutingProfiles: profiles, RoutingPresetStore: routingPresets, RoutingRuleStore: routingRules, PresetStore: presets, ModelFallbackStore: fallbacks, ChatStore: chats, ChatSessionStore: chatSessions, PromptBatchStore: promptBatches, PromptLibraryStore: promptLibrary, PromptTemplateStore: promptTemplates, RequestTemplatesStore: requestTemplates, UsageCostsStore: usageCosts, ModelAliasStore: modelAliases, ModelFavoritesStore: modelFavorites}, nil
}

func firstConfiguredModelAlias(providers []Provider) string {
	for _, provider := range providers {
		if len(provider.Models) > 0 {
			return provider.Models[0].Alias
		}
	}
	return ""
}

func validateModelAliasReferences(aliases []modelaliases.Alias, providers []Provider) error {
	for _, alias := range aliases {
		var targetExists bool
		for _, provider := range providers {
			if strings.EqualFold(provider.Name, alias.Provider) {
				for _, model := range provider.Models {
					if strings.EqualFold(model.Alias, alias.ModelAlias) {
						targetExists = true
						break
					}
				}
			}
			for _, model := range provider.Models {
				if strings.EqualFold(model.Alias, alias.Name) {
					return fmt.Errorf("模型别名 %q 与已配置模型别名冲突", alias.Name)
				}
			}
		}
		if !targetExists {
			return fmt.Errorf("模型别名 %q 引用了不存在的服务商或模型", alias.Name)
		}
	}
	return nil
}

func validateRoutingPresets(presets []routingpresets.Preset, providers []Provider, profiles []routingpolicies.Profile) error {
	for _, preset := range presets {
		modelFound := false
		for _, provider := range providers {
			if preset.Provider != "" && !strings.EqualFold(provider.Name, preset.Provider) {
				continue
			}
			for _, model := range provider.Models {
				if strings.EqualFold(model.Alias, preset.Model) {
					modelFound = true
					break
				}
			}
		}
		if !modelFound {
			return fmt.Errorf("路由方案 %q 引用了未配置的模型或服务商", preset.Name)
		}
		if preset.RouterProfile != "" {
			profileFound := false
			for _, profile := range profiles {
				if strings.EqualFold(profile.Name, preset.RouterProfile) {
					profileFound = true
					break
				}
			}
			if !profileFound {
				return fmt.Errorf("路由方案 %q 引用了未配置的路由配置 %q", preset.Name, preset.RouterProfile)
			}
		}
	}
	return nil
}

func validateFallbackReferences(fallbacks []modelfallback.Model, providers []Provider) error {
	modelsByAlias := make(map[string][]string)
	for _, provider := range providers {
		for _, model := range provider.Models {
			key := strings.ToLower(strings.TrimSpace(model.Alias))
			modelsByAlias[key] = append(modelsByAlias[key], provider.Name)
		}
	}
	for _, model := range fallbacks {
		seen := make(map[string]bool)
		for _, alias := range model.FallbackModels {
			alias = strings.TrimSpace(alias)
			key := strings.ToLower(alias)
			if alias == "" || seen[key] {
				return fmt.Errorf("model %q/%q has an empty or duplicate fallback alias %q", model.Provider, model.Alias, alias)
			}
			seen[key] = true
			providers := modelsByAlias[key]
			if len(providers) != 1 {
				if len(providers) == 0 {
					return fmt.Errorf("model %q/%q references unknown fallback alias %q", model.Provider, model.Alias, alias)
				}
				return fmt.Errorf("fallback alias %q must be unique across providers", alias)
			}
			if strings.EqualFold(alias, model.Alias) && strings.EqualFold(providers[0], model.Provider) {
				return fmt.Errorf("model %q/%q cannot fall back to itself", model.Provider, model.Alias)
			}
		}
	}
	return nil
}

func (c Config) Models() []Model {
	var models []Model
	for _, provider := range c.Providers {
		for _, model := range provider.Models {
			models = append(models, Model{
				Alias: model.Alias, Model: model.Model, Provider: provider, Capabilities: model.Capabilities,
			})
		}
	}
	return models
}

func seedUsagePrices(store *usage_costs.Store, providers []Provider) error {
	prices := store.Prices()
	for _, provider := range providers {
		for _, model := range provider.Models {
			if model.InputCostPer1KTokens == nil || model.OutputCostPer1KTokens == nil {
				continue
			}
			exists := false
			for _, price := range prices {
				if price.Model == model.Alias && (price.Provider == "" || price.Provider == provider.Name) {
					exists = true
					break
				}
			}
			if exists {
				continue
			}
			price := usage_costs.Price{
				Model: model.Alias, Provider: provider.Name,
				InputUSDPer1K:       model.InputCostPer1KTokens,
				OutputUSDPer1K:      model.OutputCostPer1KTokens,
				CachedInputUSDPer1K: model.CachedInputCostPer1KTokens,
			}
			if err := store.SetPrice(price); err != nil {
				return err
			}
			prices = append(prices, price)
		}
	}
	return nil
}
