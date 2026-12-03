// Package routingpolicies loads routing profiles and selects an eligible
// provider/model pair for a request.
package routingpolicies

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Profile describes ordered model choices and routing hints for a class of requests.
type Profile struct {
	Name              string   `json:"name"`
	ModelPriorities   []string `json:"model_priorities"`
	BudgetHintUSD     float64  `json:"budget_hint_usd,omitempty"`
	LatencyPreference string   `json:"latency_preference,omitempty"`
	ExcludedProviders []string `json:"excluded_providers,omitempty"`
}

// Provider is a configured upstream and the model names it accepts.
type Provider struct {
	Name    string
	BaseURL string
	APIKey  string
	Models  []string
}

// Route is the provider and model chosen for a request.
type Route struct {
	Profile  string
	Provider Provider
	Model    string
}

type profileFile struct {
	Profiles []Profile `json:"profiles"`
}

// Load reads a JSON file with a top-level "profiles" array.
func Load(r io.Reader) ([]Profile, error) {
	decoder := json.NewDecoder(r)
	var file profileFile
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("decode routing profiles: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, errors.New("decode routing profiles: multiple JSON values")
		}
		return nil, fmt.Errorf("decode routing profiles: %w", err)
	}
	if len(file.Profiles) == 0 {
		return nil, errors.New("routing profiles must include at least one profile")
	}

	seen := make(map[string]struct{}, len(file.Profiles))
	for i := range file.Profiles {
		profile := &file.Profiles[i]
		profile.Name = strings.TrimSpace(profile.Name)
		if profile.Name == "" {
			return nil, fmt.Errorf("routing profile %d has no name", i+1)
		}
		key := strings.ToLower(profile.Name)
		if _, exists := seen[key]; exists {
			return nil, fmt.Errorf("duplicate routing profile %q", profile.Name)
		}
		seen[key] = struct{}{}
		for j := range profile.ModelPriorities {
			profile.ModelPriorities[j] = strings.TrimSpace(profile.ModelPriorities[j])
			if profile.ModelPriorities[j] == "" {
				return nil, fmt.Errorf("routing profile %q has an empty model priority", profile.Name)
			}
		}
	}
	return file.Profiles, nil
}

// Select chooses the first available model in the profile's priority list,
// checking providers in their configured order. If the profile has no model
// priorities, requestedModel is used as the sole candidate.
func Select(profileName, requestedModel string, profiles []Profile, providers []Provider) (Route, error) {
	var profile *Profile
	for i := range profiles {
		if strings.EqualFold(profiles[i].Name, profileName) {
			profile = &profiles[i]
			break
		}
	}
	if profile == nil {
		return Route{}, fmt.Errorf("routing profile %q not found", profileName)
	}

	models := profile.ModelPriorities
	if len(models) == 0 && strings.TrimSpace(requestedModel) != "" {
		models = []string{strings.TrimSpace(requestedModel)}
	}
	if len(models) == 0 {
		return Route{}, fmt.Errorf("routing profile %q has no model priorities and request has no model", profile.Name)
	}

	excluded := make(map[string]struct{}, len(profile.ExcludedProviders))
	for _, name := range profile.ExcludedProviders {
		excluded[strings.ToLower(strings.TrimSpace(name))] = struct{}{}
	}
	for _, model := range models {
		for _, provider := range providers {
			if _, skip := excluded[strings.ToLower(strings.TrimSpace(provider.Name))]; skip {
				continue
			}
			for _, availableModel := range provider.Models {
				if availableModel == model {
					return Route{Profile: profile.Name, Provider: provider, Model: model}, nil
				}
			}
		}
	}
	return Route{}, fmt.Errorf("routing profile %q has no available models after provider exclusions", profile.Name)
}
