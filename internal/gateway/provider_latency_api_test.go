package gateway

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/zhyzx35607/llm-router-gateway/gateway/provider_latency"
)

func TestProviderLatencyAPIUsesConfiguredRoutesAndRecordsResults(t *testing.T) {
	const (
		firstKey  = "first-latency-secret"
		secondKey = "second-latency-secret"
	)

	var upstreamRequests atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamRequests.Add(1)
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("upstream path = %q, want /v1/chat/completions", r.URL.Path)
		}
		var input struct {
			Model    string `json:"model"`
			Stream   bool   `json:"stream"`
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read upstream body: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if err := json.Unmarshal(body, &input); err != nil {
			t.Errorf("decode upstream body: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		wantKey := map[string]string{
			"first-upstream":  firstKey,
			"second-upstream": secondKey,
		}[input.Model]
		if wantKey == "" {
			t.Errorf("unexpected upstream model %q", input.Model)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if got := r.Header.Get("Authorization"); got != "Bearer "+wantKey {
			t.Errorf("authorization for %q = %q, want provider-specific key", input.Model, got)
		}
		if got := r.Header.Get("Accept"); got != "text/event-stream" {
			t.Errorf("accept header for %q = %q, want text/event-stream", input.Model, got)
		}
		if !input.Stream || len(input.Messages) != 2 ||
			input.Messages[0].Role != "system" || input.Messages[0].Content != "Be concise" ||
			input.Messages[1].Role != "user" || input.Messages[1].Content != "hello" {
			t.Errorf("latency upstream request for %q = %+v", input.Model, input)
		}

		switch input.Model {
		case "first-upstream":
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"first answer\"}}]}\n\n")
			_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
		case "second-upstream":
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = fmt.Fprint(w, "upstream failure "+secondKey)
		}
	}))
	defer upstream.Close()

	config := testConfig(upstream.URL, firstKey)
	config.Providers[0].Name = "first provider"
	config.Providers[0].Models[0] = ModelConfig{Alias: "shared", Model: "first-upstream"}
	config.Providers = append(config.Providers, Provider{
		Name: "second/provider", BaseURL: upstream.URL + "/v1", APIKey: secondKey,
		Models: []ModelConfig{{Alias: "shared", Model: "second-upstream"}},
	})
	gateway := New(config)
	server := httptest.NewServer(gateway)
	defer server.Close()

	modelsResponse, err := http.Get(server.URL + "/dashboard/api/provider-latency/models")
	if err != nil {
		t.Fatal(err)
	}
	modelsBody, err := io.ReadAll(modelsResponse.Body)
	modelsResponse.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	var modelList struct {
		Models []providerLatencyOption `json:"models"`
	}
	if err := json.Unmarshal(modelsBody, &modelList); err != nil {
		t.Fatal(err)
	}
	if modelsResponse.StatusCode != http.StatusOK || len(modelList.Models) != 2 {
		t.Fatalf("provider latency models = %d (%d)", len(modelList.Models), modelsResponse.StatusCode)
	}
	firstID := modelCompareID(gateway.modelList[0])
	secondID := modelCompareID(gateway.modelList[1])
	if modelList.Models[0].ID != firstID || modelList.Models[0].Name != "shared" ||
		modelList.Models[0].Provider != "first provider" || modelList.Models[0].UpstreamModel != "first-upstream" ||
		modelList.Models[1].ID != secondID || modelList.Models[1].Name != "shared" ||
		modelList.Models[1].Provider != "second/provider" || modelList.Models[1].UpstreamModel != "second-upstream" {
		t.Fatalf("provider latency model options = %+v", modelList.Models)
	}
	if strings.Contains(string(modelsBody), firstKey) || strings.Contains(string(modelsBody), secondKey) {
		t.Fatalf("provider latency models disclosed a credential: %s", modelsBody)
	}

	wrongMethodRequest, err := http.NewRequest(http.MethodPost, server.URL+"/dashboard/api/provider-latency/models", nil)
	if err != nil {
		t.Fatal(err)
	}
	wrongMethodResponse, err := http.DefaultClient.Do(wrongMethodRequest)
	if err != nil {
		t.Fatal(err)
	}
	wrongMethodResponse.Body.Close()
	if wrongMethodResponse.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("provider latency models POST status = %d, want %d", wrongMethodResponse.StatusCode, http.StatusMethodNotAllowed)
	}

	runBody, err := json.Marshal(map[string]any{
		"model_ids":     []string{firstID, secondID},
		"prompt":        "hello",
		"system_prompt": "Be concise",
	})
	if err != nil {
		t.Fatal(err)
	}
	runRequest, err := http.NewRequest(http.MethodPost, server.URL+"/dashboard/api/provider-latency/run", strings.NewReader(string(runBody)))
	if err != nil {
		t.Fatal(err)
	}
	runRequest.Header.Set("Content-Type", "application/json")
	runResponse, err := http.DefaultClient.Do(runRequest)
	if err != nil {
		t.Fatal(err)
	}
	responseBody, err := io.ReadAll(runResponse.Body)
	runResponse.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if runResponse.StatusCode != http.StatusOK {
		t.Fatalf("provider latency run status = %d, body %s", runResponse.StatusCode, responseBody)
	}
	var runResult struct {
		Results []provider_latency.Result `json:"results"`
	}
	if err := json.Unmarshal(responseBody, &runResult); err != nil {
		t.Fatal(err)
	}
	if len(runResult.Results) != 2 {
		t.Fatalf("provider latency results = %+v", runResult.Results)
	}
	first := runResult.Results[0]
	if first.ModelID != firstID || first.Name != "shared" || first.Provider != "first provider" ||
		first.UpstreamModel != "first-upstream" || first.StatusCode != http.StatusOK || first.Status != "success" ||
		first.Content != "first answer" || first.Error != "" || first.TTFTMS == nil || *first.TTFTMS < 0 || first.TotalMS < 0 {
		t.Errorf("successful provider latency result = %+v", first)
	}
	second := runResult.Results[1]
	if second.ModelID != secondID || second.Name != "shared" || second.Provider != "second/provider" ||
		second.UpstreamModel != "second-upstream" || second.StatusCode != http.StatusServiceUnavailable ||
		second.Status != "failed" || second.Content != "" || second.TTFTMS != nil ||
		!strings.Contains(second.Error, "503") || second.TotalMS < 0 {
		t.Errorf("failed provider latency result = %+v", second)
	}
	if got := upstreamRequests.Load(); got != 2 {
		t.Errorf("upstream request count = %d, want 2", got)
	}
	if strings.Contains(string(responseBody), firstKey) || strings.Contains(string(responseBody), secondKey) ||
		strings.Contains(string(responseBody), "upstream failure") {
		t.Errorf("provider latency response disclosed a credential or upstream body: %s", responseBody)
	}

	historyResponse, err := http.Get(server.URL + "/api/requests?range=all")
	if err != nil {
		t.Fatal(err)
	}
	historyBody, err := io.ReadAll(historyResponse.Body)
	historyResponse.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	var history struct {
		Requests []RequestRecord `json:"requests"`
	}
	if err := json.Unmarshal(historyBody, &history); err != nil {
		t.Fatal(err)
	}
	if historyResponse.StatusCode != http.StatusOK || len(history.Requests) != 2 {
		t.Fatalf("provider latency history = %d records (%d): %+v", len(history.Requests), historyResponse.StatusCode, history.Requests)
	}
	historyByModel := make(map[string]RequestRecord, len(history.Requests))
	for _, record := range history.Requests {
		historyByModel[record.UpstreamModel] = record
	}
	if historyByModel["first-upstream"].Status != "completed" || historyByModel["first-upstream"].StatusCode != http.StatusOK ||
		historyByModel["first-upstream"].Content != "first answer" ||
		historyByModel["second-upstream"].Status != "failed" || historyByModel["second-upstream"].StatusCode != http.StatusServiceUnavailable ||
		strings.Contains(string(historyBody), firstKey) || strings.Contains(string(historyBody), secondKey) {
		t.Fatalf("provider latency history = %+v", history.Requests)
	}
}

