package gateway

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestProviderComparisonRoutesExactModelsAndPreservesRequest(t *testing.T) {
	const firstKey = "first-provider-secret"
	const secondKey = "second-provider-secret"
	const thirdKey = "third-provider-secret"
	requestFields := map[string]any{
		"messages":    []any{map[string]any{"role": "user", "content": "compare"}},
		"temperature": 0.2,
		"stream":      true,
		"stream_options": map[string]any{
			"include_usage": true,
		},
		"max_tokens": float64(41),
		"tools": []any{map[string]any{
			"type": "function",
			"function": map[string]any{
				"name": "lookup",
				"parameters": map[string]any{
					"type":       "object",
					"properties": map[string]any{"q": map[string]any{"type": "string"}},
				},
			},
		}},
		"metadata": map[string]any{"case": "comparison"},
	}
	var requestOrder []string
	var requestOrderMutex sync.Mutex
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read upstream request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var received map[string]json.RawMessage
		if err := json.Unmarshal(body, &received); err != nil {
			t.Errorf("decode upstream request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var upstreamModel string
		if err := json.Unmarshal(received["model"], &upstreamModel); err != nil {
			t.Errorf("decode upstream model: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		delete(received, "model")
		var receivedFields map[string]any
		if err := json.Unmarshal(mustJSON(t, received), &receivedFields); err != nil {
			t.Errorf("decode remaining upstream request fields: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if !reflect.DeepEqual(receivedFields, requestFields) {
			t.Errorf("upstream request fields = %#v, want %#v", receivedFields, requestFields)
		}

		keysByModel := map[string]string{
			"first-upstream":  firstKey,
			"second-upstream": secondKey,
			"third-upstream":  thirdKey,
		}
		wantKey, ok := keysByModel[upstreamModel]
		if !ok {
			t.Errorf("unexpected upstream model %q", upstreamModel)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if got := r.Header.Get("Authorization"); got != "Bearer "+wantKey {
			t.Errorf("authorization for %q = %q, want provider-specific key", upstreamModel, got)
		}
		requestOrderMutex.Lock()
		requestOrder = append(requestOrder, upstreamModel)
		requestOrderMutex.Unlock()

		switch upstreamModel {
		case "first-upstream":
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = fmt.Fprint(w, "provider echoed "+firstKey)
		case "second-upstream":
			w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
			_, _ = fmt.Fprint(w, "event: message\ndata: {\"choices\":[{\"delta\":{\"content\":\"SSE \"}}]}\n\n")
			_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"answer\"}}]}\n\n")
			_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
		case "third-upstream":
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"choices":[{"message":{"content":"JSON answer"}}]}`)
		}
	}))
	defer upstream.Close()

	config := testConfig(upstream.URL, firstKey)
	config.Providers[0].Name = "first provider"
	config.Providers[0].Models[0] = ModelConfig{Alias: "shared", Model: "first-upstream"}
	config.Providers = append(config.Providers,
		Provider{Name: "second/provider", BaseURL: upstream.URL + "/v1", APIKey: secondKey, Models: []ModelConfig{{Alias: "shared", Model: "second-upstream"}}},
		Provider{Name: "third provider", BaseURL: upstream.URL + "/v1", APIKey: thirdKey, Models: []ModelConfig{{Alias: "third", Model: "third-upstream"}}},
	)
	gateway := New(config)
	server := httptest.NewServer(gateway)
	defer server.Close()

	modelsResponse, err := http.Get(server.URL + "/dashboard/api/model-compare/models")
	if err != nil {
		t.Fatal(err)
	}
	var modelList struct {
		Models []providerLatencyOption `json:"models"`
	}
	if err := json.NewDecoder(modelsResponse.Body).Decode(&modelList); err != nil {
		modelsResponse.Body.Close()
		t.Fatal(err)
	}
	modelsResponse.Body.Close()
	if modelsResponse.StatusCode != http.StatusOK || len(modelList.Models) != 3 {
		t.Fatalf("provider comparison models = %d (%d)", len(modelList.Models), modelsResponse.StatusCode)
	}
	if modelList.Models[0].ID != modelCompareID(gateway.modelList[0]) || modelList.Models[1].ID != modelCompareID(gateway.modelList[1]) ||
		modelList.Models[0].Provider != "first provider" || modelList.Models[1].Provider != "second/provider" ||
		modelList.Models[1].Name != "shared" || modelList.Models[1].UpstreamModel != "second-upstream" ||
		strings.Contains(string(mustJSON(t, modelList)), firstKey) || strings.Contains(string(mustJSON(t, modelList)), secondKey) {
		t.Fatalf("provider comparison model options = %+v", modelList.Models)
	}

	requestJSON := `{"model":"caller-selected-model","messages":[{"role":"user","content":"compare"}],"temperature":0.2,"stream":true,"stream_options":{"include_usage":true},"max_tokens":41,"tools":[{"type":"function","function":{"name":"lookup","parameters":{"type":"object","properties":{"q":{"type":"string"}}}}}],"metadata":{"case":"comparison"}}`
	body := fmt.Sprintf(`{"model_ids":[%q,%q,%q],"request":%s}`,
		modelCompareID(gateway.modelList[0]), modelCompareID(gateway.modelList[1]), modelCompareID(gateway.modelList[2]), requestJSON)
	request, err := http.NewRequest(http.MethodPost, server.URL+"/dashboard/api/provider-comparison/run", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer caller-secret-must-not-be-forwarded")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	responseBody, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("provider comparison run status = %d, body %s", response.StatusCode, responseBody)
	}
	var result struct {
		Results []providerComparisonResult `json:"results"`
	}
	if err := json.Unmarshal(responseBody, &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Results) != 3 {
		t.Fatalf("provider comparison results = %+v", result.Results)
	}
	first := result.Results[0]
	if first.ModelID != modelCompareID(gateway.modelList[0]) || first.Name != "shared" || first.Provider != "first provider" ||
		first.UpstreamModel != "first-upstream" || first.Status != "failed" || first.StatusCode != http.StatusServiceUnavailable ||
		first.StatusText != http.StatusText(http.StatusServiceUnavailable) || !strings.Contains(first.Error, "503") {
		t.Errorf("failed provider comparison result = %+v", first)
	}
	second := result.Results[1]
	if second.ModelID != modelCompareID(gateway.modelList[1]) || second.Provider != "second/provider" ||
		second.UpstreamModel != "second-upstream" || second.Status != "success" || second.StatusCode != http.StatusOK ||
		second.StatusText != http.StatusText(http.StatusOK) || second.Content != "SSE answer" || second.Error != "" || second.LatencyMS < 0 {
		t.Errorf("SSE provider comparison result = %+v", second)
	}
	third := result.Results[2]
	if third.ModelID != modelCompareID(gateway.modelList[2]) || third.Provider != "third provider" ||
		third.UpstreamModel != "third-upstream" || third.Status != "success" || third.StatusCode != http.StatusOK ||
		third.Content != "JSON answer" || third.Error != "" || third.LatencyMS < 0 {
		t.Errorf("JSON provider comparison result = %+v", third)
	}
	if strings.Contains(string(responseBody), firstKey) || strings.Contains(string(responseBody), secondKey) || strings.Contains(string(responseBody), thirdKey) ||
		strings.Contains(string(responseBody), "caller-secret-must-not-be-forwarded") || strings.Contains(string(responseBody), "provider echoed") {
		t.Errorf("provider comparison response disclosed a credential or upstream body: %s", responseBody)
	}
	requestOrderMutex.Lock()
	gotRequestOrder := append([]string(nil), requestOrder...)
	requestOrderMutex.Unlock()
	if wantOrder := []string{"first-upstream", "second-upstream", "third-upstream"}; !reflect.DeepEqual(gotRequestOrder, wantOrder) {
		t.Errorf("upstream request order = %v, want %v", gotRequestOrder, wantOrder)
	}
}

func TestProviderComparisonRejectsInvalidSelectionsAndOversizedBodies(t *testing.T) {
	var upstreamRequests atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		upstreamRequests.Add(1)
		writeTestCompletion(w, "unexpected")
	}))
	defer upstream.Close()
	config := testConfig(upstream.URL, "secret")
	config.Providers = append(config.Providers, Provider{
		Name: "second", BaseURL: upstream.URL + "/v1", Models: []ModelConfig{{Alias: "second", Model: "second-upstream"}},
	})
	server := httptest.NewServer(New(config))
	defer server.Close()
	modelIDs := []string{modelCompareID(New(config).modelList[0]), modelCompareID(New(config).modelList[1])}

	testCases := []struct {
		name       string
		method     string
		body       string
		wantStatus int
	}{
		{name: "wrong method", method: http.MethodGet, body: `{}`, wantStatus: http.StatusMethodNotAllowed},
		{name: "too few models", method: http.MethodPost, body: fmt.Sprintf(`{"model_ids":[%q],"request":{}}`, modelIDs[0]), wantStatus: http.StatusBadRequest},
		{name: "too many models", method: http.MethodPost, body: fmt.Sprintf(`{"model_ids":[%q,%q,%q,%q,%q],"request":{}}`, modelIDs[0], modelIDs[1], modelIDs[0], modelIDs[1], modelIDs[0]), wantStatus: http.StatusBadRequest},
		{name: "duplicate model", method: http.MethodPost, body: fmt.Sprintf(`{"model_ids":[%q,%q],"request":{}}`, modelIDs[0], modelIDs[0]), wantStatus: http.StatusBadRequest},
		{name: "unknown model", method: http.MethodPost, body: fmt.Sprintf(`{"model_ids":[%q,%q],"request":{}}`, modelIDs[0], "unknown/model"), wantStatus: http.StatusBadRequest},
		{name: "request must be object", method: http.MethodPost, body: fmt.Sprintf(`{"model_ids":[%q,%q],"request":[]}`, modelIDs[0], modelIDs[1]), wantStatus: http.StatusBadRequest},
		{name: "invalid JSON", method: http.MethodPost, body: `{"model_ids":[`, wantStatus: http.StatusBadRequest},
		{name: "trailing JSON", method: http.MethodPost, body: fmt.Sprintf(`{"model_ids":[%q,%q],"request":{}} {}`, modelIDs[0], modelIDs[1]), wantStatus: http.StatusBadRequest},
		{name: "oversized body", method: http.MethodPost, body: fmt.Sprintf(`{"model_ids":[%q,%q],"request":{"payload":%q}}`, modelIDs[0], modelIDs[1], strings.Repeat("x", 1<<20)), wantStatus: http.StatusRequestEntityTooLarge},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			request, err := http.NewRequest(testCase.method, server.URL+"/dashboard/api/provider-comparison/run", strings.NewReader(testCase.body))
			if err != nil {
				t.Fatal(err)
			}
			response, err := http.DefaultClient.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			response.Body.Close()
			if response.StatusCode != testCase.wantStatus {
				t.Errorf("status = %d, want %d", response.StatusCode, testCase.wantStatus)
			}
		})
	}
	if got := upstreamRequests.Load(); got != 0 {
		t.Errorf("invalid provider comparison requests reached upstream %d times", got)
	}
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
