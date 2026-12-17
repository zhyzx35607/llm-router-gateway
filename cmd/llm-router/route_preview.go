package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/zhyzx35607/llm-router-gateway/gateway/route_preview"
	routingpolicies "github.com/zhyzx35607/llm-router-gateway/gateway/routing_policies"
	"gopkg.in/yaml.v3"
)

type routePreviewConfig struct {
	RoutingProfiles string `yaml:"routing_profiles"`
	ModelFallbacks  string `yaml:"model_fallbacks"`
	Providers       []struct {
		Name   string `yaml:"name"`
		Models []struct {
			Alias          string   `yaml:"alias"`
			Model          string   `yaml:"model"`
			FallbackModels []string `yaml:"fallback_models"`
		} `yaml:"models"`
	} `yaml:"providers"`
}

type routePreviewFallbackFile struct {
	Models []routePreviewFallback `json:"models"`
}

type routePreviewFallback struct {
	Alias          string   `json:"alias"`
	Provider       string   `json:"provider"`
	FallbackModels []string `json:"fallback_models"`
}

type routeMatrixRequest struct {
	Model    string `json:"model"`
	Profile  string `json:"profile,omitempty"`
	Provider string `json:"provider,omitempty"`
}

func runRoutePreview(args []string, output io.Writer) error {
	flags := flag.NewFlagSet("route-preview", flag.ContinueOnError)
	flags.SetOutput(output)
	configPath := flags.String("config", "", "网关 YAML 配置文件")
	modelAlias := flags.String("model", "", "请求中的模型别名")
	inputFile := flags.String("input-file", "", "包含多条请求的 JSON 文件")
	profileName := flags.String("profile", "", "可选的路由策略名称")
	providerName := flags.String("provider", "", "可选的固定服务商名称")
	compareProfiles := flags.Bool("compare-profiles", false, "对比所有已配置路由策略（不使用 --profile 或 --provider）")
	flags.Usage = func() {
		fmt.Fprintln(output, "用法：llm-router route-preview --config 配置文件 (--model 模型别名 | --input-file 请求.json) [--profile 名称] [--provider 名称] [--compare-profiles]")
		fmt.Fprintln(output, "只读计算配置中的路由结果，不联系服务商；--input-file 可一次预览多条请求。")
		printFlagDefaults(flags)
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("route-preview 命令不接受位置参数")
	}
	if strings.TrimSpace(*configPath) == "" {
		return errors.New("route-preview 命令需要 --config 参数")
	}
	if strings.TrimSpace(*inputFile) == "" && strings.TrimSpace(*modelAlias) == "" {
		return errors.New("route-preview 命令需要 --model 或 --input-file 参数")
	}
	if strings.TrimSpace(*inputFile) != "" && strings.TrimSpace(*modelAlias) != "" {
		return errors.New("--model 与 --input-file 不能同时使用")
	}

	config, err := readRoutePreviewConfig(*configPath)
	if err != nil {
		return err
	}
	profiles, err := readRoutePreviewProfiles(*configPath, config.RoutingProfiles)
	if err != nil {
		return err
	}
	providers, err := buildRoutePreviewProviders(config)
	if err != nil {
		return err
	}

	if *compareProfiles {
		var requests []routeMatrixRequest
		if strings.TrimSpace(*inputFile) != "" {
			requests, err = readRouteMatrixRequests(*inputFile)
			if err != nil {
				return err
			}
		} else {
			requests = []routeMatrixRequest{{Model: *modelAlias}}
		}
		if len(profiles) == 0 {
			return writeRouteProfileComparisonWithoutProfiles(output, len(requests))
		}
		fallbacks, err := readRoutePreviewFallbacks(*configPath, config.ModelFallbacks, config)
		if err != nil {
			return err
		}
		return writeRouteProfileComparison(output, requests, profiles, providers, fallbacks)
	}

	if strings.TrimSpace(*inputFile) != "" {
		requests, err := readRouteMatrixRequests(*inputFile)
		if err != nil {
			return err
		}
		var fallbacks map[string][]string
		if routeMatrixHasUnpinnedRequest(requests, *providerName) {
			fallbacks, err = readRoutePreviewFallbacks(*configPath, config.ModelFallbacks, config)
			if err != nil {
				return err
			}
		}
		return writeRouteMatrixPreview(output, requests, *profileName, *providerName, profiles, providers, fallbacks)
	}

	result, err := evaluateRoutePreviewRequest(*modelAlias, *profileName, *providerName, profiles, providers)
	if err != nil {
		return err
	}
	if !result.Matched {
		return writeRoutePreviewUnmatched(output, result)
	}
	if strings.TrimSpace(*providerName) == "" {
		fallbacks, err := readRoutePreviewFallbacks(*configPath, config.ModelFallbacks, config)
		if err != nil {
			return err
		}
		configured := fallbacks[routePreviewKey(result.Selected.Provider, result.Selected.Model)]
		result.Fallback = mergeRoutePreviewFallbacks(result.Selected, configured, result.Fallback, providers)
	}

	return writeRoutePreview(output, result, profiles, *providerName)
}

