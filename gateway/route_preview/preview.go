// Package route_preview evaluates configured routing choices without sending
// requests to providers.
package route_preview

import (
	"errors"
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

// UnmatchedReason describes why a request did not match a configured route.
type UnmatchedReason struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Result reports the selected route and the ordered provider fallback path.
// An unmatched result includes a structured UnmatchedReason and an empty
// fallback list.
type Result struct {
	RequestedModel  string           `json:"requested_model"`
	Profile         string           `json:"profile,omitempty"`
	Matched         bool             `json:"matched"`
	MatchedRule     string           `json:"matched_rule,omitempty"`
	Reason          string           `json:"reason,omitempty"`
	Selected        Hop              `json:"selected,omitempty"`
	Fallback        []Hop            `json:"fallback"`
	UnmatchedReason *UnmatchedReason `json:"unmatched_reason,omitempty"`
}

// Explain applies the same profile selector used by the gateway and reports
// expected no-match outcomes as structured data. It does not make a provider
// request.
func Explain(profileName, requestedModel string, profiles []routingpolicies.Profile, providers []Provider) Result {
	requestedModel = strings.TrimSpace(requestedModel)
	profileName = strings.TrimSpace(profileName)
	result := Result{
		RequestedModel: requestedModel,
		Profile:        profileName,
		Fallback:       []Hop{},
	}
	if requestedModel == "" {
		return unmatched(result, "model_required", "请提供已配置的模型别名。")
	}

	if profileName == "" {
		for _, provider := range providers {
			for _, model := range provider.Models {
				if model.Alias == requestedModel {
					result.Matched = true
					result.MatchedRule = "direct model alias"
					result.Reason = fmt.Sprintf("请求模型别名 %q 直接匹配到服务商 %q。", requestedModel, provider.Name)
					result.Selected = hop(provider, model)
					return result
				}
			}
		}
		return unmatched(result, "unknown_model", fmt.Sprintf("未找到模型别名 %q。", requestedModel))
	}

	remaining := append([]Provider(nil), providers...)
	var profile *routingpolicies.Profile
	for index := range profiles {
		if strings.EqualFold(profiles[index].Name, profileName) {
			profile = &profiles[index]
			break
		}
	}
	if profile == nil {
		return unmatched(result, "unknown_profile", fmt.Sprintf("未找到路由策略 %q。", profileName))
	}
	result.Profile = profile.Name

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
				return unmatched(result, "no_available_route", fmt.Sprintf("路由策略 %q 在排除指定服务商后没有可用模型。", profile.Name))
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
			return unmatched(result, "invalid_route", fmt.Sprintf("路由策略 %q 选择了未知服务商。", profileName))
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
			return unmatched(result, "invalid_route", fmt.Sprintf("路由策略 %q 选择了未知模型。", profileName))
		}
		path = append(path, hop(provider, *selectedModel))
		matchedRule = selected.Profile
		remaining = append(remaining[:providerIndex], remaining[providerIndex+1:]...)
		policyProviders = append(policyProviders[:providerIndex], policyProviders[providerIndex+1:]...)
	}
	if len(path) == 0 {
		return unmatched(result, "no_available_route", fmt.Sprintf("路由策略 %q 没有可用路由。", profileName))
	}
	result.Profile = matchedRule
	result.Matched = true
	result.MatchedRule = matchedRule
	result.Reason = profileReason(profile, requestedModel, path[0])
	result.Selected = path[0]
	result.Fallback = append([]Hop{}, path[1:]...)
	return result
}

func profileReason(profile *routingpolicies.Profile, requestedModel string, selected Hop) string {
	if len(profile.ModelPriorities) == 0 {
		return fmt.Sprintf("路由策略 %q 未配置模型优先级，因此使用请求别名 %q。", profile.Name, requestedModel)
	}
	for index, alias := range profile.ModelPriorities {
		if alias == selected.Model {
			return fmt.Sprintf("路由策略 %q 选择了优先级第 %d 位的模型 %q。", profile.Name, index+1, selected.Model)
		}
	}
	return fmt.Sprintf("路由策略 %q 选择了第一个可用路由。", profile.Name)
}

// Evaluate applies a route preview and returns an error when no route matches.
// Call Explain when the caller needs the structured unmatched reason.
func Evaluate(profileName, requestedModel string, profiles []routingpolicies.Profile, providers []Provider) (Result, error) {
	result := Explain(profileName, requestedModel, profiles, providers)
	if result.UnmatchedReason != nil {
		return Result{}, errors.New(legacyErrorMessage(result, profileName))
	}
	return result, nil
}

func legacyErrorMessage(result Result, requestedProfile string) string {
	switch result.UnmatchedReason.Code {
	case "model_required":
		return "model must name a configured alias"
	case "unknown_model":
		return fmt.Sprintf("unknown model alias %q", result.RequestedModel)
	case "unknown_profile":
		return fmt.Sprintf("routing profile %q not found", strings.TrimSpace(requestedProfile))
	case "no_available_route":
		if result.Profile == "" {
			return result.UnmatchedReason.Message
		}
		return fmt.Sprintf("routing profile %q has no available models after provider exclusions", result.Profile)
	case "invalid_route":
		if strings.Contains(result.UnmatchedReason.Message, "服务商") {
			return fmt.Sprintf("routing profile %q selected an unknown provider", strings.TrimSpace(requestedProfile))
		}
		return fmt.Sprintf("routing profile %q selected an unknown model", strings.TrimSpace(requestedProfile))
	default:
		return result.UnmatchedReason.Message
	}
}

func unmatched(result Result, code, message string) Result {
	result.Matched = false
	result.UnmatchedReason = &UnmatchedReason{Code: code, Message: message}
	return result
}

func hop(provider Provider, model Model) Hop {
	return Hop{Provider: provider.Name, Model: model.Alias, UpstreamModel: model.UpstreamModel}
}
