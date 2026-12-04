package gateway

import (
	"fmt"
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
}

type Provider struct {
	Name    string        `yaml:"name"`
	BaseURL string        `yaml:"base_url"`
	APIKey  string        `yaml:"api_key"`
	Models  []ModelConfig `yaml:"models"`
}

type ModelConfig struct {
	Alias                 string                       `yaml:"alias"`
	Model                 string                       `yaml:"model"`
	Capabilities          provider_health.Capabilities `yaml:"capabilities"`
	InputCostPer1KTokens  *float64                     `yaml:"input_cost_per_1k_tokens"`
	OutputCostPer1KTokens *float64                     `yaml:"output_cost_per_1k_tokens"`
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
			if (model.InputCostPer1KTokens != nil && *model.InputCostPer1KTokens < 0) ||
				(model.OutputCostPer1KTokens != nil && *model.OutputCostPer1KTokens < 0) {
				return Config{}, fmt.Errorf("provider %q model %q token costs cannot be negative", provider.Name, model.Alias)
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
	return Config{Address: raw.Server.Address, Providers: raw.Providers, RoutingProfiles: profiles, PresetStore: presets, ChatStore: chats, PromptBatchStore: promptBatches, PromptTemplateStore: promptTemplates}, nil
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