func readRouteMatrixRequests(path string) ([]routeMatrixRequest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取批量请求文件：%w", err)
	}
	var requests []routeMatrixRequest
	if err := json.Unmarshal(data, &requests); err != nil {
		return nil, fmt.Errorf("解析批量请求 JSON：%w", err)
	}
	if len(requests) == 0 {
		return nil, errors.New("批量请求文件至少需要一条请求")
	}
	for index, request := range requests {
		if strings.TrimSpace(request.Model) == "" {
			return nil, fmt.Errorf("批量请求第 %d 项必须包含非空 model", index+1)
		}
	}
	return requests, nil
}

func evaluateRoutePreviewRequest(modelAlias, profileName, providerName string, profiles []routingpolicies.Profile, providers []route_preview.Provider) (route_preview.Result, error) {
	if strings.TrimSpace(providerName) != "" {
		selected, err := pinnedRoutePreviewHop(providers, providerName, modelAlias)
		if err != nil {
			code := "provider_not_found"
			for _, provider := range providers {
				if provider.Name == strings.TrimSpace(providerName) {
					code = "model_not_configured"
					break
				}
			}
			return route_preview.Result{
				RequestedModel: strings.TrimSpace(modelAlias),
				Matched:        false,
				Fallback:       []route_preview.Hop{},
				UnmatchedReason: &route_preview.UnmatchedReason{
					Code:    code,
					Message: err.Error(),
				},
			}, nil
		}
		return route_preview.Result{
			RequestedModel: strings.TrimSpace(modelAlias),
			Matched:        true,
			MatchedRule:    "direct model alias",
			Selected:       selected,
			Fallback:       []route_preview.Hop{},
		}, nil
	}
	return route_preview.Explain(profileName, modelAlias, profiles, providers), nil
}

func routeMatrixHasUnpinnedRequest(requests []routeMatrixRequest, defaultProvider string) bool {
	if strings.TrimSpace(defaultProvider) == "" {
		for _, request := range requests {
			if strings.TrimSpace(request.Provider) == "" {
				return true
			}
		}
	}
	return false
}

func writeRouteMatrixPreview(output io.Writer, requests []routeMatrixRequest, defaultProfile, defaultProvider string, profiles []routingpolicies.Profile, providers []route_preview.Provider, fallbacks map[string][]string) error {
	fmt.Fprintf(output, "批量路由预览：共 %d 条请求（只读，不调用上游）\n", len(requests))
	for index, request := range requests {
		profile := request.Profile
		if strings.TrimSpace(profile) == "" {
			profile = defaultProfile
		}
		provider := request.Provider
		if strings.TrimSpace(provider) == "" {
			provider = defaultProvider
		}
		result, err := evaluateRoutePreviewRequest(request.Model, profile, provider, profiles, providers)
		if err != nil {
			fmt.Fprintf(output, "[%d] 模型 %q：未匹配（%s）\n", index+1, request.Model, err)
			continue
		}
		if !result.Matched {
			reason := result.UnmatchedReason
			if reason == nil {
				fmt.Fprintf(output, "[%d] 模型 %q：未匹配\n", index+1, request.Model)
			} else {
				fmt.Fprintf(output, "[%d] 模型 %q：未匹配（[%s] %s）\n", index+1, request.Model, reason.Code, reason.Message)
			}
			continue
		}
		if strings.TrimSpace(provider) == "" {
			configured := fallbacks[routePreviewKey(result.Selected.Provider, result.Selected.Model)]
			result.Fallback = mergeRoutePreviewFallbacks(result.Selected, configured, result.Fallback, providers)
		}
		fmt.Fprintf(output, "[%d] 模型 %q：命中服务商 %q，模型 %q（上游模型 %q）\n", index+1, request.Model, result.Selected.Provider, result.Selected.Model, result.Selected.UpstreamModel)
		if result.Profile != "" {
			fmt.Fprintf(output, "路由策略：%s\n", result.Profile)
		}
		writeRoutePreviewExplanation(output, result, profiles, provider)
	}
	return nil
}

