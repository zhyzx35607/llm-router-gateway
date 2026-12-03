package gateway

import (
	"fmt"
	"net/url"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Address   string
	Providers []Provider
}

type Provider struct {
	Name    string        `yaml:"name"`
	BaseURL string        `yaml:"base_url"`
	APIKey  string        `yaml:"api_key"`
	Models  []ModelConfig `yaml:"models"`
}

type ModelConfig struct {
	Alias string `yaml:"alias"`
	Model string `yaml:"model"`
}

type fileConfig struct {
	Server struct {
		Address string `yaml:"address"`
	} `yaml:"server"`
	Providers []Provider `yaml:"providers"`
}

type Model struct {
	Alias    string
	Model    string
	Provider Provider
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
	seenAliases := make(map[string]bool)
	for i := range raw.Providers {
		provider := &raw.Providers[i]
		provider.APIKey = os.ExpandEnv(provider.APIKey)
		if strings.TrimSpace(provider.Name) == "" {
			return Config{}, fmt.Errorf("provider %d must have a name", i+1)
		}
		parsedURL, err := url.Parse(provider.BaseURL)
		if err != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") || parsedURL.Host == "" || parsedURL.User != nil {
			return Config{}, fmt.Errorf("provider %q must have an HTTP(S) base_url without embedded credentials", provider.Name)
		}
		if len(provider.Models) == 0 {
			return Config{}, fmt.Errorf("provider %q must define at least one model", provider.Name)
		}
		for _, model := range provider.Models {
			if strings.TrimSpace(model.Alias) == "" || strings.TrimSpace(model.Model) == "" {
				return Config{}, fmt.Errorf("provider %q models require alias and model", provider.Name)
			}
			if seenAliases[model.Alias] {
				return Config{}, fmt.Errorf("model alias %q is configured more than once", model.Alias)
			}
			seenAliases[model.Alias] = true
		}
	}
	return Config{Address: raw.Server.Address, Providers: raw.Providers}, nil
}

func (c Config) Models() []Model {
	var models []Model
	for _, provider := range c.Providers {
		for _, model := range provider.Models {
			models = append(models, Model{Alias: model.Alias, Model: model.Model, Provider: provider})
		}
	}
	return models
}
