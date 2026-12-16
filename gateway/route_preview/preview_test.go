package route_preview

import (
	"testing"

	routingpolicies "github.com/zhyzx35607/llm-router-gateway/gateway/routing_policies"
)

func TestEvaluateReturnsSelectedRouteAndProviderFallback(t *testing.T) {
	profiles := []routingpolicies.Profile{{Name: "fast", ModelPriorities: []string{"rapid", "budget"}}}
	providers := []Provider{
		{Name: "public", Models: []Model{{Alias: "budget", UpstreamModel: "demo-budget-model"}}},
		{Name: "private", Models: []Model{{Alias: "rapid", UpstreamModel: "demo-fast-model"}}},
	}

	result, err := Evaluate("fast", "budget", profiles, providers)
	if err != nil {
		t.Fatal(err)
	}
	if result.MatchedRule != "fast" || result.Selected.Provider != "private" || result.Selected.Model != "rapid" {
		t.Fatalf("unexpected primary route: %+v", result)
	}
	if !result.Matched || result.Profile != "fast" || result.Reason == "" || result.UnmatchedReason != nil {
		t.Fatalf("unexpected match explanation: %+v", result)
	}
	if len(result.Fallback) != 1 || result.Fallback[0].Provider != "public" || result.Fallback[0].Model != "budget" {
		t.Fatalf("unexpected fallback path: %+v", result.Fallback)
	}
}

func TestExplainDirectAliasIncludesReason(t *testing.T) {
	providers := []Provider{{Name: "public", Models: []Model{{Alias: "budget", UpstreamModel: "demo-budget-model"}}}}

	result := Explain("", " budget ", nil, providers)
	if !result.Matched || result.RequestedModel != "budget" || result.MatchedRule != "direct model alias" {
		t.Fatalf("unexpected direct route explanation: %+v", result)
	}
	if result.Selected.Provider != "public" || result.Selected.Model != "budget" || result.Selected.UpstreamModel != "demo-budget-model" {
		t.Fatalf("unexpected selected route: %+v", result.Selected)
	}
	if result.Reason == "" || result.UnmatchedReason != nil || len(result.Fallback) != 0 {
		t.Fatalf("unexpected direct match details: %+v", result)
	}
}

func TestExplainReturnsStructuredUnmatchedReasons(t *testing.T) {
	profiles := []routingpolicies.Profile{{Name: "fast", ModelPriorities: []string{"rapid"}}}
	providers := []Provider{{Name: "private", Models: []Model{{Alias: "rapid", UpstreamModel: "demo-fast-model"}}}}
	noAvailableProviders := []Provider{{Name: "private"}}
	tests := []struct {
		name        string
		profile     string
		model       string
		profiles    []routingpolicies.Profile
		providers   []Provider
		wantCode    string
		wantMessage string
	}{
		{
			name:        "required model",
			profile:     "fast",
			profiles:    profiles,
			providers:   providers,
			wantCode:    "model_required",
			wantMessage: "请提供已配置的模型别名。",
		},
		{
			name:        "unknown model",
			model:       "missing",
			wantCode:    "unknown_model",
			wantMessage: `未找到模型别名 "missing"。`,
		},
		{
			name:        "unknown profile",
			profile:     "missing",
			model:       "rapid",
			wantCode:    "unknown_profile",
			wantMessage: `未找到路由策略 "missing"。`,
		},
		{
			name:        "no available route",
			profile:     "fast",
			model:       "budget",
			profiles:    profiles,
			providers:   noAvailableProviders,
			wantCode:    "no_available_route",
			wantMessage: `路由策略 "fast" 在排除指定服务商后没有可用模型。`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := Explain(test.profile, test.model, test.profiles, test.providers)
			if result.Matched || result.UnmatchedReason == nil {
				t.Fatalf("expected unmatched result, got %+v", result)
			}
			if result.UnmatchedReason.Code != test.wantCode || result.UnmatchedReason.Message != test.wantMessage {
				t.Fatalf("unmatched reason = %+v, want code %q and message %q", result.UnmatchedReason, test.wantCode, test.wantMessage)
			}
			if result.Fallback == nil || len(result.Fallback) != 0 {
				t.Fatalf("unmatched fallback = %#v, want empty list", result.Fallback)
			}
		})
	}
}

func TestEvaluatePreservesErrorForUnmatchedRoute(t *testing.T) {
	_, err := Evaluate("", "missing", nil, nil)
	if err == nil || err.Error() != `unknown model alias "missing"` {
		t.Fatalf("Evaluate error = %v, want unknown model error", err)
	}
}

func TestExplainReasonsAreInSimplifiedChinese(t *testing.T) {
	profiles := []routingpolicies.Profile{{Name: "fast", ModelPriorities: []string{"rapid"}}}
	providers := []Provider{{Name: "private", Models: []Model{{Alias: "rapid", UpstreamModel: "demo-fast-model"}}}}

	result := Explain("fast", "rapid", profiles, providers)
	if result.Reason != `路由策略 "fast" 选择了优先级第 1 位的模型 "rapid"。` {
		t.Fatalf("match reason = %q", result.Reason)
	}

	unmatched := Explain("", "missing", nil, providers)
	if unmatched.UnmatchedReason == nil || unmatched.UnmatchedReason.Message != `未找到模型别名 "missing"。` {
		t.Fatalf("unmatched reason = %+v", unmatched.UnmatchedReason)
	}
}