func writeRouteProfileComparisonWithoutProfiles(output io.Writer, requestCount int) error {
	fmt.Fprintf(output, "策略对比：共 %d 条请求；未配置路由策略，无法进行策略对比（只读，不调用上游）。\n", requestCount)
	return nil
}

func writeRouteProfileComparison(output io.Writer, requests []routeMatrixRequest, profiles []routingpolicies.Profile, providers []route_preview.Provider, fallbacks map[string][]string) error {
	fmt.Fprintf(output, "策略对比：共 %d 条请求，对比 %d 个路由策略（只读，不调用上游）\n", len(requests), len(profiles))
	for index, request := range requests {
		if len(requests) == 1 {
			fmt.Fprintf(output, "模型 %q：\n", request.Model)
		} else {
			fmt.Fprintf(output, "[%d] 模型 %q：\n", index+1, request.Model)
		}
		for _, profile := range profiles {
			result := route_preview.Explain(profile.Name, request.Model, profiles, providers)
			if !result.Matched {
				if result.UnmatchedReason == nil {
					fmt.Fprintf(output, "  策略 %q：未匹配\n", profile.Name)
				} else {
					fmt.Fprintf(output, "  策略 %q：未匹配（[%s] %s）\n", profile.Name, result.UnmatchedReason.Code, result.UnmatchedReason.Message)
				}
				continue
			}
			configured := fallbacks[routePreviewKey(result.Selected.Provider, result.Selected.Model)]
			result.Fallback = mergeRoutePreviewFallbacks(result.Selected, configured, result.Fallback, providers)
			fmt.Fprintf(output, "  策略 %q：选中 %s/%s（上游模型 %s）；备用顺序：", profile.Name, result.Selected.Provider, result.Selected.Model, result.Selected.UpstreamModel)
			if len(result.Fallback) == 0 {
				fmt.Fprintln(output, "无")
				continue
			}
			for fallbackIndex, hop := range result.Fallback {
				if fallbackIndex > 0 {
					fmt.Fprint(output, " -> ")
				}
				fmt.Fprintf(output, "%s/%s（上游模型 %s）", hop.Provider, hop.Model, hop.UpstreamModel)
			}
			fmt.Fprintln(output)
		}
	}
	return nil
}

func readRoutePreviewConfig(path string) (routePreviewConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return routePreviewConfig{}, fmt.Errorf("读取配置文件：%w", err)
	}
	var config routePreviewConfig
	if err := yaml.Unmarshal(data, &config); err != nil {
		return routePreviewConfig{}, fmt.Errorf("解析配置文件：%w", err)
	}
	if len(config.Providers) == 0 {
		return routePreviewConfig{}, errors.New("配置文件未定义服务商")
	}
	return config, nil
}

func readRoutePreviewProfiles(configPath, profilesPath string) ([]routingpolicies.Profile, error) {
	if strings.TrimSpace(profilesPath) == "" {
		return nil, nil
	}
	resolved := resolveRoutePreviewPath(configPath, profilesPath)
	file, err := os.Open(resolved)
	if err != nil {
		return nil, fmt.Errorf("读取路由策略：%w", err)
	}
	profiles, readErr := routingpolicies.Load(file)
	closeErr := file.Close()
	if readErr != nil {
		return nil, readErr
	}
	if closeErr != nil {
		return nil, fmt.Errorf("关闭路由策略文件：%w", closeErr)
	}
	return profiles, nil
}

func buildRoutePreviewProviders(config routePreviewConfig) ([]route_preview.Provider, error) {
	providers := make([]route_preview.Provider, 0, len(config.Providers))
	seenProviders := make(map[string]bool, len(config.Providers))
	for providerIndex, configured := range config.Providers {
		name := strings.TrimSpace(configured.Name)
		if name == "" || name != configured.Name {
			return nil, fmt.Errorf("第 %d 个服务商必须配置无首尾空格的名称", providerIndex+1)
		}
		providerKey := strings.ToLower(name)
		if seenProviders[providerKey] {
			return nil, fmt.Errorf("服务商 %q 重复配置", name)
		}
		seenProviders[providerKey] = true
		if len(configured.Models) == 0 {
			return nil, fmt.Errorf("服务商 %q 未配置模型", name)
		}
		provider := route_preview.Provider{Name: name, Models: make([]route_preview.Model, 0, len(configured.Models))}
		seenAliases := make(map[string]bool, len(configured.Models))
		for _, model := range configured.Models {
			alias := strings.TrimSpace(model.Alias)
			upstream := strings.TrimSpace(model.Model)
			if alias == "" || alias != model.Alias || upstream == "" {
				return nil, fmt.Errorf("服务商 %q 的模型必须配置无首尾空格的 alias 和 model", name)
			}
			aliasKey := strings.ToLower(alias)
			if seenAliases[aliasKey] {
				return nil, fmt.Errorf("服务商 %q 重复配置模型别名 %q", name, alias)
			}
			seenAliases[aliasKey] = true
			provider.Models = append(provider.Models, route_preview.Model{Alias: alias, UpstreamModel: model.Model})
		}
		providers = append(providers, provider)
	}
	return providers, nil
}

