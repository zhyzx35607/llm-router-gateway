// Package route_preview evaluates configured routing choices without sending
// requests to providers.
package route_preview

import (
	"fmt"
	"strings"

	routingpolicies "github.com/zhyzx35607/llm-router-gateway/gateway/routing_policies"
)

// Model is a configured public alias and the model name accepted upstream.
type Model struct {
	Alias         string
	UpstreamModel string
}

// Provider contains only the routing information needed for a preview.
type Provider struct {
	Name   string
	Models []Model
}

// Hop is one possible provider/model choice in the route path.
type Hop struct {
	Provider      string `json:"provider"`
	Model         string `json:"model"`
	UpstreamModel string `json:"upstream_model"`
}

// Result reports the selected route and the ordered provider fallback path.
type Result struct {
	RequestedModel string `json:"requested_model"`
	Profile        string `json:"profile,omitempty"`
	MatchedRule    string `json:"matched_rule"`
	Selected       Hop    `json:"selected"`
	Fallback       []Hop  `json:"fallback"`
}

// Evaluate applies the same profile selector used by the gateway, without
// making a provider request.
func Evaluate(profileName, requestedModel string, profiles []routingpolicies.Profile, providers []Provider) (Result, error) {
	requestedModel = strings.TrimSpace(requestedModel)
	profileName = strings.TrimSpace(profileName)
	if requestedModel == "" {
		return Result{}, fmt.Errorf("model must name a configured alias")
	}

	if profileName == "" {
		for _, provider := range providers {
			for _, model := range provider.Models {
				if model.Alias == requestedModel {
					return Result{
						RequestedModel: requestedModel,
						MatchedRule:    "direct model alias",
						Selected:       hop(provider, model),
						Fallback:       []Hop{},
					}, nil
				}
			}
		}
		return Result{}, fmt.Errorf("unknown model alias %q", requestedModel)
	}

	remaining := append([]Provider(nil), providers...)
	policyProviders := make([]routingpolicies.Provider, 0, len(remaining))
	for _, provider := range remaining {
		policyProvider := routingpolicies.Provider{Name: provider.Name, Models: make([]string, 0, len(provider.Models))}
		for _, model := range provider.Models {
			policyProvider.Models = append(policyProvider.Models, model.Alias)
		}
		policyProviders = append(policyProviders, policyProvider)
	}

	var path []Hop
	matchedRule := ""
	for len(remaining) > 0 {
		selected, err := routingpolicies.Select(profileName, requestedModel, profiles, policyProviders)
		if err != nil {
			if len(path) == 0 {
				return Result{}, err
			}
			break
		}
		providerIndex := -1
		for index, provider := range remaining {
			if provider.Name == selected.Provider.Name {
				providerIndex = index
				break
			}
		}
		if providerIndex < 0 {
			return Result{}, fmt.Errorf("routing profile %q selected an unknown provider", profileName)
		}
		provider := remaining[providerIndex]
		var selectedModel *Model
		for index := range provider.Models {
			if provider.Models[index].Alias == selected.Model {
				selectedModel = &provider.Models[index]
				break
			}
		}
		if selectedModel == nil {
			return Result{}, fmt.Errorf("routing profile %q selected an unknown model", profileName)
		}
		path = append(path, hop(provider, *selectedModel))
		matchedRule = selected.Profile
		remaining = append(remaining[:providerIndex], remaining[providerIndex+1:]...)
		policyProviders = append(policyProviders[:providerIndex], policyProviders[providerIndex+1:]...)
	}
	if len(path) == 0 {
		return Result{}, fmt.Errorf("routing profile %q has no available route", profileName)
	}
	return Result{
		RequestedModel: requestedModel,
		Profile:        matchedRule,
		MatchedRule:    matchedRule,
		Selected:       path[0],
		Fallback:       append([]Hop{}, path[1:]...),
	}, nil
}

func hop(provider Provider, model Model) Hop {
	return Hop{Provider: provider.Name, Model: model.Alias, UpstreamModel: model.UpstreamModel}
}
