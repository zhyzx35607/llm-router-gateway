package routingpolicies

import (
	"strings"
	"testing"
)

func TestSelectHonorsPriorityAndProviderExclusions(t *testing.T) {
	profiles := []Profile{{
		Name:              "cheap",
		ModelPriorities:   []string{"small", "large"},
		ExcludedProviders: []string{"private"},
	}}
	providers := []Provider{
		{Name: "private", Models: []string{"small"}},
		{Name: "public", Models: []string{"small", "large"}},
	}

	route, err := Select("cheap", "large", profiles, providers)
	if err != nil {
		t.Fatal(err)
	}
	if route.Model != "small" || route.Provider.Name != "public" {
		t.Fatalf("selected %s from %s, want small from public", route.Model, route.Provider.Name)
	}
}

func TestSelectUsesRequestedModelWhenProfileHasNoPriorities(t *testing.T) {
	profiles := []Profile{{Name: "default"}}
	providers := []Provider{{Name: "primary", Models: []string{"gpt-test"}}}

	route, err := Select("default", "gpt-test", profiles, providers)
	if err != nil {
		t.Fatal(err)
	}
	if route.Model != "gpt-test" || route.Provider.Name != "primary" {
		t.Fatalf("unexpected route %#v", route)
	}
}

func TestLoadProfilesJSON(t *testing.T) {
	profiles, err := Load(strings.NewReader(`{"profiles":[{"name":"fast","model_priorities":["quick"],"budget_hint_usd":0.1,"latency_preference":"low","excluded_providers":["slow"]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(profiles) != 1 || profiles[0].Name != "fast" || profiles[0].BudgetHintUSD != 0.1 || profiles[0].LatencyPreference != "low" {
		t.Fatalf("unexpected profiles %#v", profiles)
	}
}