func pinnedRoutePreviewHop(providers []route_preview.Provider, providerName, modelAlias string) (route_preview.Hop, error) {
	providerName = strings.TrimSpace(providerName)
	modelAlias = strings.TrimSpace(modelAlias)
	for _, provider := range providers {
		if provider.Name != providerName {
			continue
		}
		for _, model := range provider.Models {
			if model.Alias == modelAlias {
				return route_preview.Hop{Provider: provider.Name, Model: model.Alias, UpstreamModel: model.UpstreamModel}, nil
			}
		}
		return route_preview.Hop{}, fmt.Errorf("服务商 %q 未配置模型别名 %q", providerName, modelAlias)
	}
	return route_preview.Hop{}, fmt.Errorf("配置中不存在服务商 %q", providerName)
}

func readRoutePreviewFallbacks(configPath, configuredPath string, config routePreviewConfig) (map[string][]string, error) {
	fallbacks := make(map[string][]string)
	aliasProviders := make(map[string][]string)
	for _, provider := range config.Providers {
		for _, model := range provider.Models {
			key := routePreviewKey(provider.Name, model.Alias)
			fallbacks[key] = append([]string(nil), model.FallbackModels...)
			aliasKey := strings.ToLower(strings.TrimSpace(model.Alias))
			aliasProviders[aliasKey] = append(aliasProviders[aliasKey], provider.Name)
		}
	}

	fallbackPath := configuredPath
	if strings.TrimSpace(fallbackPath) == "" {
		fallbackPath = "model-fallbacks.json"
	}
	data, err := os.ReadFile(resolveRoutePreviewPath(configPath, fallbackPath))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("读取模型备用配置：%w", err)
	}
	if err == nil {
		var file routePreviewFallbackFile
		if err := json.Unmarshal(data, &file); err != nil {
			return nil, fmt.Errorf("解析模型备用配置：%w", err)
		}
		for _, override := range file.Models {
			key := routePreviewKey(override.Provider, override.Alias)
			if _, exists := fallbacks[key]; !exists {
				return nil, fmt.Errorf("备用配置引用了未配置的模型 %q/%q", override.Provider, override.Alias)
			}
			fallbacks[key] = append([]string(nil), override.FallbackModels...)
		}
	}

	for key, aliases := range fallbacks {
		seen := make(map[string]bool, len(aliases))
		for _, alias := range aliases {
			trimmed := strings.TrimSpace(alias)
			aliasKey := strings.ToLower(trimmed)
			if trimmed == "" || seen[aliasKey] {
				return nil, fmt.Errorf("模型 %q 配置了空或重复的备用别名 %q", key, alias)
			}
			seen[aliasKey] = true
			providers := aliasProviders[aliasKey]
			if len(providers) == 0 {
				return nil, fmt.Errorf("备用模型别名 %q 未配置", alias)
			}
			if len(providers) > 1 {
				return nil, fmt.Errorf("备用模型别名 %q 在多个服务商中重复，无法确定路由", alias)
			}
			parts := strings.SplitN(key, "\x00", 2)
			if len(parts) == 2 && providers[0] == parts[0] && aliasKey == parts[1] {
				return nil, fmt.Errorf("模型 %q 不能备用到自身", alias)
			}
		}
	}
	return fallbacks, nil
}

func mergeRoutePreviewFallbacks(selected route_preview.Hop, configuredAliases []string, policyFallbacks []route_preview.Hop, providers []route_preview.Provider) []route_preview.Hop {
	fallbacks := make([]route_preview.Hop, 0, len(configuredAliases)+len(policyFallbacks))
	seen := map[string]bool{routePreviewKey(selected.Provider, selected.Model): true}
	for _, alias := range configuredAliases {
		for _, provider := range providers {
			for _, model := range provider.Models {
				if strings.EqualFold(model.Alias, alias) {
					key := routePreviewKey(provider.Name, model.Alias)
					if !seen[key] {
						seen[key] = true
						fallbacks = append(fallbacks, route_preview.Hop{Provider: provider.Name, Model: model.Alias, UpstreamModel: model.UpstreamModel})
					}
				}
			}
		}
	}
	for _, hop := range policyFallbacks {
		key := routePreviewKey(hop.Provider, hop.Model)
		if !seen[key] {
			seen[key] = true
			fallbacks = append(fallbacks, hop)
		}
	}
	return fallbacks
}

