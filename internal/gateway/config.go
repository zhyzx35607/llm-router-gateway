package gateway

import (
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/zhyzx35607/llm-router-gateway/gateway/chat_workspace"
	model_presets "github.com/zhyzx35607/llm-router-gateway/gateway/model_presets"
	"github.com/zhyzx35607/llm-router-gateway/gateway/prompt_batches"
	"github.com/zhyzx35607/llm-router-gateway/gateway/prompt_templates"
	"github.com/zhyzx35607/llm-router-gateway/gateway/provider_health"
	routingpolicies "github.com/zhyzx35607/llm-router-gateway/gateway/routing_policies"
	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
	"gopkg.in/yaml.v3"
)

type Config struct {
	Address             string
	Providers           []Provider
	RoutingProfiles     []routingpolicies.Profile
	PresetStore         *model_presets.Store
	ChatStore           *chat_workspace.Store
	PromptBatchStore    *prompt_batches.Store
	PromptTemplateStore *prompt_templates.Store
	UsageCostsStore     *usage_costs.Store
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
	Currency                   string                       `yaml:"currency"`
	InputCostPer1MTokens       *float64                     `yaml:"input_cost_per_1m_tokens"`
	OutputCostPer1MTokens      *float64                     `yaml:"output_cost_per_1m_tokens"`
	CachedInputCostPer1MTokens *float64                     `yaml:"cached_input_cost_per_1m_tokens"`
	// The per-1K fields remain readable for existing configurations.
	InputCostPer1KTokens       *float64 `yaml:"input_cost_per_1k_tokens"`
	OutputCostPer1KTokens      *float64 `yaml:"output_cost_per_1k_tokens"`
	CachedInputCostPer1KTokens *float64 `yaml:"cached_input_cost_per_1k_tokens"`
}

type fileConfig struct {
	Server struct {
		Address string `yaml:"address"`
	} `yaml:"server"`
	Providers       []Provider `yaml:"providers"`
	RoutingProfiles string     `yaml:"routing_profiles"`
	ModelPresets    string     `yaml:"model_presets"`
	ChatWorkspace   string     `yaml:"chat_workspace"`
	PromptBatches   string     `yaml:"prompt_batches"`
	PromptTemplates string     `yaml:"prompt_templates"`
	UsageCosts      string     `yaml:"usage_costs"`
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
	if len(raw.Providers) == 0 {
		return Config{}, fmt.Errorf("config must define at least one provider")
	}
	seenProviders := make(map[string]bool)
	for i := range raw.Providers {
		provider := &raw.Providers[i]
		provider.APIKey = os.ExpandEnv(provider.APIKey)
		if strings.TrimSpace(provider.Name) == "" {
			return Config{}, fmt.Errorf("provider %d must have a name", i+1)
		}
		if seenProviders[strings.ToLower(provider.Name)] {
			return Config{}, fmt.Errorf("provider name %q is configured more than once", provider.Name)
		}
		seenProviders[strings.ToLower(provider.Name)] = true
		parsedURL, err := url.Parse(provider.BaseURL)
		if err != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") || parsedURL.Host == "" || parsedURL.User != nil {
			return Config{}, fmt.Errorf("provider %q must have an HTTP(S) base_url without embedded credentials", provider.Name)
		}
		if len(provider.Models) == 0 {
			return Config{}, fmt.Errorf("provider %q must define at least one model", provider.Name)
		}
		seenAliases := make(map[string]bool)
		for _, model := range provider.Models {
			if strings.TrimSpace(model.Alias) == "" || strings.TrimSpace(model.Model) == "" {
				return Config{}, fmt.Errorf("provider %q models require alias and model", provider.Name)
			}
			newRates := []*float64{model.InputCostPer1MTokens, model.OutputCostPer1MTokens, model.CachedInputCostPer1MTokens}
			legacyRates := []*float64{model.InputCostPer1KTokens, model.OutputCostPer1KTokens, model.CachedInputCostPer1KTokens}
			hasNewRates, hasLegacyRates := false, false
			for _, rate := range newRates {
				hasNewRates = hasNewRates || rate != nil
			}
			for _, rate := range legacyRates {
				hasLegacyRates = hasLegacyRates || rate != nil
			}
			if hasNewRates && hasLegacyRates {
				return Config{}, fmt.Errorf("provider %q model %q cannot mix per-million and legacy per-thousand prices", provider.Name, model.Alias)
			}
			rates := newRates
			if hasLegacyRates {
				rates = legacyRates
			}
			for _, rate := range rates {
				if rate != nil && (math.IsNaN(*rate) || math.IsInf(*rate, 0) || *rate < 0) {
					return Config{}, fmt.Errorf("provider %q model %q token costs must be finite and non-negative", provider.Name, model.Alias)
				}
			}
			if rates[2] != nil && (rates[0] == nil || rates[1] == nil) {
				return Config{}, fmt.Errorf("provider %q model %q cached input cost requires input and output costs", provider.Name, model.Alias)
			}
			if (rates[0] == nil) != (rates[1] == nil) {
				return Config{}, fmt.Errorf("provider %q model %q input and output costs must be provided together", provider.Name, model.Alias)
			}
			if seenAliases[model.Alias] {
				return Config{}, fmt.Errorf("model alias %q is configured more than once for provider %q", model.Alias, provider.Name)
			}
			seenAliases[model.Alias] = true
		}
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
	return Config{Address: raw.Server.Address, Providers: raw.Providers, RoutingProfiles: profiles, PresetStore: presets, ChatStore: chats, PromptBatchStore: promptBatches, PromptTemplateStore: promptTemplates, UsageCostsStore: usageCosts}, nil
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
			inputRate, outputRate, cachedRate := model.InputCostPer1MTokens, model.OutputCostPer1MTokens, model.CachedInputCostPer1MTokens
			if inputRate == nil && model.InputCostPer1KTokens != nil {
				converted := *model.InputCostPer1KTokens * 1000
				inputRate = &converted
			}
			if outputRate == nil && model.OutputCostPer1KTokens != nil {
				converted := *model.OutputCostPer1KTokens * 1000
				outputRate = &converted
			}
			if cachedRate == nil && model.CachedInputCostPer1KTokens != nil {
				converted := *model.CachedInputCostPer1KTokens * 1000
				cachedRate = &converted
			}
			if inputRate == nil || outputRate == nil {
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
				Model: model.Alias, Provider: provider.Name, Currency: model.Currency,
				InputCostPer1MTokens: inputRate, OutputCostPer1MTokens: outputRate,
				CachedInputCostPer1MTokens: cachedRate,
			}
			if err := store.SetPrice(price); err != nil {
				return err
			}
			prices = append(prices, price)
		}
	}
	return nil
}
