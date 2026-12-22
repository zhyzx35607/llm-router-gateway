package gateway

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
)

func TestRequestDetailWithoutReplaySnapshot(t *testing.T) {
	for _, testCase := range []struct {
		name          string
		replayRequest json.RawMessage
		usageOnly     bool
	}{
		{name: "recent nil snapshot"},
		{name: "recent empty snapshot", replayRequest: json.RawMessage{}},
		{name: "usage store record", usageOnly: true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			gateway := New(Config{})
			record := RequestRecord{
				ID: "without-snapshot", CreatedAt: "2026-12-22T12:00:00Z", Model: "local",
				ReplayRequest: testCase.replayRequest,
			}
			if testCase.usageOnly {
				if err := gateway.usageCosts.Append(usage_costs.Record{
					ID: record.ID, CreatedAt: record.CreatedAt, Model: record.Model,
				}); err != nil {
					t.Fatal(err)
				}
			} else {
				gateway.recent = []RequestRecord{record}
			}
			response := httptest.NewRecorder()
			gateway.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/requests/"+record.ID, nil))
			if response.Code != http.StatusOK {
				t.Fatalf("request detail status = %d: %s", response.Code, response.Body)
			}
			var detail struct {
				Request               RequestRecord   `json:"request"`
				ReplayRequest         json.RawMessage `json:"replay_request"`
				ReplayRequestCurlJSON string          `json:"replay_request_curl_json"`
			}
			if err := json.NewDecoder(response.Body).Decode(&detail); err != nil {
				t.Fatal(err)
			}
			if detail.Request.ID != record.ID || string(detail.ReplayRequest) != "null" || detail.ReplayRequestCurlJSON != "" {
				t.Fatalf("request detail without replay snapshot = %+v", detail)
			}
		})
	}
}

func TestRequestDetailCurlSnapshotSanitizesCredentialsAndPreservesNumbers(t *testing.T) {
	snapshot := json.RawMessage(`{"model":"local","router_provider":"alternate","seed":9007199254740993,"messages":[{"role":"user","content":"Keep this prompt."}],"metadata":{"sequence":9007199254740995,"api_key":"nested-api-secret","headers":{"Authorization":"Bearer header-secret","X-Trace":"keep-trace","X-Custom-Token":"custom-header-secret"},"items":[{"client_secret":"array-secret","count":9007199254740997}]},"endpoint":"https://user:password@example.test/path?api_key=query-secret&keep=value"}`)
	gateway := New(Config{})
	gateway.recent = []RequestRecord{{ID: "sanitized-export", Model: "local", ReplayRequest: snapshot}}
	response := httptest.NewRecorder()
	gateway.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/requests/sanitized-export", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("request detail status = %d: %s", response.Code, response.Body)
	}
	var detail struct {
		ReplayRequest         json.RawMessage `json:"replay_request"`
		ReplayRequestCurlJSON string          `json:"replay_request_curl_json"`
	}
	if err := json.NewDecoder(response.Body).Decode(&detail); err != nil {
		t.Fatal(err)
	}
	if string(detail.ReplayRequest) != string(snapshot) || string(gateway.recent[0].ReplayRequest) != string(snapshot) {
		t.Fatal("export changed the compatible replay request snapshot")
	}
	var exported struct {
		Model    string      `json:"model"`
		Seed     json.Number `json:"seed"`
		Metadata struct {
			Sequence json.Number       `json:"sequence"`
			Headers  map[string]string `json:"headers"`
			Items    []struct {
				Count json.Number `json:"count"`
			} `json:"items"`
		} `json:"metadata"`
		Endpoint string `json:"endpoint"`
	}
	if err := json.Unmarshal([]byte(detail.ReplayRequestCurlJSON), &exported); err != nil {
		t.Fatal(err)
	}
	if exported.Model != "local" || exported.Seed.String() != "9007199254740993" || exported.Metadata.Sequence.String() != "9007199254740995" || len(exported.Metadata.Items) != 1 || exported.Metadata.Items[0].Count.String() != "9007199254740997" || exported.Metadata.Headers["X-Trace"] != "keep-trace" || exported.Endpoint != "https://example.test/path?keep=value" || strings.Contains(detail.ReplayRequestCurlJSON, "Keep this prompt.") {
		t.Fatalf("curl snapshot lost safe inputs or numeric precision: %s", detail.ReplayRequestCurlJSON)
	}
	if strings.Count(detail.ReplayRequestCurlJSON, replayMessagePlaceholder) != 1 {
		t.Fatalf("curl snapshot did not preserve a literal replaceable message placeholder: %s", detail.ReplayRequestCurlJSON)
	}
	for _, forbidden := range []string{
		`"router_provider"`, "nested-api-secret", "header-secret", "custom-header-secret", "array-secret", "query-secret", "user:password",
	} {
		if strings.Contains(detail.ReplayRequestCurlJSON, forbidden) {
			t.Fatalf("curl snapshot contains %q: %s", forbidden, detail.ReplayRequestCurlJSON)
		}
	}
}