func writeRoutePreview(output io.Writer, result route_preview.Result, profiles []routingpolicies.Profile, providerPin string) error {
	fmt.Fprintln(output, "只读预览：不会向上游发送请求。")
	fmt.Fprintf(output, "请求模型：%s\n", result.RequestedModel)
	if result.Profile != "" {
		fmt.Fprintf(output, "路由策略：%s\n", result.Profile)
	}
	writeRoutePreviewExplanation(output, result, profiles, providerPin)
	return nil
}

func writeRoutePreviewUnmatched(output io.Writer, result route_preview.Result) error {
	fmt.Fprintln(output, "只读预览：不会向上游发送请求。")
	fmt.Fprintf(output, "请求模型：%s\n", result.RequestedModel)
	if result.Profile != "" {
		fmt.Fprintf(output, "路由策略：%s\n", result.Profile)
	}
	fmt.Fprintln(output, "匹配状态：未匹配")
	if result.UnmatchedReason != nil {
		fmt.Fprintf(output, "未匹配原因：[%s] %s\n", result.UnmatchedReason.Code, result.UnmatchedReason.Message)
	}
	return nil
}

func writeRoutePreviewExplanation(output io.Writer, result route_preview.Result, profiles []routingpolicies.Profile, providerPin string) {
	fmt.Fprintf(output, "匹配规则：%s\n", routePreviewMatchedRule(result.MatchedRule))
	fmt.Fprintf(output, "选中路由：服务商 %s，模型 %s（上游模型 %s）\n", result.Selected.Provider, result.Selected.Model, result.Selected.UpstreamModel)
	fmt.Fprintln(output, "候选路由（按尝试顺序）：")
	fmt.Fprintf(output, "  1. 【选中】服务商 %s，模型 %s（上游模型 %s）\n", result.Selected.Provider, result.Selected.Model, result.Selected.UpstreamModel)
	for index, hop := range result.Fallback {
		fmt.Fprintf(output, "  %d. 备用：服务商 %s，模型 %s（上游模型 %s）\n", index+2, hop.Provider, hop.Model, hop.UpstreamModel)
	}
	fmt.Fprintf(output, "选择原因：%s\n", routePreviewReason(result, profiles, providerPin))
}

func routePreviewMatchedRule(rule string) string {
	if rule == "direct model alias" {
		return "直接匹配模型别名"
	}
	return fmt.Sprintf("路由策略 %q", rule)
}

func routePreviewReason(result route_preview.Result, profiles []routingpolicies.Profile, providerPin string) string {
	if strings.TrimSpace(providerPin) != "" {
		return fmt.Sprintf("按 --provider 固定到服务商 %q，并验证该服务商配置了请求模型别名。", result.Selected.Provider)
	}
	if strings.TrimSpace(result.Reason) != "" {
		return result.Reason
	}
	if result.Profile == "" {
		return fmt.Sprintf("未指定路由策略；请求模型别名由配置中的服务商 %q 直接匹配。", result.Selected.Provider)
	}
	for _, profile := range profiles {
		if !strings.EqualFold(profile.Name, result.Profile) {
			continue
		}
		for index, alias := range profile.ModelPriorities {
			if alias == result.Selected.Model {
				return fmt.Sprintf("命中路由策略 %q；选中模型 %q 位于优先级第 %d 位。", profile.Name, result.Selected.Model, index+1)
			}
		}
		if len(profile.ModelPriorities) == 0 {
			return fmt.Sprintf("命中路由策略 %q；策略未设置模型优先级，因此使用请求别名匹配可用服务商。", profile.Name)
		}
	}
	return fmt.Sprintf("命中路由策略 %q，并选择了首个可用路由。", result.Profile)
}

func resolveRoutePreviewPath(configPath, configuredPath string) string {
	if filepath.IsAbs(configuredPath) {
		return configuredPath
	}
	return filepath.Join(filepath.Dir(configPath), configuredPath)
}

func routePreviewKey(provider, alias string) string {
	return strings.ToLower(strings.TrimSpace(provider)) + "\x00" + strings.ToLower(strings.TrimSpace(alias))
}