func TestProviderLatencyAPIRejectsInvalidRequestsAndDeduplicatesSelections(t *testing.T) {
	var upstreamRequests atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamRequests.Add(1)
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("upstream path = %q, want /v1/chat/completions", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\n")
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()

	config := testConfig(upstream.URL, "latency-secret")
	config.Providers = append(config.Providers, Provider{
		Name: "second", BaseURL: upstream.URL + "/v1", Models: []ModelConfig{{Alias: "second", Model: "second-upstream"}},
	})
	gateway := New(config)
	server := httptest.NewServer(gateway)
	defer server.Close()
	firstID := modelCompareID(gateway.modelList[0])
	secondID := modelCompareID(gateway.modelList[1])

	post := func(body string) *http.Response {
		t.Helper()
		request, err := http.NewRequest(http.MethodPost, server.URL+"/dashboard/api/provider-latency/run", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		return response
	}

	testCases := []struct {
		name       string
		method     string
		body       string
		wantStatus int
	}{
		{name: "wrong method", method: http.MethodGet, body: `{}`, wantStatus: http.StatusMethodNotAllowed},
		{name: "empty prompt", method: http.MethodPost, body: fmt.Sprintf(`{"model_ids":[%q],"prompt":""}`, firstID), wantStatus: http.StatusBadRequest},
		{name: "blank prompt", method: http.MethodPost, body: fmt.Sprintf(`{"model_ids":[%q],"prompt":" \t"}`, firstID), wantStatus: http.StatusBadRequest},
		{name: "zero models", method: http.MethodPost, body: `{"model_ids":[],"prompt":"hello"}`, wantStatus: http.StatusBadRequest},
		{name: "too many models", method: http.MethodPost, body: fmt.Sprintf(`{"model_ids":[%q,%q,%q,%q,%q,%q,%q,%q,%q],"prompt":"hello"}`, firstID, firstID, firstID, firstID, firstID, firstID, firstID, firstID, firstID), wantStatus: http.StatusBadRequest},
		{name: "unknown model", method: http.MethodPost, body: fmt.Sprintf(`{"model_ids":[%q,"unknown/model"],"prompt":"hello"}`, firstID), wantStatus: http.StatusBadRequest},
		{name: "malformed JSON", method: http.MethodPost, body: `{"model_ids":[`, wantStatus: http.StatusBadRequest},
		{name: "trailing JSON", method: http.MethodPost, body: fmt.Sprintf(`{"model_ids":[%q],"prompt":"hello"} {}`, firstID), wantStatus: http.StatusBadRequest},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			var response *http.Response
			if testCase.method == http.MethodGet {
				request, err := http.NewRequest(testCase.method, server.URL+"/dashboard/api/provider-latency/run", strings.NewReader(testCase.body))
				if err != nil {
					t.Fatal(err)
				}
				response, err = http.DefaultClient.Do(request)
				if err != nil {
					t.Fatal(err)
				}
			} else {
				response = post(testCase.body)
			}
			response.Body.Close()
			if response.StatusCode != testCase.wantStatus {
				t.Errorf("status = %d, want %d", response.StatusCode, testCase.wantStatus)
			}
		})
	}

	duplicateBody := fmt.Sprintf(`{"model_ids":[%q,%q],"prompt":"hello","system_prompt":"system"}`, secondID, secondID)
	duplicateResponse := post(duplicateBody)
	duplicateResponseBody, err := io.ReadAll(duplicateResponse.Body)
	duplicateResponse.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if duplicateResponse.StatusCode != http.StatusOK {
		t.Fatalf("duplicate selection status = %d, body %s", duplicateResponse.StatusCode, duplicateResponseBody)
	}
	var duplicateResult struct {
		Results []provider_latency.Result `json:"results"`
	}
	if err := json.Unmarshal(duplicateResponseBody, &duplicateResult); err != nil {
		t.Fatal(err)
	}
	if len(duplicateResult.Results) != 1 || duplicateResult.Results[0].ModelID != secondID || duplicateResult.Results[0].Status != "success" {
		t.Fatalf("duplicate selection results = %+v", duplicateResult.Results)
	}
	if got := upstreamRequests.Load(); got != 1 {
		t.Errorf("invalid requests reached upstream, request count = %d, want 1 duplicate request", got)
	}
}
