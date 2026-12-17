package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	routingplayground "github.com/zhyzx35607/llm-router-gateway/gateway/routing_playground"
)

func TestRoutingRulesAPIManagesAndPersistsOrderedRules(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "routing-rules.json")
	store, err := routingplayground.Open(storePath)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(New(Config{
		Providers: []Provider{{
			Name: "test",
			Models: []ModelConfig{
				{Alias: "default", Model: "default-upstream"},
				{Alias: "code", Model: "code-upstream"},
				{Alias: "long", Model: "long-upstream"},
			},
		}},
		RoutingRuleStore: store,
	}))
	defer server.Close()

	call := func(method, path, body string) *http.Response {
		t.Helper()
		request, err := http.NewRequest(method, server.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		response, err := server.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		return response
	}
	decode := func(response *http.Response, target any, wantStatus int) {
		t.Helper()
		defer response.Body.Close()
		if response.StatusCode != wantStatus {
			t.Fatalf("response status = %d, want %d", response.StatusCode, wantStatus)
		}
		if target != nil {
			if err := json.NewDecoder(response.Body).Decode(target); err != nil {
				t.Fatal(err)
			}
		}
	}

	var first struct {
		Rule routingplayground.Rule `json:"rule"`
	}
	response := call(http.MethodPost, routingRulesAPIPath, `{"name":"编程任务","enabled":true,"match":{"task":"coding","context_min":100},"model":"code"}`)
	decode(response, &first, http.StatusCreated)
	if first.Rule.ID == "" || first.Rule.Model != "code" {
		t.Fatalf("created rule = %+v", first.Rule)
	}

	var second struct {
		Rule routingplayground.Rule `json:"rule"`
	}
	response = call(http.MethodPost, routingRulesAPIPath, `{"name":"长上下文","enabled":true,"match":{"model":"default","task":"coding","context_min":500,"context_max":1000},"model":"long"}`)
	decode(response, &second, http.StatusCreated)
	if second.Rule.ID == "" || second.Rule.ID == first.Rule.ID {
		t.Fatalf("second created rule = %+v", second.Rule)
	}

	var listing struct {
		Rules []routingplayground.Rule `json:"rules"`
	}
	response = call(http.MethodGet, routingRulesAPIPath, "")
	decode(response, &listing, http.StatusOK)
	if len(listing.Rules) != 2 || listing.Rules[0].ID != first.Rule.ID || listing.Rules[1].ID != second.Rule.ID {
		t.Fatalf("initial rule order = %+v", listing.Rules)
	}

	response = call(http.MethodPost, routingRulesAPIPath+"/"+second.Rule.ID+"/move", `{"direction":"up"}`)
	decode(response, &listing, http.StatusOK)
	if len(listing.Rules) != 2 || listing.Rules[0].ID != second.Rule.ID {
		t.Fatalf("moved rule order = %+v", listing.Rules)
	}

	type previewResult struct {
		Matched       bool            `json:"matched"`
		SelectedModel string          `json:"selected_model"`
		Rule          json.RawMessage `json:"rule"`
	}
	preview := func(contextLength int) previewResult {
		t.Helper()
		body, err := json.Marshal(map[string]any{"model": "default", "task_tag": "coding", "context_length": contextLength})
		if err != nil {
			t.Fatal(err)
		}
		var result previewResult
		response := call(http.MethodPost, routingRulesAPIPath+"/preview", string(body))
		decode(response, &result, http.StatusOK)
		return result
	}
	result := preview(700)
	if !result.Matched || result.SelectedModel != "long" {
		t.Fatalf("preview for reordered rule = %+v, want long", result)
	}
	var selectedRule struct {
		ID    string                     `json:"id"`
		Name  string                     `json:"name"`
		Model string                     `json:"model"`
		Match routingplayground.Criteria `json:"match"`
	}
	if err := json.Unmarshal(result.Rule, &selectedRule); err != nil {
		t.Fatalf("decode matched rule = %v", err)
	}
	minimum, maximum := 500, 1000
	wantMatch := routingplayground.Criteria{Model: "default", Task: "coding", ContextMin: &minimum, ContextMax: &maximum}
	if selectedRule.ID != second.Rule.ID || selectedRule.Name != second.Rule.Name || selectedRule.Model != "long" || !reflect.DeepEqual(selectedRule.Match, wantMatch) {
		t.Fatalf("matched rule = %+v, want full rule including match %+v", selectedRule, wantMatch)
	}

	response = call(http.MethodPost, routingRulesAPIPath+"/"+second.Rule.ID+"/enabled", `{"enabled":false}`)
	var updated struct {
		Rule routingplayground.Rule `json:"rule"`
	}
	decode(response, &updated, http.StatusOK)
	if updated.Rule.Enabled {
		t.Fatalf("disabled rule = %+v", updated.Rule)
	}
	if result := preview(700); !result.Matched || result.SelectedModel != "code" {
		t.Fatalf("preview after disabling first rule = %+v, want code", result)
	}
	if result := preview(50); result.Matched || result.SelectedModel != "" || len(result.Rule) != 0 {
		t.Fatalf("unmatched preview = %+v, want matched=false and no rule", result)
	}

	response = call(http.MethodPut, routingRulesAPIPath+"/"+first.Rule.ID, `{"name":"更新后的编程规则","enabled":true,"match":{"task":"coding"},"model":"long"}`)
	decode(response, &updated, http.StatusOK)
	if updated.Rule.ID != first.Rule.ID || updated.Rule.Name != "更新后的编程规则" || updated.Rule.Model != "long" {
		t.Fatalf("updated rule = %+v", updated.Rule)
	}

	response = call(http.MethodDelete, routingRulesAPIPath+"/"+second.Rule.ID, "")
	decode(response, nil, http.StatusNoContent)

	reopened, err := routingplayground.Open(storePath)
	if err != nil {
		t.Fatal(err)
	}
	server.Close()
	server = httptest.NewServer(New(Config{
		Providers: []Provider{{
			Name: "test",
			Models: []ModelConfig{
				{Alias: "default", Model: "default-upstream"},
				{Alias: "code", Model: "code-upstream"},
				{Alias: "long", Model: "long-upstream"},
			},
		}},
		RoutingRuleStore: reopened,
	}))
	defer server.Close()
	response = call(http.MethodGet, routingRulesAPIPath, "")
	decode(response, &listing, http.StatusOK)
	if len(listing.Rules) != 1 || listing.Rules[0].ID != first.Rule.ID || listing.Rules[0].Name != "更新后的编程规则" {
		t.Fatalf("persisted rules = %+v", listing.Rules)
	}
}
func TestRoutingRulesAPIRejectsUnconfiguredTargetModel(t *testing.T) {
	server := httptest.NewServer(New(Config{Providers: []Provider{{Name: "test"}}}))
	defer server.Close()
	response, err := http.Post(server.URL+routingRulesAPIPath, "application/json", strings.NewReader(`{"name":"无效目标","enabled":true,"model":"not-configured"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("create with unconfigured model status = %d, want %d", response.StatusCode, http.StatusBadRequest)
	}
}

func TestRoutingRulesPreviewUsesTaskHeaderAndEstimatedContext(t *testing.T) {
	rules := routingplayground.NewMemory()
	minimum := 11
	if _, err := rules.Create(routingplayground.Rule{
		Name:    "短消息规则",
		Enabled: true,
		Match: routingplayground.Criteria{
			Model:      "requested",
			Task:       "coding",
			ContextMin: &minimum,
		},
		Model: "routed",
	}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(New(Config{
		Providers: []Provider{{
			Name: "test",
			Models: []ModelConfig{
				{Alias: "requested"},
				{Alias: "routed"},
			},
		}},
		RoutingRuleStore: rules,
	}))
	defer server.Close()

	request, err := http.NewRequest(http.MethodPost, server.URL+routingRulesAPIPath+"/preview", strings.NewReader(`{"model":"requested","messages":[{"role":"user","content":"Hello there!"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Router-Task", "coding")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var result struct {
		Matched       bool   `json:"matched"`
		SelectedModel string `json:"selected_model"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || !result.Matched || result.SelectedModel != "routed" {
		t.Fatalf("preview status %d result %+v, want an estimated-context match selecting routed", response.StatusCode, result)
	}
}