func TestRequestReplayRestoresInputsRoutesAndRecordsNewHistory(t *testing.T) {
	type completionRequest struct {
		Model    string `json:"model"`
		User     string `json:"user"`
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
		Temperature     float64           `json:"temperature"`
		TopP            float64           `json:"top_p"`
		MaxTokens       int               `json:"max_tokens"`
		Seed            int64             `json:"seed"`
		PresencePenalty float64           `json:"presence_penalty"`
		LogitBias       map[string]int    `json:"logit_bias"`
		Functions       []json.RawMessage `json:"functions"`
		FunctionCall    json.RawMessage   `json:"function_call"`
		Modalities      []string          `json:"modalities"`
		Audio           map[string]string `json:"audio"`
		RouterProvider  string            `json:"router_provider"`
	}
	var (
		mu             sync.Mutex
		upstream       []completionRequest
		authorizations []string
	)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("upstream path = %q", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer alternate-test-key" {
			t.Errorf("upstream authorization header = %q", r.Header.Get("Authorization"))
		}
		var request completionRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode upstream request: %v", err)
		}
		mu.Lock()
		upstream = append(upstream, request)
		authorizations = append(authorizations, r.Header.Get("Authorization"))
		mu.Unlock()
		time.Sleep(25 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}],"usage":{"prompt_tokens":7,"completion_tokens":2,"total_tokens":9}}`, fmt.Sprintf("answer at %.1f", request.Temperature))
	}))
	defer provider.Close()

	config := testConfig(provider.URL, "replay-test-key")
	config.Providers = append(config.Providers, Provider{
		Name: "alternate", BaseURL: provider.URL + "/v1", APIKey: "alternate-test-key",
		Models: []ModelConfig{
			{Alias: "local", Model: "alternate-upstream", InputCostPer1KTokens: costRate(2), OutputCostPer1KTokens: costRate(10)},
			{Alias: "local-replay", Model: "alternate-upstream", InputCostPer1KTokens: costRate(20), OutputCostPer1KTokens: costRate(100)},
		},
	})
	gateway := httptest.NewServer(New(config))
	defer gateway.Close()

	originalBody := `{"model":"local","user":"replay-smoke","messages":[{"role":"system","content":"Keep answers concise."},{"role":"user","content":"Compare these two approaches."}],"temperature":0.2,"top_p":0.7,"max_tokens":120,"seed":9007199254740993,"presence_penalty":0.3,"logit_bias":{"50256":-100},"functions":[{"name":"lookup","parameters":{"type":"object"}}],"function_call":{"name":"lookup"},"modalities":["text","audio"],"audio":{"voice":"alloy","format":"wav"}}`
	originalResponse := postReplayTestRequest(t, gateway.URL+"/v1/chat/completions", originalBody, "alternate")
	if originalResponse.StatusCode != http.StatusOK || !strings.Contains(originalResponse.Body, "answer at 0.2") {
		t.Fatalf("original request = %d %s", originalResponse.StatusCode, originalResponse.Body)
	}

	originalHistory := readReplayTestHistory(t, gateway.URL)
	if len(originalHistory) != 1 {
		t.Fatalf("history after original request has %d records, want 1", len(originalHistory))
	}
	listResponse, err := http.Get(gateway.URL + "/api/requests?range=all")
	if err != nil {
		t.Fatal(err)
	}
	listBody, err := io.ReadAll(listResponse.Body)
	listResponse.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(listBody), "replay_request") || strings.Contains(string(listBody), "Keep answers concise.") {
		t.Fatalf("history list should not include replay input: %s", listBody)
	}
	original := originalHistory[0]
	if originalResponse.RequestID == "" || originalResponse.RequestID != original.ID {
		t.Fatalf("original response request ID = %q, history ID = %q", originalResponse.RequestID, original.ID)
	}
	if original.Content != "answer at 0.2" || original.Usage == nil || original.Usage.TotalTokens != 9 || original.LatencyMS <= 0 || original.EstimatedCostUSD == nil || *original.EstimatedCostUSD <= 0 {
		t.Fatalf("original history record = %+v", original)
	}

	detailResponse, err := http.Get(gateway.URL + "/api/requests/" + original.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer detailResponse.Body.Close()
	if detailResponse.StatusCode != http.StatusOK {
		t.Fatalf("original detail status = %d", detailResponse.StatusCode)
	}
	var detail struct {
		ReplayRequest         completionRequest `json:"replay_request"`
		ReplayRequestCurlJSON string            `json:"replay_request_curl_json"`
	}
	if err := json.NewDecoder(detailResponse.Body).Decode(&detail); err != nil {
		t.Fatal(err)
	}
	if replay := detail.ReplayRequest; replay.Model != "local" || replay.RouterProvider != "alternate" || replay.User != "replay-smoke" || len(replay.Messages) != 2 || replay.Messages[0].Role != "system" || replay.Messages[0].Content != "Keep answers concise." || replay.Messages[1].Role != "user" || replay.Messages[1].Content != "Compare these two approaches." || replay.Temperature != 0.2 || replay.TopP != 0.7 || replay.MaxTokens != 120 || replay.Seed != 9007199254740993 || replay.PresencePenalty != 0.3 || replay.LogitBias["50256"] != -100 || len(replay.Functions) != 1 || string(replay.FunctionCall) != `{"name":"lookup"}` || len(replay.Modalities) != 2 || replay.Audio["voice"] != "alloy" || replay.Audio["format"] != "wav" {
		t.Fatalf("restored request did not preserve model, messages, or generation parameters: %+v", replay)
	}
	if !strings.Contains(detail.ReplayRequestCurlJSON, `"seed":9007199254740993`) || strings.Contains(detail.ReplayRequestCurlJSON, `"router_provider"`) {
		t.Fatalf("curl replay snapshot did not retain exact safe JSON: %s", detail.ReplayRequestCurlJSON)
	}

	modified := detail.ReplayRequest
	modified.Model = "local-replay"
	modified.Temperature = 0.8
	modified.Messages[1].Content = "Explain the trade-offs in one sentence."
	modified.RouterProvider = "" // The dashboard sends this routing hint as X-Router-Provider.
	modifiedBody, err := json.Marshal(modified)
	if err != nil {
		t.Fatal(err)
	}
	replayResponse := postReplayTestRequest(t, gateway.URL+"/v1/chat/completions", string(modifiedBody), detail.ReplayRequest.RouterProvider)
	if replayResponse.StatusCode != http.StatusOK || !strings.Contains(replayResponse.Body, "answer at 0.8") {
		t.Fatalf("replayed request = %d %s", replayResponse.StatusCode, replayResponse.Body)
	}

	mu.Lock()
	calls := append([]completionRequest(nil), upstream...)
	mu.Unlock()
	if len(calls) != 2 {
		t.Fatalf("provider received %d calls, want original plus replay", len(calls))
	}
	for index, call := range calls {
		wantTemperature := 0.2
		wantPrompt := "Compare these two approaches."
		if index == 1 {
			wantTemperature = 0.8
			wantPrompt = "Explain the trade-offs in one sentence."
		}
		if call.Model != "alternate-upstream" || call.User != "replay-smoke" || len(call.Messages) != 2 || call.Messages[0].Content != "Keep answers concise." || call.Messages[1].Content != wantPrompt || call.Temperature != wantTemperature || call.TopP != 0.7 || call.MaxTokens != 120 || call.Seed != 9007199254740993 || call.PresencePenalty != 0.3 || call.LogitBias["50256"] != -100 || len(call.Functions) != 1 || string(call.FunctionCall) != `{"name":"lookup"}` || len(call.Modalities) != 2 || call.Audio["voice"] != "alloy" || call.Audio["format"] != "wav" {
			t.Fatalf("routed provider request %d = %+v", index+1, call)
		}
	}
	if len(authorizations) != 2 || authorizations[0] != "Bearer alternate-test-key" || authorizations[1] != "Bearer alternate-test-key" {
		t.Fatalf("replay did not preserve selected provider: authorization headers %v", authorizations)
	}

	history := readReplayTestHistory(t, gateway.URL)
	if len(history) != 2 {
		t.Fatalf("history after replay has %d records, want 2", len(history))
	}
	var replayed *RequestRecord
	for index := range history {
		if history[index].ID != original.ID {
			replayed = &history[index]
		}
	}
	if replayed == nil || replayed.Model != "local-replay" || replayed.Content != "answer at 0.8" || replayed.Usage == nil || replayed.Usage.TotalTokens != 9 || replayed.LatencyMS <= 0 || replayed.EstimatedCostUSD == nil || *replayed.EstimatedCostUSD <= 0 {
		t.Fatalf("replay was not saved as a new history record: %+v", history)
	}
	if *replayed.EstimatedCostUSD == *original.EstimatedCostUSD {
		t.Fatalf("replay cost = %f, original cost = %f, want different estimates", *replayed.EstimatedCostUSD, *original.EstimatedCostUSD)
	}
	if replayResponse.RequestID == "" || replayResponse.RequestID != replayed.ID || replayResponse.RequestID == original.ID {
		t.Fatalf("replay response request ID = %q, history ID = %q", replayResponse.RequestID, replayed.ID)
	}

	newDetail, err := http.Get(gateway.URL + "/api/requests/" + replayed.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer newDetail.Body.Close()
	if newDetail.StatusCode != http.StatusOK {
		t.Fatalf("replayed request detail status = %d", newDetail.StatusCode)
	}
	var newDetailBody struct {
		ReplayRequest completionRequest `json:"replay_request"`
	}
	if err := json.NewDecoder(newDetail.Body).Decode(&newDetailBody); err != nil {
		t.Fatal(err)
	}
	if newDetailBody.ReplayRequest.Model != "local-replay" || len(newDetailBody.ReplayRequest.Messages) != 2 || newDetailBody.ReplayRequest.Messages[1].Content != modified.Messages[1].Content || newDetailBody.ReplayRequest.Temperature != 0.8 {
		t.Fatalf("replayed request detail did not preserve its inputs: %+v", newDetailBody.ReplayRequest)
	}
}

func postReplayTestRequest(t *testing.T, endpoint, body string, provider ...string) struct {
	StatusCode int
	Body       string
	RequestID  string
} {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	if len(provider) != 0 && provider[0] != "" {
		request.Header.Set("X-Router-Provider", provider[0])
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	responseBody, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return struct {
		StatusCode int
		Body       string
		RequestID  string
	}{StatusCode: response.StatusCode, Body: string(responseBody), RequestID: response.Header.Get("X-LLM-Router-Request-ID")}
}

func readReplayTestHistory(t *testing.T, serverURL string) []RequestRecord {
	t.Helper()
	response, err := http.Get(serverURL + "/api/requests?range=all")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("request history status = %d: %s", response.StatusCode, body)
	}
	var history struct {
		Requests []RequestRecord `json:"requests"`
	}
	if err := json.NewDecoder(response.Body).Decode(&history); err != nil {
		t.Fatal(err)
	}
	return history.Requests
}
