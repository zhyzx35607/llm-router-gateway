package gateway

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestModelCompareUsesExactConfiguredModelAndRecordsSafeFailures(t *testing.T) {
	const firstKey = "first-comparison-secret"
	const secondKey = "second-comparison-secret"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Model     string `json:"model"`
			Stream    bool   `json:"stream"`
			MaxTokens int    `json:"max_tokens"`
			Messages  []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Errorf("decode provider request: %v", err)
			return
		}
		wantKey := firstKey
		if input.Model == "second-upstream" {
			wantKey = secondKey
		}
		if r.Header.Get("Authorization") != "Bearer "+wantKey {
			t.Errorf("model %q authorization = %q", input.Model, r.Header.Get("Authorization"))
		}
		if input.Model == "first-upstream" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = fmt.Fprint(w, "provider echoed "+firstKey)
			return
		}
		if input.Model != "second-upstream" || input.Stream || input.MaxTokens != 73 || len(input.Messages) != 2 ||
			input.Messages[0].Role != "system" || input.Messages[0].Content != "Be concise" ||
			input.Messages[1].Role != "user" || input.Messages[1].Content != "hello" {
			t.Errorf("comparison provider request = %+v", input)
		}
		writeTestCompletion(w, "comparison answer")
	}))
	defer upstream.Close()

	config := testConfig(upstream.URL, firstKey)
	config.Providers[0].Models[0] = ModelConfig{Alias: "shared", Model: "first-upstream"}
	config.Providers = append(config.Providers, Provider{
		Name: "other provider", BaseURL: upstream.URL + "/v1", APIKey: secondKey,
		Models: []ModelConfig{{Alias: "shared", Model: "second-upstream", InputCostPer1KTokens: costRate(0.1), OutputCostPer1KTokens: costRate(0.2)}},
	})
	gateway := New(config)
	server := httptest.NewServer(gateway)
	defer server.Close()

	modelsResponse, err := http.Get(server.URL + "/dashboard/api/model-compare/models")
	if err != nil {
		t.Fatal(err)
	}
	var modelList struct {
		Models []modelCompareOption `json:"models"`
	}
	if err := json.NewDecoder(modelsResponse.Body).Decode(&modelList); err != nil {
		t.Fatal(err)
	}
	modelsResponse.Body.Close()
	if modelsResponse.StatusCode != http.StatusOK || len(modelList.Models) != 2 {
		t.Fatalf("comparison models = %d (%d)", len(modelList.Models), modelsResponse.StatusCode)
	}
	firstID, secondID := modelCompareID(gateway.modelList[0]), modelCompareID(gateway.modelList[1])
	if firstID == secondID || modelList.Models[0].ID != firstID || modelList.Models[1].ID != secondID ||
		modelList.Models[1].Name != "shared" || modelList.Models[1].Provider != "other provider" || modelList.Models[1].UpstreamModel != "second-upstream" {
		t.Fatalf("comparison model options = %+v", modelList.Models)
	}

	request := func(modelID, prompt string, maxOutputTokens int, project string) (*http.Response, modelCompareResult) {
		t.Helper()
		body := fmt.Sprintf(`{"model_id":%q,"prompt":%q,"system_prompt":"Be concise","max_output_tokens":%d}`, modelID, prompt, maxOutputTokens)
		req, err := http.NewRequest(http.MethodPost, server.URL+"/dashboard/api/model-compare/run", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if project != "" {
			req.Header.Set("X-Project", project)
		}
		response, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var result modelCompareResult
		if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
			response.Body.Close()
			t.Fatal(err)
		}
		response.Body.Close()
		return response, result
	}
	successResponse, success := request(secondID, "hello", 73, "模型对比")
	if successResponse.StatusCode != http.StatusOK || success.ModelID != secondID || success.Provider != "other provider" ||
		success.UpstreamModel != "second-upstream" || success.Response != "comparison answer" || success.Error != "" {
		t.Fatalf("comparison result = %+v (HTTP %d)", success, successResponse.StatusCode)
	}
	if success.Usage == nil || success.Usage.PromptTokens != 4 || success.Usage.CompletionTokens != 2 || success.Usage.TotalTokens != 6 {
		t.Fatalf("comparison usage = %+v", success.Usage)
	}
	if success.EstimatedCostUSD == nil || math.Abs(*success.EstimatedCostUSD-0.0008) > 1e-12 {
		t.Fatalf("comparison estimated cost = %v, want 0.0008 USD", success.EstimatedCostUSD)
	}
	usageResponse, err := http.Get(server.URL + "/dashboard/api/project-usage?project=" + url.QueryEscape("模型对比"))
	if err != nil {
		t.Fatal(err)
	}
	var projectUsage struct {
		Summary struct {
			Requests    int    `json:"requests"`
			TotalTokens *int64 `json:"total_tokens"`
		} `json:"summary"`
	}
	if err := json.NewDecoder(usageResponse.Body).Decode(&projectUsage); err != nil {
		usageResponse.Body.Close()
		t.Fatal(err)
	}
	usageResponse.Body.Close()
	if usageResponse.StatusCode != http.StatusOK || projectUsage.Summary.Requests != 1 || projectUsage.Summary.TotalTokens == nil || *projectUsage.Summary.TotalTokens != 6 {
		t.Fatalf("comparison project usage = %+v (HTTP %d)", projectUsage.Summary, usageResponse.StatusCode)
	}
	failureResponse, failure := request(firstID, "fail", 29, "")
	if failureResponse.StatusCode != http.StatusBadGateway || failure.ModelID != firstID || failure.Error != "上游返回 HTTP 401" ||
		strings.Contains(failure.Error, firstKey) || strings.Contains(failure.Error, "provider echoed") {
		t.Fatalf("comparison failure = %+v (HTTP %d)", failure, failureResponse.StatusCode)
	}

	recordsResponse, err := http.Get(server.URL + "/api/requests?range=all")
	if err != nil {
		t.Fatal(err)
	}
	defer recordsResponse.Body.Close()
	var history struct {
		Requests []RequestRecord `json:"requests"`
	}
	if err := json.NewDecoder(recordsResponse.Body).Decode(&history); err != nil {
		t.Fatal(err)
	}
	if len(history.Requests) != 2 || history.Requests[0].Status != "failed" || history.Requests[0].Provider != "test-upstream" ||
		history.Requests[1].Status != "completed" || history.Requests[1].UpstreamModel != "second-upstream" || history.Requests[1].Content != "comparison answer" {
		t.Fatalf("comparison request history = %+v", history.Requests)
	}
}
