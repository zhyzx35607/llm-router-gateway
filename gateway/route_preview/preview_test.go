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
	if len(result.Fallback) != 1 || result.Fallback[0].Provider != "public" || result.Fallback[0].Model != "budget" {
		t.Fatalf("unexpected fallback path: %+v", result.Fallback)
	}
}
