package gateway

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestModelCompareUsesExactConfiguredModelAndRecordsSafeFailures(t *testing.T) {
	const firstKey = "first-comparison-secret"
	const secondKey = "second-comparison-secret"
	const thirdKey = "third-comparison-secret"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Model         string `json:"model"`
			Stream        bool   `json:"stream"`
			MaxTokens     int    `json:"max_tokens"`
			StreamOptions struct {
				IncludeUsage bool `json:"include_usage"`
			} `json:"stream_options"`
			Messages []struct {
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
		} else if input.Model == "third-upstream" {
			wantKey = thirdKey
		}
		if r.Header.Get("Authorization") != "Bearer "+wantKey {
			t.Errorf("model %q authorization = %q", input.Model, r.Header.Get("Authorization"))
		}
		if input.Model == "first-upstream" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = fmt.Fprint(w, "provider echoed "+firstKey)
			return
		}
		if input.Model == "third-upstream" {
			if !input.Stream || !input.StreamOptions.IncludeUsage || input.MaxTokens != 73 || len(input.Messages) != 2 ||
				input.Messages[0].Role != "system" || input.Messages[0].Content != "Be concise" ||
				input.Messages[1].Role != "user" || input.Messages[1].Content != "hello" {
				t.Errorf("unpriced comparison provider request = %+v", input)
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"unpriced answer\"}}]}\n\n")
			_, _ = fmt.Fprint(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":4,\"completion_tokens\":2,\"total_tokens\":6}}\n\n")
			_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
			return
		}
		if input.Model != "second-upstream" || !input.Stream || !input.StreamOptions.IncludeUsage || input.MaxTokens != 73 || len(input.Messages) != 2 ||
			input.Messages[0].Role != "system" || input.Messages[0].Content != "Be concise" ||
			input.Messages[1].Role != "user" || input.Messages[1].Content != "hello" {
			t.Errorf("comparison provider request = %+v", input)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"comparison \"}}]}\n\n")
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		time.Sleep(20 * time.Millisecond)
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"answer\"}}]}\n\n")
		_, _ = fmt.Fprint(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":4,\"completion_tokens\":2,\"total_tokens\":6}}\n\n")
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()

	config := testConfig(upstream.URL, firstKey)
	config.Providers[0].Models[0] = ModelConfig{Alias: "shared", Model: "first-upstream"}
	config.Providers = append(config.Providers, Provider{
		Name: "other provider", BaseURL: upstream.URL + "/v1", APIKey: secondKey,
		Models: []ModelConfig{{Alias: "shared", Model: "second-upstream", InputCostPer1KTokens: costRate(0.1), OutputCostPer1KTokens: costRate(0.2)}},
	})
	config.Providers = append(config.Providers, Provider{
		Name: "unpriced provider", BaseURL: upstream.URL + "/v1", APIKey: thirdKey,
		Models: []ModelConfig{{Alias: "unpriced", Model: "third-upstream"}},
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
	if modelsResponse.StatusCode != http.StatusOK || len(modelList.Models) != 3 {
		t.Fatalf("comparison models = %d (%d)", len(modelList.Models), modelsResponse.StatusCode)
	}
	firstID, secondID, thirdID := modelCompareID(gateway.modelList[0]), modelCompareID(gateway.modelList[1]), modelCompareID(gateway.modelList[2])
	if firstID == secondID || modelList.Models[0].ID != firstID || modelList.Models[1].ID != secondID ||
		thirdID == firstID || thirdID == secondID || modelList.Models[1].Name != "shared" ||
		modelList.Models[1].Provider != "other provider" || modelList.Models[1].UpstreamModel != "second-upstream" ||
		modelList.Models[2].Provider != "unpriced provider" || modelList.Models[2].UpstreamModel != "third-upstream" {
		t.Fatalf("comparison model options = %+v", modelList.Models)
	}
	updatedPrice := `{"model":"shared","provider":"other provider","input_usd_per_1k":0.3,"output_usd_per_1k":0.4}`
	priceRequest, err := http.NewRequest(http.MethodPut, server.URL+"/dashboard/api/usage-costs/prices", strings.NewReader(updatedPrice))
	if err != nil {
		t.Fatal(err)
	}
	priceRequest.Header.Set("Content-Type", "application/json")
	priceResponse, err := http.DefaultClient.Do(priceRequest)
	if err != nil {
		t.Fatal(err)
	}
	priceResponse.Body.Close()
	if priceResponse.StatusCode != http.StatusOK {
		t.Fatalf("save comparison price status = %d", priceResponse.StatusCode)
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
	if success.FirstResponseMS == nil || *success.FirstResponseMS > success.LatencyMS || success.LatencyMS < 15 {
		t.Fatalf("comparison timing = first %v, total %d ms", success.FirstResponseMS, success.LatencyMS)
	}
	if success.Usage == nil || success.Usage.PromptTokens != 4 || success.Usage.CompletionTokens != 2 || success.Usage.TotalTokens != 6 {
		t.Fatalf("comparison usage = %+v", success.Usage)
	}
	if success.EstimatedCostUSD == nil || math.Abs(*success.EstimatedCostUSD-0.002) > 1e-12 {
		t.Fatalf("comparison estimated cost = %v, want the saved price estimate 0.002 USD", success.EstimatedCostUSD)
	}
	unpricedResponse, unpriced := request(thirdID, "hello", 73, "")
	if unpricedResponse.StatusCode != http.StatusOK || unpriced.ModelID != thirdID || unpriced.Response != "unpriced answer" ||
		unpriced.Usage == nil || unpriced.Usage.TotalTokens != 6 || unpriced.EstimatedCostUSD != nil {
		t.Fatalf("unpriced comparison result = %+v (HTTP %d)", unpriced, unpricedResponse.StatusCode)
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
	if len(history.Requests) != 3 || history.Requests[0].Status != "failed" || history.Requests[0].Provider != "test-upstream" ||
		history.Requests[1].Status != "completed" || history.Requests[1].UpstreamModel != "third-upstream" ||
		history.Requests[2].Status != "completed" || history.Requests[2].UpstreamModel != "second-upstream" || history.Requests[2].Content != "" {
		t.Fatalf("comparison request history = %+v", history.Requests)
	}
}

func TestModelCompareRejectsOversizedSSEAfterValidChunk(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n")
		_, _ = fmt.Fprint(w, strings.Repeat("x", 8<<20))
	}))
	defer upstream.Close()

	gateway := New(testConfig(upstream.URL, ""))
	server := httptest.NewServer(gateway)
	defer server.Close()

	body := fmt.Sprintf(`{"model_id":%q,"prompt":"hello"}`, modelCompareID(gateway.modelList[0]))
	response, err := http.Post(server.URL+"/dashboard/api/model-compare/run", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var result modelCompareResult
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusBadGateway || result.Error != "上游响应超过大小限制" {
		t.Fatalf("oversized comparison result = %+v (HTTP %d)", result, response.StatusCode)
	}
}

func TestModelCompareFullRequestIsForwardedAndRecordsUsage(t *testing.T) {
	const providerKey = "provider-secret"
	const bodyKey = "request-body-secret"
	const nestedSecret = "nested-request-secret"
	const headerSecret = "request-header-secret"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+providerKey {
			t.Errorf("upstream authorization = %q", r.Header.Get("Authorization"))
		}
		var request struct {
			Model       string   `json:"model"`
			Temperature float64  `json:"temperature"`
			TopP        float64  `json:"top_p"`
			MaxTokens   int      `json:"max_tokens"`
			Stream      bool     `json:"stream"`
			Stop        []string `json:"stop"`
			APIKey      string   `json:"api_key"`
			Metadata    struct {
				ClientSecret string `json:"client_secret"`
			} `json:"metadata"`
			Headers  map[string]string `json:"headers"`
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode full comparison request: %v", err)
			return
		}
		if request.Model != "upstream-model" || request.Temperature != 0.42 || request.TopP != 0.91 || request.MaxTokens != 31 || request.Stream ||
			len(request.Stop) != 1 || request.Stop[0] != "END" || request.APIKey != bodyKey ||
			request.Metadata.ClientSecret != nestedSecret || request.Headers["Authorization"] != "Bearer "+headerSecret ||
			len(request.Messages) != 1 || request.Messages[0].Role != "user" || request.Messages[0].Content != "keep these inputs" {
			t.Errorf("full comparison request was not preserved (with model override): %+v", request)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"model":"actual-upstream-model","choices":[{"message":{"role":"assistant","content":"json answer"}}],"usage":{"prompt_tokens":3,"completion_tokens":5,"total_tokens":8}}`)
	}))
	defer upstream.Close()

	gateway := New(testConfig(upstream.URL, providerKey))
	server := httptest.NewServer(gateway)
	defer server.Close()

	modelID := modelCompareID(gateway.modelList[0])
	body := fmt.Sprintf(`{"model_id":%q,"request":{"model":"client-model","messages":[{"role":"user","content":"keep these inputs"}],"temperature":0.42,"top_p":0.91,"max_tokens":31,"stream":false,"stop":["END"],"api_key":%q,"metadata":{"client_secret":%q},"headers":{"Authorization":%q}}}`,
		modelID, bodyKey, nestedSecret, "Bearer "+headerSecret)
	response, err := http.Post(server.URL+"/dashboard/api/model-compare/run", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var result modelCompareResult
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		response.Body.Close()
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK || result.StatusCode != http.StatusOK || result.ActualModel != "actual-upstream-model" ||
		result.Response != "json answer" || result.Usage == nil || result.Usage.PromptTokens != 3 || result.Usage.CompletionTokens != 5 || result.Usage.TotalTokens != 8 {
		t.Fatalf("full comparison result = %+v (HTTP %d)", result, response.StatusCode)
	}

	recordsResponse, err := http.Get(server.URL + "/api/requests?range=all")
	if err != nil {
		t.Fatal(err)
	}
	var history struct {
		Requests []RequestRecord `json:"requests"`
	}
	if err := json.NewDecoder(recordsResponse.Body).Decode(&history); err != nil {
		recordsResponse.Body.Close()
		t.Fatal(err)
	}
	recordsResponse.Body.Close()
	if recordsResponse.StatusCode != http.StatusOK || len(history.Requests) != 1 || history.Requests[0].Status != "completed" ||
		history.Requests[0].Model != "local" || history.Requests[0].Provider != "test-upstream" ||
		history.Requests[0].UpstreamModel != "upstream-model" || history.Requests[0].Content != "" ||
		history.Requests[0].Usage == nil || history.Requests[0].Usage.PromptTokens != 3 ||
		history.Requests[0].Usage.CompletionTokens != 5 || history.Requests[0].Usage.TotalTokens != 8 {
		t.Fatalf("full comparison history = %+v (HTTP %d)", history.Requests, recordsResponse.StatusCode)
	}
}

func TestModelCompareFullRequestForwardsOnlySelectedModelHistory(t *testing.T) {
	const alphaMessages = `[{"role":"system","content":"alpha system"},{"role":"user","content":[{"type":"text","text":"alpha question"},{"type":"image_url","image_url":{"url":"data:image/png;base64,alpha-image"}}]},{"role":"assistant","content":null,"tool_calls":[{"id":"alpha-call","type":"function","function":{"name":"lookup","arguments":"{\"key\":\"alpha\"}"}}]},{"role":"tool","tool_call_id":"alpha-call","content":"alpha result"}]`
	const betaMessages = `[{"role":"system","content":"beta system"},{"role":"user","content":"beta question"},{"role":"assistant","content":"beta prior answer"}]`
	expectedMessages := map[string]string{
		"upstream-alpha": alphaMessages,
		"upstream-beta":  betaMessages,
	}
	seen := make(map[string]int, len(expectedMessages))
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Model    string          `json:"model"`
			Messages json.RawMessage `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode full comparison request: %v", err)
			return
		}
		wantMessages, ok := expectedMessages[request.Model]
		if !ok {
			t.Errorf("full comparison request model = %q, want one of %v", request.Model, []string{"upstream-alpha", "upstream-beta"})
		} else {
			var got, want any
			if err := json.Unmarshal(request.Messages, &got); err != nil {
				t.Errorf("decode forwarded messages for %q: %v", request.Model, err)
			} else if err := json.Unmarshal([]byte(wantMessages), &want); err != nil {
				t.Errorf("decode expected messages for %q: %v", request.Model, err)
			} else if !reflect.DeepEqual(got, want) {
				t.Errorf("messages for %q = %s, want only its own history %s", request.Model, request.Messages, wantMessages)
			}
			seen[request.Model]++
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"model":"actual-upstream-model","choices":[{"message":{"role":"assistant","content":"ok"}}]}`)
	}))
	defer upstream.Close()

	config := testConfig(upstream.URL, "")
	config.Providers[0].Models = []ModelConfig{
		{Alias: "alpha", Model: "upstream-alpha"},
		{Alias: "beta", Model: "upstream-beta"},
	}
	gateway := New(config)
	server := httptest.NewServer(gateway)
	defer server.Close()

	for _, testCase := range []struct {
		modelID  string
		messages string
	}{
		{modelID: modelCompareID(gateway.modelList[0]), messages: alphaMessages},
		{modelID: modelCompareID(gateway.modelList[1]), messages: betaMessages},
	} {
		body := fmt.Sprintf(`{"model_id":%q,"request":{"model":"client-model","messages":%s,"temperature":0.42}}`, testCase.modelID, testCase.messages)
		response, err := http.Post(server.URL+"/dashboard/api/model-compare/run", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		var result modelCompareResult
		if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
			response.Body.Close()
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusOK || result.StatusCode != http.StatusOK || result.Error != "" {
			t.Fatalf("full comparison result for %q = %+v (HTTP %d)", testCase.modelID, result, response.StatusCode)
		}
	}

	if seen["upstream-alpha"] != 1 || seen["upstream-beta"] != 1 {
		t.Fatalf("upstream requests by model = %v, want one isolated request for each model", seen)
	}
}
