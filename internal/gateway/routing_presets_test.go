package gateway

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	routingpolicies "github.com/zhyzx35607/llm-router-gateway/gateway/routing_policies"
	routingpresets "github.com/zhyzx35607/llm-router-gateway/gateway/routing_presets"
)

func TestActiveRoutingPresetChangesRealChatModel(t *testing.T) {
	var upstreamModels []string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Model string `json:"model"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Errorf("decode upstream request: %v", err)
		}
		upstreamModels = append(upstreamModels, input.Model)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"model":%q,"choices":[{"message":{"content":"ok"}}]}`, input.Model)
	}))
	defer upstream.Close()

	config := Config{
		Providers: []Provider{{
			Name:    "test-upstream",
			BaseURL: upstream.URL + "/v1",
			Models: []ModelConfig{
				{Alias: "fast", Model: "fast-upstream"},
				{Alias: "reasoning", Model: "reasoning-upstream"},
			},
		}},
		RoutingProfiles:    []routingpolicies.Profile{{Name: "prefer-reasoning", ModelPriorities: []string{"reasoning", "fast"}}},
		RoutingPresetStore: routingpresets.NewMemory(),
	}
	server := httptest.NewServer(New(config))
	defer server.Close()

	create := func(name, model string) {
		t.Helper()
		body := fmt.Sprintf(`{"name":%q,"model":%q,"provider":"test-upstream","router_profile":"prefer-reasoning"}`, name, model)
		response, err := http.Post(server.URL+"/dashboard/api/routing-presets", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusCreated {
			responseBody, _ := io.ReadAll(response.Body)
			t.Fatalf("create routing preset %q returned %d: %s", name, response.StatusCode, responseBody)
		}
	}
	create("quick", "fast")
	create("deep", "reasoning")

	activate := func(name string) {
		t.Helper()
		request, err := http.NewRequest(http.MethodPost, server.URL+"/dashboard/api/routing-presets/"+name+"/activate", nil)
		if err != nil {
			t.Fatal(err)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			responseBody, _ := io.ReadAll(response.Body)
			t.Fatalf("activate routing preset %q returned %d: %s", name, response.StatusCode, responseBody)
		}
	}
	request := func(wantAlias, wantModel string) {
		t.Helper()
		response, err := http.Post(server.URL+"/v1/chat/completions", "application/json", strings.NewReader(`{"model":"auto","messages":[{"role":"user","content":"hello"}]}`))
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			responseBody, _ := io.ReadAll(response.Body)
			t.Fatalf("chat completion returned %d: %s", response.StatusCode, responseBody)
		}
		var result struct {
			Model string `json:"model"`
		}
		if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
			t.Fatal(err)
		}
		if result.Model != wantModel {
			t.Fatalf("response model = %q, want %q", result.Model, wantModel)
		}
		if got := response.Header.Get("X-LLM-Router-Model"); got != wantAlias {
			t.Fatalf("routed model header = %q, want alias %q", got, wantAlias)
		}
	}

	activate("quick")
	request("fast", "fast-upstream")
	activate("deep")
	request("reasoning", "reasoning-upstream")

	if len(upstreamModels) != 2 || upstreamModels[0] != "fast-upstream" || upstreamModels[1] != "reasoning-upstream" {
		t.Fatalf("upstream models = %v, want [fast-upstream reasoning-upstream]", upstreamModels)
	}
	response, err := http.Get(server.URL + "/api/requests?range=all")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var history struct {
		Requests []RequestRecord `json:"requests"`
	}
	if err := json.NewDecoder(response.Body).Decode(&history); err != nil {
		t.Fatal(err)
	}
	if len(history.Requests) != 2 || history.Requests[0].UpstreamModel != "reasoning-upstream" || history.Requests[1].UpstreamModel != "fast-upstream" {
		t.Fatalf("request history upstream models = %+v", history.Requests)
	}
}
