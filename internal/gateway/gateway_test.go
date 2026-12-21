package gateway

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/gateway/key_usage"
	model_presets "github.com/zhyzx35607/llm-router-gateway/gateway/model_presets"
	"github.com/zhyzx35607/llm-router-gateway/gateway/provider_health"
	routingpolicies "github.com/zhyzx35607/llm-router-gateway/gateway/routing_policies"
	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
)

func TestDashboardKeyUsageFiltersRealRequestsAndExportsRedactedCSV(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Model string `json:"model"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode upstream request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}],"usage":{"prompt_tokens":4,"completion_tokens":2,"total_tokens":6}}`, request.Model)
	}))
	defer upstream.Close()

	config := testConfig(upstream.URL, "provider-credential")
	config.Providers[0].Models = append(config.Providers[0].Models, ModelConfig{Alias: "second", Model: "second-upstream"})
	server := httptest.NewServer(New(config))
	defer server.Close()

	firstSecret, secondSecret := "first-caller-secret", "second-caller-secret"
	for _, call := range []struct{ secret, model string }{
		{firstSecret, "local"},
		{secondSecret, "second"},
		{firstSecret, "second"},
	} {
		request, err := http.NewRequest(http.MethodPost, server.URL+"/v1/chat/completions", strings.NewReader(fmt.Sprintf(`{"model":%q,"messages":[{"role":"user","content":"hello"}]}`, call.model)))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+call.secret)
		request.Header.Set("Content-Type", "application/json")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("chat request for model %q returned %d", call.model, response.StatusCode)
		}
	}

	keysResponse, err := http.Get(server.URL + "/dashboard/api/key-usage/keys")
	if err != nil {
		t.Fatal(err)
	}
	keysBody, err := io.ReadAll(keysResponse.Body)
	keysResponse.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if keysResponse.StatusCode != http.StatusOK || strings.Contains(string(keysBody), firstSecret) || strings.Contains(string(keysBody), secondSecret) {
		t.Fatalf("key list status or redaction failed: %d %s", keysResponse.StatusCode, keysBody)
	}
	var keyList struct {
		Keys []usage_costs.KeySummary `json:"keys"`
	}
	if err := json.Unmarshal(keysBody, &keyList); err != nil {
		t.Fatal(err)
	}
	requestsByKey := make(map[string]int, len(keyList.Keys))
	for _, key := range keyList.Keys {
		requestsByKey[key.ID] = key.Requests
	}
	firstID, secondID := key_usage.IDFromKey(firstSecret), key_usage.IDFromKey(secondSecret)
	if len(keyList.Keys) != 2 || requestsByKey[firstID] != 2 || requestsByKey[secondID] != 1 {
		t.Fatalf("keys should reflect actual request counts: %+v", keyList.Keys)
	}

	dates := time.Now().UTC().Format("2006-01-02")
	query := url.Values{"key_id": {firstID}, "from": {dates}, "to": {dates}}
	path := "/dashboard/api/key-usage?" + query.Encode()
	detailResponse, err := http.Get(server.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	detailBody, err := io.ReadAll(detailResponse.Body)
	detailResponse.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if detailResponse.StatusCode != http.StatusOK || strings.Contains(string(detailBody), firstSecret) {
		t.Fatalf("key detail status or redaction failed: %d %s", detailResponse.StatusCode, detailBody)
	}
	var detail usage_costs.KeyUsageResult
	if err := json.Unmarshal(detailBody, &detail); err != nil {
		t.Fatal(err)
	}
	modelRequests := make(map[string]int, len(detail.Models))
	for _, model := range detail.Models {
		modelRequests[model.Model] = model.Requests
	}
	if detail.Requests != 2 || len(detail.Daily) != 1 || detail.Daily[0].Requests != 2 || modelRequests["local"] != 1 || modelRequests["second"] != 1 || len(detail.Records) != 2 {
		t.Fatalf("key detail should match its two filtered requests: %+v", detail)
	}

	csvResponse, err := http.Get(server.URL + "/dashboard/api/key-usage/export.csv?" + query.Encode())
	if err != nil {
		t.Fatal(err)
	}
	csvBody, err := io.ReadAll(csvResponse.Body)
	csvResponse.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if csvResponse.StatusCode != http.StatusOK || strings.Contains(string(csvBody), firstSecret) {
		t.Fatalf("CSV status or redaction failed: %d %s", csvResponse.StatusCode, csvBody)
	}
	rows, err := csv.NewReader(strings.NewReader(string(csvBody))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[0][0] != "请求 ID" {
		t.Fatalf("CSV should contain a header and the two filtered requests: %q", rows)
	}
	csvModels, csvIDs := make(map[string]int), make(map[string]bool)
	for _, row := range rows[1:] {
		csvIDs[row[0]] = true
		csvModels[row[3]]++
		if row[2] != key_usage.Label(firstID) {
			t.Fatalf("CSV key label is not pseudonymous: %q", row[2])
		}
	}
	if csvModels["local"] != 1 || csvModels["second"] != 1 || len(csvIDs) != len(detail.Records) {
		t.Fatalf("CSV rows do not match detail records: %q", rows)
	}
}

func TestDashboardProviderHealthOnlyProbesOnExplicitCheck(t *testing.T) {
	var upstreamChecks atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		upstreamChecks.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":[{"id":"upstream-model"}]}`)
	}))
	defer upstream.Close()

	server := httptest.NewServer(New(testConfig(upstream.URL, "upstream-secret")))
	defer server.Close()

	getReport := func(method, path string) provider_health.Report {
		t.Helper()
		request, err := http.NewRequest(method, server.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(response.Body)
			t.Fatalf("%s %s returned %d: %s", method, path, response.StatusCode, body)
		}
		var report provider_health.Report
		if err := json.NewDecoder(response.Body).Decode(&report); err != nil {
			t.Fatal(err)
		}
		return report
	}

	initial := getReport(http.MethodGet, "/dashboard/api/provider-health")
	if upstreamChecks.Load() != 0 || len(initial.Providers) != 0 {
		t.Fatalf("initial status read must not probe upstream: checks=%d report=%+v", upstreamChecks.Load(), initial)
	}

	checked := getReport(http.MethodPost, "/dashboard/api/provider-health/check")
	if upstreamChecks.Load() != 1 || len(checked.Providers) != 1 || checked.Providers[0].Status != "healthy" {
		t.Fatalf("explicit check should probe and report the provider: checks=%d report=%+v", upstreamChecks.Load(), checked)
	}

	cached := getReport(http.MethodGet, "/dashboard/api/provider-health")
	if upstreamChecks.Load() != 1 || len(cached.Providers) != 1 || cached.Providers[0].Status != "healthy" {
		t.Fatalf("status read should return cached result without probing again: checks=%d report=%+v", upstreamChecks.Load(), cached)
	}
}

func TestDashboardProjectUsageMatchesTokensFromChatResponses(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode upstream request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if len(request.Messages) != 1 {
			t.Errorf("upstream messages = %+v", request.Messages)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var tokens int
		if _, err := fmt.Sscanf(request.Messages[0].Content, "tokens:%d", &tokens); err != nil {
			t.Errorf("parse requested token total %q: %v", request.Messages[0].Content, err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"choices":[{"message":{"content":"ok"}}],"usage":{"prompt_tokens":1,"completion_tokens":%d,"total_tokens":%d}}`, tokens-1, tokens)
	}))
	defer upstream.Close()

	server := httptest.NewServer(New(testConfig(upstream.URL, "test-key")))
	defer server.Close()

	type projectTotals struct {
		requests int
		tokens   int
	}
	want := map[string]projectTotals{
		"Alpha": {},
		"Beta":  {},
		"未分类":   {},
	}
	for _, call := range []struct {
		project string
		tokens  int
	}{
		{project: "Alpha", tokens: 5},
		{project: "Alpha", tokens: 7},
		{project: "Beta", tokens: 11},
		{tokens: 13},
	} {
		body := fmt.Sprintf(`{"model":"local","messages":[{"role":"user","content":"tokens:%d"}]}`, call.tokens)
		request, err := http.NewRequest(http.MethodPost, server.URL+"/v1/chat/completions", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer test-key")
		request.Header.Set("Content-Type", "application/json")
		if call.project != "" {
			request.Header.Set("X-Project", call.project)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		var responseBody struct {
			Usage struct {
				TotalTokens *int `json:"total_tokens"`
			} `json:"usage"`
		}
		decodeErr := json.NewDecoder(response.Body).Decode(&responseBody)
		response.Body.Close()
		if decodeErr != nil {
			t.Fatalf("decode chat response: %v", decodeErr)
		}
		if response.StatusCode != http.StatusOK || responseBody.Usage.TotalTokens == nil || *responseBody.Usage.TotalTokens != call.tokens {
			t.Fatalf("chat response status=%d usage=%+v, want %d tokens", response.StatusCode, responseBody.Usage, call.tokens)
		}
		project := call.project
		if project == "" {
			project = "未分类"
		}
		totals := want[project]
		totals.requests++
		totals.tokens += *responseBody.Usage.TotalTokens
		want[project] = totals
	}

	date := time.Now().UTC().Format("2006-01-02")
	for project, expected := range want {
		query := url.Values{"from": {date}, "to": {date}, "project": {project}}
		response, err := http.Get(server.URL + "/dashboard/api/project-usage?" + query.Encode())
		if err != nil {
			t.Fatal(err)
		}
		var result struct {
			Summary struct {
				Requests    int   `json:"requests"`
				TotalTokens int64 `json:"total_tokens"`
			} `json:"summary"`
		}
		decodeErr := json.NewDecoder(response.Body).Decode(&result)
		response.Body.Close()
		if decodeErr != nil {
			t.Fatalf("decode project usage for %q: %v", project, decodeErr)
		}
		if response.StatusCode != http.StatusOK || result.Summary.Requests != expected.requests || result.Summary.TotalTokens != int64(expected.tokens) {
			t.Errorf("project usage for %q = status %d requests=%d tokens=%d, want requests=%d tokens=%d", project, response.StatusCode, result.Summary.Requests, result.Summary.TotalTokens, expected.requests, expected.tokens)
		}
	}
}

func TestModelAliasRoutesNonStreamingRequestAndRecordsUsage(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("upstream path = %q", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("authorization header = %q", r.Header.Get("Authorization"))
		}
		var request struct {
			Model    string `json:"model"`
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode upstream request: %v", err)
		}
		if request.Model != "upstream-model" {
			t.Errorf("upstream model = %q", request.Model)
		}
		if len(request.Messages) != 1 || request.Messages[0].Content != "hello" {
			t.Errorf("text-only message changed: %+v", request.Messages)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"content":"hello"}}],"usage":{"prompt_tokens":2,"completion_tokens":1,"total_tokens":3}}`)
	}))
	defer upstream.Close()
	server := httptest.NewServer(New(testConfig(upstream.URL, "test-key")))
	defer server.Close()

	models, err := http.Get(server.URL + "/v1/models")
	if err != nil {
		t.Fatal(err)
	}
	defer models.Body.Close()
	var modelList struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(models.Body).Decode(&modelList); err != nil {
		t.Fatal(err)
	}
	if len(modelList.Data) != 1 || modelList.Data[0].ID != "local" {
		t.Fatalf("model aliases = %+v", modelList.Data)
	}

	response, err := http.Post(server.URL+"/v1/chat/completions", "application/json", strings.NewReader(`{"model":"local","messages":[{"role":"user","content":"hello"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	responseBody, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK || !strings.Contains(string(responseBody), `"content":"hello"`) {
		t.Fatalf("chat response = %d %s", response.StatusCode, responseBody)
	}

	requests, err := http.Get(server.URL + "/api/requests")
	if err != nil {
		t.Fatal(err)
	}
	defer requests.Body.Close()
	var history struct {
		Requests []RequestRecord `json:"requests"`
	}
	if err := json.NewDecoder(requests.Body).Decode(&history); err != nil {
		t.Fatal(err)
	}
	if len(history.Requests) != 1 || history.Requests[0].Content != "hello" {
		t.Fatalf("request history = %+v", history.Requests)
	}
	if history.Requests[0].Usage == nil || history.Requests[0].Usage.TotalTokens != 3 {
		t.Fatalf("reported usage = %+v", history.Requests[0].Usage)
	}
	if strings.Contains(history.Requests[0].Upstream, "test-key") {
		t.Fatalf("upstream metadata exposed a credential: %q", history.Requests[0].Upstream)
	}
}

func TestAudioTranscriptionRouteHonorsProviderAndConfiguredKey(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/audio/transcriptions" {
			t.Errorf("upstream path = %q", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer selected-transcription-key" {
			t.Errorf("authorization header = %q", r.Header.Get("Authorization"))
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("parse upstream multipart form: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.FormValue("model") != "selected-whisper-upstream" || r.FormValue("language") != "zh" {
			t.Errorf("upstream fields = model %q, language %q", r.FormValue("model"), r.FormValue("language"))
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			t.Errorf("upstream audio file: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		defer file.Close()
		audio, err := io.ReadAll(file)
		if err != nil || string(audio) != "recorded phrase" {
			t.Errorf("upstream audio = %q, error = %v", audio, err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"text":"转写结果"}`)
	}))
	defer upstream.Close()

	config := testConfig(upstream.URL, "transcription-key")
	config.Providers[0].Models[0].Model = "whisper-upstream"
	config.Providers = append(config.Providers, Provider{
		Name:    "selected-transcription-provider",
		BaseURL: upstream.URL + "/v1",
		APIKey:  "selected-transcription-key",
		Models:  []ModelConfig{{Alias: "local", Model: "selected-whisper-upstream"}},
	})
	server := httptest.NewServer(New(config))
	defer server.Close()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile("file", "sample.wav")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte("recorded phrase")); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("model", "local"); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("language", "zh"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, server.URL+"/v1/audio/transcriptions", &body)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.Header.Set("X-Router-Provider", "selected-transcription-provider")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	responseBody, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK || string(responseBody) != `{"text":"转写结果"}` {
		t.Fatalf("transcription response = %d %s", response.StatusCode, responseBody)
	}
}

func TestSpeechRouteFiltersUnsupportedFallbackAndHonorsProviderHeader(t *testing.T) {
	var defaultCalls, selectedCalls, unsupportedCalls atomic.Int32
	defaultProvider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		defaultCalls.Add(1)
		http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
	}))
	defer defaultProvider.Close()
	selectedProvider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		selectedCalls.Add(1)
		var input struct {
			Model string `json:"model"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Errorf("decode speech request: %v", err)
		}
		if input.Model != "selected-tts" {
			t.Errorf("upstream model = %q", input.Model)
		}
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write([]byte("ID3sample"))
	}))
	defer selectedProvider.Close()
	unsupportedProvider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		unsupportedCalls.Add(1)
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write([]byte("ID3sample"))
	}))
	defer unsupportedProvider.Close()

	config := Config{
		Providers: []Provider{
			{Name: "default", BaseURL: defaultProvider.URL + "/v1", Models: []ModelConfig{{Alias: "tts", Model: "default-tts", Capabilities: provider_health.Capabilities{Speech: true}}}},
			{Name: "selected", BaseURL: selectedProvider.URL + "/v1", Models: []ModelConfig{{Alias: "tts", Model: "selected-tts", Capabilities: provider_health.Capabilities{Speech: true}}}},
			{Name: "unsupported", BaseURL: unsupportedProvider.URL + "/v1", Models: []ModelConfig{{Alias: "tts", Model: "chat-only"}}},
		},
		RoutingProfiles: []routingpolicies.Profile{{Name: "speech", ModelPriorities: []string{"tts"}}},
	}
	server := httptest.NewServer(New(config))
	defer server.Close()

	postSpeech := func(provider, profile string) *http.Response {
		t.Helper()
		request, err := http.NewRequest(http.MethodPost, server.URL+"/v1/audio/speech", strings.NewReader(`{"model":"tts","input":"你好。","voice":"coral"}`))
		if err != nil {
			t.Fatal(err)
		}
		if provider != "" {
			request.Header.Set("X-Router-Provider", provider)
		}
		if profile != "" {
			request.Header.Set("X-Router-Profile", profile)
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		return response
	}

	response := postSpeech("", "speech")
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK || string(body) != "ID3sample" {
		t.Fatalf("profile speech response = %d %q", response.StatusCode, body)
	}
	if defaultCalls.Load() != 1 || selectedCalls.Load() != 1 || unsupportedCalls.Load() != 0 {
		t.Fatalf("profile route calls = default %d, selected %d, unsupported %d", defaultCalls.Load(), selectedCalls.Load(), unsupportedCalls.Load())
	}

	response = postSpeech("selected", "")
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("provider-selected speech response = %s", response.Status)
	}
	if defaultCalls.Load() != 1 || selectedCalls.Load() != 2 || unsupportedCalls.Load() != 0 {
		t.Fatalf("explicit provider calls = default %d, selected %d, unsupported %d", defaultCalls.Load(), selectedCalls.Load(), unsupportedCalls.Load())
	}
}

func TestStreamPlaygroundIsMountedAtGatewayRoot(t *testing.T) {
	server := httptest.NewServer(New(testConfig("http://127.0.0.1:1", "")))
	defer server.Close()

	for _, test := range []struct {
		path        string
		contentType string
	}{
		{path: "/stream-playground", contentType: "text/html"},
		{path: "/stream-playground/", contentType: "text/html"},
		{path: "/stream-playground/app.js", contentType: "text/javascript"},
		{path: "/stream-playground/app.css", contentType: "text/css"},
	} {
		t.Run(test.path, func(t *testing.T) {
			response, err := http.Get(server.URL + test.path)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			if response.StatusCode != http.StatusOK || !strings.HasPrefix(response.Header.Get("Content-Type"), test.contentType) {
				body, _ := io.ReadAll(response.Body)
				t.Fatalf("stream playground response = %d, %q, %s", response.StatusCode, response.Header.Get("Content-Type"), body)
			}
		})
	}
}

func TestVisionImageContentPassesThroughAndStreamsText(t *testing.T) {
	var forwarded map[string]json.RawMessage
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&forwarded); err != nil {
			t.Errorf("decode upstream request: %v", err)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"A red mug is beside a note.\"}}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()

	config := testConfig(upstream.URL, "")
	config.Providers[0].Models[0].Capabilities.Vision = true
	server := httptest.NewServer(New(config))
	defer server.Close()

	const requestBody = `{"model":"local","stream":true,"messages":[{"role":"user","content":[{"type":"text","text":"What is in this picture?"},{"type":"image_url","image_url":{"url":"data:image/png;base64,aGVsbG8=","detail":"auto"}}]}]}`
	response, err := http.Post(server.URL+"/v1/chat/completions", "application/json", strings.NewReader(requestBody))
	if err != nil {
		t.Fatal(err)
	}
	responseBody, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK || !strings.Contains(string(responseBody), "A red mug is beside a note.") {
		t.Fatalf("vision stream response = %d %s", response.StatusCode, responseBody)
	}

	var forwardedMessages []struct {
		Content []struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			ImageURL struct {
				URL    string `json:"url"`
				Detail string `json:"detail"`
			} `json:"image_url"`
		} `json:"content"`
	}
	if err := json.Unmarshal(forwarded["messages"], &forwardedMessages); err != nil {
		t.Fatal(err)
	}
	if len(forwardedMessages) != 1 || len(forwardedMessages[0].Content) != 2 {
		t.Fatalf("forwarded multimodal message = %+v", forwardedMessages)
	}
	image := forwardedMessages[0].Content[1]
	if image.Type != "image_url" || image.ImageURL.URL != "data:image/png;base64,aGVsbG8=" || image.ImageURL.Detail != "auto" {
		t.Fatalf("forwarded image content changed: %+v", image)
	}
	var model string
	if err := json.Unmarshal(forwarded["model"], &model); err != nil || model != "upstream-model" {
		t.Fatalf("upstream model = %q, error %v", model, err)
	}

	modelsResponse, err := http.Get(server.URL + "/v1/models")
	if err != nil {
		t.Fatal(err)
	}
	defer modelsResponse.Body.Close()
	var models struct {
		Data []struct {
			ID           string                       `json:"id"`
			Capabilities provider_health.Capabilities `json:"capabilities"`
		} `json:"data"`
	}
	if err := json.NewDecoder(modelsResponse.Body).Decode(&models); err != nil {
		t.Fatal(err)
	}
	if len(models.Data) != 1 || models.Data[0].ID != "local" || !models.Data[0].Capabilities.Vision {
		t.Fatalf("configured model capabilities = %+v", models.Data)
	}
}

func TestStreamRecordsFirstContentAndOutputDuration(t *testing.T) {
	const preamble = ": keep-alive\n\ndata: {\"choices\":[{\"delta\":{\"role\":\"assistant\"}}]}\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"\"}}]}\n\n"
	const content = "data: {\"choices\":[{\"delta\":{\"content\":\"hello\"}}]}\n\n"
	const done = "data: [DONE]\n\n"
	const contentStream = preamble + content + done
	const emptyStream = preamble + done
	var upstreamCalls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		if upstreamCalls.Add(1) == 1 {
			_, _ = io.WriteString(w, preamble)
			w.(http.Flusher).Flush()
			time.Sleep(60 * time.Millisecond)
			_, _ = io.WriteString(w, content)
			w.(http.Flusher).Flush()
			time.Sleep(40 * time.Millisecond)
			_, _ = io.WriteString(w, done)
			return
		}
		_, _ = io.WriteString(w, emptyStream)
	}))
	defer upstream.Close()

	server := httptest.NewServer(New(testConfig(upstream.URL, "")))
	defer server.Close()

	for _, expected := range []string{contentStream, emptyStream} {
		response, err := http.Post(server.URL+"/v1/chat/completions", "application/json", strings.NewReader(`{"model":"local","stream":true,"messages":[{"role":"user","content":"hello"}]}`))
		if err != nil {
			t.Fatal(err)
		}
		body, readErr := io.ReadAll(response.Body)
		response.Body.Close()
		if readErr != nil {
			t.Fatal(readErr)
		}
		if response.StatusCode != http.StatusOK || string(body) != expected {
			t.Fatalf("stream response = status %d, body %q; want %q", response.StatusCode, body, expected)
		}
	}

	historyResponse, err := http.Get(server.URL + "/api/requests?range=all")
	if err != nil {
		t.Fatal(err)
	}
	defer historyResponse.Body.Close()
	var history struct {
		Requests []RequestRecord `json:"requests"`
	}
	if err := json.NewDecoder(historyResponse.Body).Decode(&history); err != nil {
		t.Fatal(err)
	}
	if historyResponse.StatusCode != http.StatusOK || len(history.Requests) != 2 {
		t.Fatalf("request history status=%d requests=%+v", historyResponse.StatusCode, history.Requests)
	}
	var contentRecord, emptyRecord *RequestRecord
	for index := range history.Requests {
		record := &history.Requests[index]
		if record.Content == "hello" {
			contentRecord = record
		} else {
			emptyRecord = record
		}
	}
	if contentRecord == nil || contentRecord.FirstTokenMS == nil || *contentRecord.FirstTokenMS < 30 || *contentRecord.FirstTokenMS > contentRecord.LatencyMS {
		t.Fatalf("first content timing = %+v, want content latency after the delayed preamble", contentRecord)
	}
	if contentRecord.OutputDurationMS == nil || *contentRecord.OutputDurationMS < 20 || *contentRecord.OutputDurationMS >= contentRecord.LatencyMS {
		t.Fatalf("post-content output duration = %+v, want time distinct from total latency", contentRecord)
	}
	if emptyRecord == nil || emptyRecord.FirstTokenMS != nil || emptyRecord.OutputDurationMS != nil {
		t.Fatalf("role-only stream should not have content timing: %+v", emptyRecord)
	}
}

func TestModelPresetRoutesWithDefaultsAndPreservesOverrides(t *testing.T) {
	var forwarded []map[string]json.RawMessage
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Errorf("decode upstream request: %v", err)
		}
		var model string
		_ = json.Unmarshal(input["model"], &model)
		if model != "upstream-model" {
			t.Errorf("upstream model = %q", model)
		}
		forwarded = append(forwarded, input)
		writeTestCompletion(w, "preset")
	}))
	defer upstream.Close()

	config := testConfig(upstream.URL, "")
	config.PresetStore = model_presets.NewMemory()
	server := httptest.NewServer(New(config))
	defer server.Close()

	created, err := http.Post(server.URL+"/dashboard/api/model-presets", "application/json", strings.NewReader(`{"name":"writing-fast","provider":"test-upstream","model":"local","temperature":0.7,"max_tokens":80,"system_prompt":"Answer clearly.\nKeep it brief."}`))
	if err != nil {
		t.Fatal(err)
	}
	if created.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(created.Body)
		created.Body.Close()
		t.Fatalf("create preset returned %d: %s", created.StatusCode, body)
	}
	var createdPreset struct {
		SystemPrompt string `json:"system_prompt"`
	}
	if err := json.NewDecoder(created.Body).Decode(&createdPreset); err != nil {
		created.Body.Close()
		t.Fatal(err)
	}
	created.Body.Close()
	if createdPreset.SystemPrompt != "Answer clearly.\nKeep it brief." {
		t.Fatalf("created preset system prompt = %q", createdPreset.SystemPrompt)
	}

	post := func(body string) {
		t.Helper()
		response, err := http.Post(server.URL+"/v1/chat/completions", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		io.Copy(io.Discard, response.Body)
		response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("completion returned %d", response.StatusCode)
		}
	}
	post(`{"model":"writing-fast","messages":[{"role":"user","content":"hello"}]}`)
	post(`{"model":"writing-fast","messages":[{"role":"user","content":"hello again"}],"temperature":0.2,"max_completion_tokens":12}`)
	post(`{"model":"local","messages":[]}`)

	if len(forwarded) != 3 {
		t.Fatalf("upstream calls = %d, want 3", len(forwarded))
	}
	if got := forwarded[0]; string(got["temperature"]) != "0.7" || string(got["max_tokens"]) != "80" {
		t.Fatalf("preset defaults = temperature %s, max_tokens %s", got["temperature"], got["max_tokens"])
	}
	var firstMessages []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal(forwarded[0]["messages"], &firstMessages); err != nil {
		t.Fatal(err)
	}
	if len(firstMessages) != 2 || firstMessages[0].Role != "system" || firstMessages[0].Content != "Answer clearly.\nKeep it brief." || firstMessages[1].Role != "user" {
		t.Fatalf("preset system prompt mapping = %#v", firstMessages)
	}
	if got := forwarded[1]; string(got["temperature"]) != "0.2" || string(got["max_completion_tokens"]) != "12" {
		t.Fatalf("explicit preset overrides = %#v", got)
	}
	if _, exists := forwarded[1]["max_tokens"]; exists {
		t.Fatal("preset default max_tokens replaced explicit max_completion_tokens")
	}
	if got := forwarded[2]; string(got["model"]) != `"upstream-model"` {
		t.Fatalf("direct alias route changed: %s", got["model"])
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
	if len(history.Requests) != 3 || history.Requests[0].RequestedModel != "local" || history.Requests[2].RequestedModel != "writing-fast" || history.Requests[2].UpstreamModel != "upstream-model" {
		t.Fatalf("request records = %+v", history.Requests)
	}
}

func TestStreamingContentAndUsageAppearInRequestHistory(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Stream        bool `json:"stream"`
			StreamOptions struct {
				IncludeUsage bool `json:"include_usage"`
			} `json:"stream_options"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode stream request: %v", err)
		}
		if !request.Stream || !request.StreamOptions.IncludeUsage {
			t.Errorf("upstream stream options = stream %t, include_usage %t", request.Stream, request.StreamOptions.IncludeUsage)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"rain\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"bow\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":4,\"completion_tokens\":2,\"total_tokens\":6}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()
	server := httptest.NewServer(New(testConfig(upstream.URL, "")))
	defer server.Close()

	response, err := http.Post(server.URL+"/v1/chat/completions", "application/json", strings.NewReader(`{"model":"local","messages":[],"stream":true}`))
	if err != nil {
		t.Fatal(err)
	}
	streamBody, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != "text/event-stream" || !strings.Contains(string(streamBody), `"content":"rain"`) || !strings.Contains(string(streamBody), `"content":"bow"`) || !strings.Contains(string(streamBody), `"total_tokens":6`) || !strings.Contains(string(streamBody), "data: [DONE]") {
		t.Fatalf("stream response = %d %s", response.StatusCode, streamBody)
	}
	if response.Header.Get("X-LLM-Router-Requested-Model") != "local" || response.Header.Get("X-LLM-Router-Model") != "local" || response.Header.Get("X-LLM-Router-Provider") != "test-upstream" || response.Header.Get("X-LLM-Router-Upstream-Model") != "upstream-model" {
		t.Fatalf("stream route headers = requested %q, model %q, provider %q, upstream model %q",
			response.Header.Get("X-LLM-Router-Requested-Model"), response.Header.Get("X-LLM-Router-Model"), response.Header.Get("X-LLM-Router-Provider"), response.Header.Get("X-LLM-Router-Upstream-Model"))
	}

	requests, err := http.Get(server.URL + "/api/requests")
	if err != nil {
		t.Fatal(err)
	}
	defer requests.Body.Close()
	var history struct {
		Requests []RequestRecord `json:"requests"`
	}
	if err := json.NewDecoder(requests.Body).Decode(&history); err != nil {
		t.Fatal(err)
	}
	if len(history.Requests) != 1 || history.Requests[0].Content != "rainbow" {
		t.Fatalf("stream request history = %+v", history.Requests)
	}
	if request := history.Requests[0]; request.RequestedModel != "local" || request.Model != "local" || request.Provider != "test-upstream" || request.UpstreamModel != "upstream-model" {
		t.Fatalf("stream route history = %+v", request)
	}
	if requestID := response.Header.Get("X-LLM-Router-Request-ID"); requestID == "" || requestID != history.Requests[0].ID {
		t.Fatalf("stream response request ID = %q, history ID = %q", requestID, history.Requests[0].ID)
	}
	if history.Requests[0].Usage == nil || history.Requests[0].Usage.TotalTokens != 6 {
		t.Fatalf("stream usage = %+v", history.Requests[0].Usage)
	}
	if len(history.Requests[0].Attempts) != 1 || history.Requests[0].Attempts[0].Outcome != "completed" {
		t.Fatalf("completed stream attempts = %+v", history.Requests[0].Attempts)
	}
}

func TestStreamingUpstreamInterruptionPreservesPartialContentAsFailed(t *testing.T) {
	const partialEvent = "data: {\"choices\":[{\"delta\":{\"content\":\"partial answer\"}}]}\n\n"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, partialEvent)
		w.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	}))
	defer upstream.Close()
	server := httptest.NewServer(New(testConfig(upstream.URL, "")))
	defer server.Close()

	chatRequest, err := http.NewRequest(http.MethodPost, server.URL+"/v1/chat/completions", strings.NewReader(`{"model":"local","messages":[],"stream":true}`))
	if err != nil {
		t.Fatal(err)
	}
	chatRequest.Header.Set("Content-Type", "application/json")
	chatRequest.Header.Set("X-Gateway-Trial-Diagnostics", "1")
	response, err := http.DefaultClient.Do(chatRequest)
	if err != nil {
		t.Fatal(err)
	}
	body, readErr := io.ReadAll(response.Body)
	response.Body.Close()
	if readErr != nil {
		t.Fatalf("read partial downstream stream: %v", readErr)
	}
	if response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != "text/event-stream" || !strings.Contains(string(body), partialEvent) || strings.Contains(string(body), "data: [DONE]") {
		t.Fatalf("partial stream response status=%d content type=%q body=%q", response.StatusCode, response.Header.Get("Content-Type"), body)
	}
	if response.Header.Get("X-LLM-Router-Model") != "local" || response.Header.Get("X-LLM-Router-Provider") != "test-upstream" {
		t.Fatalf("stream route headers model=%q provider=%q", response.Header.Get("X-LLM-Router-Model"), response.Header.Get("X-LLM-Router-Provider"))
	}
	encodedDiagnostics := response.Header.Get("X-Gateway-Trial-Route-Details")
	decodedDiagnostics, err := base64.RawURLEncoding.DecodeString(encodedDiagnostics)
	if err != nil {
		t.Fatalf("decode interrupted stream diagnostics: %v", err)
	}
	var diagnostics []routeDiagnostic
	if err := json.Unmarshal(decodedDiagnostics, &diagnostics); err != nil {
		t.Fatalf("decode interrupted stream diagnostics JSON: %v", err)
	}
	if len(diagnostics) != 1 || diagnostics[0].Result != "streaming" {
		t.Fatalf("interrupted stream diagnostics = %+v", diagnostics)
	}

	historyResponse, err := http.Get(server.URL + "/api/requests?range=all")
	if err != nil {
		t.Fatal(err)
	}
	defer historyResponse.Body.Close()
	var history struct {
		Requests []RequestRecord `json:"requests"`
	}
	if err := json.NewDecoder(historyResponse.Body).Decode(&history); err != nil {
		t.Fatal(err)
	}
	if historyResponse.StatusCode != http.StatusOK || len(history.Requests) != 1 {
		t.Fatalf("request history status=%d requests=%+v", historyResponse.StatusCode, history.Requests)
	}
	request := history.Requests[0]
	if request.Status != "failed" || request.Content != "partial answer" || len(request.Attempts) != 1 {
		t.Fatalf("interrupted stream record = %+v", request)
	}
	if attempt := request.Attempts[0]; attempt.Outcome != "failed" || attempt.Reason != "上游响应读取失败" || attempt.StatusCode != http.StatusOK {
		t.Fatalf("interrupted stream attempt = %+v", attempt)
	}
}

func TestStreamingUpstreamIncompleteFinalEventIsFailed(t *testing.T) {
	for _, test := range []struct {
		name string
		tail string
	}{
		{name: "partial line", tail: "data: [DONE]"},
		{name: "missing event delimiter", tail: "data: [DONE]\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"answer\"}}]}\n\n")
				_, _ = io.WriteString(w, test.tail)
			}))
			defer upstream.Close()
			server := httptest.NewServer(New(testConfig(upstream.URL, "")))
			defer server.Close()

			response, err := http.Post(server.URL+"/v1/chat/completions", "application/json", strings.NewReader(`{"model":"local","messages":[],"stream":true}`))
			if err != nil {
				t.Fatal(err)
			}
			_, readErr := io.Copy(io.Discard, response.Body)
			response.Body.Close()
			if readErr != nil {
				t.Fatalf("read downstream stream: %v", readErr)
			}

			historyResponse, err := http.Get(server.URL + "/api/requests?range=all")
			if err != nil {
				t.Fatal(err)
			}
			defer historyResponse.Body.Close()
			var history struct {
				Requests []RequestRecord `json:"requests"`
			}
			if err := json.NewDecoder(historyResponse.Body).Decode(&history); err != nil {
				t.Fatal(err)
			}
			if len(history.Requests) != 1 {
				t.Fatalf("request history = %+v", history.Requests)
			}
			request := history.Requests[0]
			if request.Status != "failed" || request.Content != "answer" || len(request.Attempts) != 1 {
				t.Fatalf("partial stream record = %+v", request)
			}
			if attempt := request.Attempts[0]; attempt.Outcome != "failed" || attempt.Reason != "上游响应读取失败" {
				t.Fatalf("partial stream attempt = %+v", attempt)
			}
		})
	}
}

func TestStreamingFirstContentLatencyAppearsInRequestHistory(t *testing.T) {
	allowContent := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)
		flusher.Flush()
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"role\":\"assistant\"}}]}\n\n")
		flusher.Flush()
		select {
		case <-allowContent:
		case <-r.Context().Done():
			return
		}
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"first\"}}]}\n\n")
		flusher.Flush()
		time.Sleep(70 * time.Millisecond)
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()
	server := httptest.NewServer(New(testConfig(upstream.URL, "")))
	defer server.Close()

	response, err := http.Post(server.URL+"/v1/chat/completions", "application/json", strings.NewReader(`{"model":"local","messages":[],"stream":true}`))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("stream status = %d", response.StatusCode)
	}

	streamReader := bufio.NewReader(response.Body)
	var metadataEvent strings.Builder
	for {
		line, readErr := streamReader.ReadString('\n')
		if readErr != nil {
			t.Fatalf("read metadata event: %v", readErr)
		}
		metadataEvent.WriteString(line)
		if line == "\n" {
			break
		}
	}
	if !strings.Contains(metadataEvent.String(), `"role":"assistant"`) {
		t.Fatalf("first stream event = %q", metadataEvent.String())
	}
	time.Sleep(70 * time.Millisecond)
	close(allowContent)
	streamBody, err := io.ReadAll(streamReader)
	if err != nil {
		t.Fatalf("read remaining stream: %v", err)
	}
	if !strings.Contains(string(streamBody), `"content":"first"`) || !strings.Contains(string(streamBody), "data: [DONE]") {
		t.Fatalf("remaining stream = %q", streamBody)
	}

	requests, err := http.Get(server.URL + "/api/requests")
	if err != nil {
		t.Fatal(err)
	}
	defer requests.Body.Close()
	var history struct {
		Requests []struct {
			Content      string          `json:"content"`
			LatencyMS    int64           `json:"latency_ms"`
			FirstTokenMS json.RawMessage `json:"first_token_ms"`
		} `json:"requests"`
	}
	if err := json.NewDecoder(requests.Body).Decode(&history); err != nil {
		t.Fatal(err)
	}
	if len(history.Requests) != 1 {
		t.Fatalf("stream request count = %d", len(history.Requests))
	}
	record := history.Requests[0]
	var firstTokenMS int64
	if len(record.FirstTokenMS) == 0 || json.Unmarshal(record.FirstTokenMS, &firstTokenMS) != nil {
		t.Fatalf("stream first_token_ms = %s", record.FirstTokenMS)
	}
	if record.Content != "first" || firstTokenMS < 50 || record.LatencyMS < firstTokenMS+30 {
		t.Fatalf("stream content/timings = %q / first token %dms / total %dms", record.Content, firstTokenMS, record.LatencyMS)
	}
}

func TestStreamingRequestHistoryLeavesTTFTEmptyWithoutText(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"role\":\"assistant\"}}]}\n\n")
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()
	server := httptest.NewServer(New(testConfig(upstream.URL, "")))
	defer server.Close()

	response, err := http.Post(server.URL+"/v1/chat/completions", "application/json", strings.NewReader(`{"model":"local","messages":[],"stream":true}`))
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("stream status = %d", response.StatusCode)
	}

	requests, err := http.Get(server.URL + "/api/requests")
	if err != nil {
		t.Fatal(err)
	}
	defer requests.Body.Close()
	var history struct {
		Requests []struct {
			Content      string          `json:"content"`
			FirstTokenMS json.RawMessage `json:"first_token_ms"`
		} `json:"requests"`
	}
	if err := json.NewDecoder(requests.Body).Decode(&history); err != nil {
		t.Fatal(err)
	}
	if len(history.Requests) != 1 {
		t.Fatalf("stream request count = %d", len(history.Requests))
	}
	record := history.Requests[0]
	if record.Content != "" || len(record.FirstTokenMS) != 0 {
		t.Fatalf("stream content/first_token_ms = %q / %s", record.Content, record.FirstTokenMS)
	}
}

func TestClosingStreamCancelsUpstreamRequest(t *testing.T) {
	upstreamCanceled := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"first\"}}]}\n\n")
		flusher.Flush()
		<-r.Context().Done()
		close(upstreamCanceled)
	}))
	defer upstream.Close()
	server := httptest.NewServer(New(testConfig(upstream.URL, "")))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+"/v1/chat/completions", strings.NewReader(`{"model":"local","messages":[],"stream":true}`))
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(response.Body).ReadString('\n')
	if err != nil || !strings.Contains(line, `"content":"first"`) {
		response.Body.Close()
		t.Fatalf("first streamed event = %q, error %v", line, err)
	}
	cancel()
	_ = response.Body.Close()

	select {
	case <-upstreamCanceled:
	case <-time.After(2 * time.Second):
		t.Fatal("closing the client stream did not cancel the upstream request")
	}
}

func TestRoutingProfilesRecordProviderCostAndFallback(t *testing.T) {
	var failPublic atomic.Bool
	public := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request map[string]json.RawMessage
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode public request: %v", err)
		}
		if _, exists := request["router_profile"]; exists {
			t.Error("router_profile was forwarded to the provider")
		}
		if failPublic.Load() {
			http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
			return
		}
		writeTestCompletion(w, "public")
	}))
	defer public.Close()
	private := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Model string `json:"model"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode private request: %v", err)
		}
		if request.Model != "fast-upstream" && request.Model != "backup-upstream" {
			t.Errorf("private upstream model = %q", request.Model)
		}
		writeTestCompletion(w, "private")
	}))
	defer private.Close()

	config := Config{
		Providers: []Provider{
			{Name: "public", BaseURL: public.URL + "/v1", Models: []ModelConfig{{Alias: "budget", Model: "budget-upstream", InputCostPer1KTokens: costRate(0.1), OutputCostPer1KTokens: costRate(0.2)}}},
			{Name: "private", BaseURL: private.URL + "/v1", Models: []ModelConfig{
				{Alias: "rapid", Model: "fast-upstream", InputCostPer1KTokens: costRate(0.01), OutputCostPer1KTokens: costRate(0.02)},
				{Alias: "budget", Model: "backup-upstream", InputCostPer1KTokens: costRate(0.05), OutputCostPer1KTokens: costRate(0.1)},
			}},
		},
		RoutingProfiles: []routingpolicies.Profile{
			{Name: "cheap", ModelPriorities: []string{"budget", "rapid"}},
			{Name: "fast", ModelPriorities: []string{"rapid", "budget"}},
		},
	}
	server := httptest.NewServer(New(config))
	defer server.Close()

	modelResponse, err := http.Get(server.URL + "/dashboard/api/model-presets/models")
	if err != nil {
		t.Fatal(err)
	}
	var modelPayload struct {
		Models []struct {
			ID       string `json:"id"`
			Provider string `json:"provider"`
		} `json:"models"`
	}
	if err := json.NewDecoder(modelResponse.Body).Decode(&modelPayload); err != nil {
		t.Fatal(err)
	}
	modelResponse.Body.Close()
	if len(modelPayload.Models) != 3 {
		t.Fatalf("dashboard configured model choices = %+v", modelPayload.Models)
	}
	providersForBudget := map[string]bool{}
	for _, model := range modelPayload.Models {
		if model.ID == "budget" {
			providersForBudget[model.Provider] = true
		}
	}
	if !providersForBudget["public"] || !providersForBudget["private"] {
		t.Fatalf("dashboard lost provider choices for a shared alias: %+v", modelPayload.Models)
	}

	postProfileRequest(t, server.URL, `{"model":"budget","router_profile":"fast"}`, "cheap")
	postProfileRequest(t, server.URL, `{"model":"budget","router_profile":"fast"}`, "")
	failPublic.Store(true)
	postProfileRequest(t, server.URL, `{"model":"budget"}`, "cheap")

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
	if response.StatusCode != http.StatusOK || len(history.Requests) != 3 {
		t.Fatalf("history status=%d requests=%+v", response.StatusCode, history.Requests)
	}
	if got := history.Requests[2]; got.Profile != "cheap" || got.Provider != "public" || got.Model != "budget" || got.StatusCode != http.StatusOK || got.EstimatedCostUSD == nil || *got.EstimatedCostUSD <= 0 {
		t.Fatalf("header-selected request = %+v", got)
	}
	if got := history.Requests[1]; got.Profile != "fast" || got.Provider != "private" || got.Model != "rapid" || got.EstimatedCostUSD == nil || *got.EstimatedCostUSD <= 0 {
		t.Fatalf("body-selected request = %+v", got)
	}
	if got := history.Requests[0]; got.Profile != "cheap" || got.Provider != "private" || got.Model != "budget" || !got.Fallback || got.StatusCode != http.StatusOK {
		t.Fatalf("fallback request = %+v", got)
	}
	fallbacks := 0
	for _, request := range history.Requests {
		if request.Fallback {
			fallbacks++
		}
	}
	if fallbacks != 1 {
		t.Fatalf("fallback count = %d, want 1", fallbacks)
	}

	if _, err := time.Parse(time.RFC3339Nano, history.Requests[0].CreatedAt); err != nil {
		t.Fatalf("request timestamp = %q: %v", history.Requests[0].CreatedAt, err)
	}
}

func TestConfiguredModelFallbackRetriesOnlyTransientFailures(t *testing.T) {
	var preferredCalls, backupCalls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Model    string `json:"model"`
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode upstream request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if len(request.Messages) != 1 {
			t.Errorf("upstream request messages = %+v", request.Messages)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch request.Model {
		case "primary-model":
			preferredCalls.Add(1)
			switch request.Messages[0].Content {
			case "unavailable":
				w.WriteHeader(http.StatusServiceUnavailable)
			case "timeout":
				w.WriteHeader(http.StatusRequestTimeout)
			case "invalid":
				w.WriteHeader(http.StatusBadRequest)
			default:
				writeTestCompletion(w, "preferred")
			}
		case "backup-model":
			backupCalls.Add(1)
			writeTestCompletion(w, "backup")
		default:
			t.Errorf("upstream model = %q", request.Model)
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer upstream.Close()

	config := Config{Providers: []Provider{
		{Name: "primary-provider", BaseURL: upstream.URL + "/v1", Models: []ModelConfig{{Alias: "preferred", Model: "primary-model", FallbackModels: []string{"backup"}}}},
		{Name: "backup-provider", BaseURL: upstream.URL + "/v1", Models: []ModelConfig{{Alias: "backup", Model: "backup-model"}}},
	}}
	server := httptest.NewServer(New(config))
	defer server.Close()

	for _, testCase := range []struct {
		content  string
		status   int
		fallback string
		response string
	}{
		{content: "healthy", status: http.StatusOK, fallback: "false", response: "preferred"},
		{content: "unavailable", status: http.StatusOK, fallback: "true", response: "backup"},
		{content: "timeout", status: http.StatusOK, fallback: "true", response: "backup"},
		{content: "invalid", status: http.StatusBadRequest, fallback: "false"},
	} {
		body := fmt.Sprintf(`{"model":"preferred","messages":[{"role":"user","content":%q}]}`, testCase.content)
		response, err := http.Post(server.URL+"/v1/chat/completions", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		responseBody, readErr := io.ReadAll(response.Body)
		response.Body.Close()
		if readErr != nil {
			t.Fatal(readErr)
		}
		if response.StatusCode != testCase.status || response.Header.Get("X-LLM-Router-Fallback") != testCase.fallback || !strings.Contains(string(responseBody), testCase.response) {
			t.Errorf("%s request = status %d fallback %q body %s", testCase.content, response.StatusCode, response.Header.Get("X-LLM-Router-Fallback"), responseBody)
		}
	}
	if preferredCalls.Load() != 4 || backupCalls.Load() != 2 {
		t.Fatalf("upstream calls = preferred %d, backup %d", preferredCalls.Load(), backupCalls.Load())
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
	if response.StatusCode != http.StatusOK || len(history.Requests) != 4 {
		t.Fatalf("history status=%d requests=%+v", response.StatusCode, history.Requests)
	}
	var preferredSuccess, backupAfter503, backupAfter408, rejected bool
	for _, request := range history.Requests {
		if request.RequestedModel != "preferred" {
			t.Errorf("requested model = %q", request.RequestedModel)
		}
		if request.Fallback {
			fallbackSucceeded := request.Provider == "backup-provider" && request.StatusCode == http.StatusOK
			backupAfter503 = backupAfter503 || fallbackSucceeded && strings.Contains(request.FallbackReason, "503")
			backupAfter408 = backupAfter408 || fallbackSucceeded && strings.Contains(request.FallbackReason, "408")
		} else if request.StatusCode == http.StatusOK {
			preferredSuccess = request.Provider == "primary-provider"
		} else {
			rejected = request.Provider == "primary-provider" && request.StatusCode == http.StatusBadRequest && !request.Fallback
		}
	}
	if !preferredSuccess || !backupAfter503 || !backupAfter408 || !rejected {
		t.Fatalf("request history missing expected preferred, fallback, or non-retryable records: %+v", history.Requests)
	}
}

func TestTrialRouteDiagnosticsAreOptInAndDescribeActualAttempts(t *testing.T) {
	const providerSecret = "provider-key-secret"
	const callerSecret = "caller-key-secret"
	const responseSecret = "upstream-response-secret"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Model    string `json:"model"`
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode upstream request: %v", err)
		}
		if r.Header.Get("Authorization") != "Bearer "+providerSecret {
			t.Errorf("upstream authorization = %q", r.Header.Get("Authorization"))
		}
		if request.Model == "primary-model" {
			if request.Messages[0].Content == "invalid" {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, responseSecret)
				return
			}
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, responseSecret)
			return
		}
		writeTestCompletion(w, "backup")
	}))
	defer upstream.Close()

	config := Config{Providers: []Provider{
		{Name: "primary-provider", BaseURL: upstream.URL + "/v1", APIKey: providerSecret, Models: []ModelConfig{{Alias: "preferred", Model: "primary-model", FallbackModels: []string{"backup"}}}},
		{Name: "backup-provider", BaseURL: upstream.URL + "/v1", APIKey: providerSecret, Models: []ModelConfig{{Alias: "backup", Model: "backup-model"}}},
	}}
	server := httptest.NewServer(New(config))
	defer server.Close()

	makeRequest := func(content string, diagnostics bool) *http.Response {
		t.Helper()
		body := fmt.Sprintf(`{"model":"preferred","messages":[{"role":"user","content":%q}]}`, content)
		request, err := http.NewRequest(http.MethodPost, server.URL+"/v1/chat/completions", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+callerSecret)
		request.Header.Set("Content-Type", "application/json")
		if diagnostics {
			request.Header.Set("X-Gateway-Trial-Diagnostics", "1")
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		return response
	}

	response := makeRequest("retry", true)
	responseBody, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || !strings.Contains(string(responseBody), "backup") {
		t.Fatalf("fallback response status=%d body=%s", response.StatusCode, responseBody)
	}
	encoded := response.Header.Get("X-Gateway-Trial-Route-Details")
	if encoded == "" || strings.Contains(encoded, "=") {
		t.Fatalf("diagnostics header is missing or padded: %q", encoded)
	}
	decoded, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("decode route diagnostics: %v", err)
	}
	var details []routeDiagnostic
	if err := json.Unmarshal(decoded, &details); err != nil {
		t.Fatalf("decode route diagnostics JSON: %v", err)
	}
	if len(details) != 2 {
		t.Fatalf("route diagnostics = %+v, want both actual attempts", details)
	}
	if details[0].Model != "preferred" || details[0].Upstream != "primary-provider" || details[0].UpstreamModel != "primary-model" || details[0].Attempt != 1 || details[0].Result != "failure" || details[0].StatusCode != http.StatusServiceUnavailable || details[0].DurationMS < 0 {
		t.Errorf("primary route diagnostic = %+v", details[0])
	}
	if details[1].Model != "backup" || details[1].Upstream != "backup-provider" || details[1].UpstreamModel != "backup-model" || details[1].Attempt != 2 || details[1].Result != "success" || details[1].StatusCode != http.StatusOK || details[1].DurationMS < 0 {
		t.Errorf("fallback route diagnostic = %+v", details[1])
	}
	for _, secret := range []string{providerSecret, callerSecret, responseSecret, upstream.URL, "Authorization", "Bearer"} {
		if strings.Contains(string(decoded), secret) {
			t.Errorf("diagnostics leaked %q: %s", secret, decoded)
		}
	}

	response = makeRequest("invalid", true)
	response.Body.Close()
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("non-retryable response status = %d", response.StatusCode)
	}
	encoded = response.Header.Get("X-Gateway-Trial-Route-Details")
	decoded, err = base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("decode terminal failure diagnostics: %v", err)
	}
	details = nil
	if err := json.Unmarshal(decoded, &details); err != nil {
		t.Fatalf("decode terminal failure diagnostics JSON: %v", err)
	}
	if len(details) != 1 || details[0].UpstreamModel != "primary-model" || details[0].Result != "failure" || details[0].StatusCode != http.StatusBadRequest || strings.Contains(string(decoded), responseSecret) {
		t.Errorf("terminal failure diagnostics = %s", decoded)
	}

	response = makeRequest("unmarked", false)
	response.Body.Close()
	if response.Header.Get("X-Gateway-Trial-Route-Details") != "" {
		t.Errorf("unmarked request received diagnostics: %q", response.Header.Get("X-Gateway-Trial-Route-Details"))
	}
}

func postProfileRequest(t *testing.T, serverURL, body, profile string) {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, serverURL+"/v1/chat/completions", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	if profile != "" {
		request.Header.Set("X-Router-Profile", profile)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("profile request returned %d", response.StatusCode)
	}
}

func writeTestCompletion(w http.ResponseWriter, provider string) {
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}],"usage":{"prompt_tokens":4,"completion_tokens":2,"total_tokens":6}}`, provider)
}

func costRate(value float64) *float64 {
	return &value
}

func testConfig(upstreamURL, apiKey string) Config {
	return Config{
		Address: ":8080",
		Providers: []Provider{{
			Name:    "test-upstream",
			BaseURL: upstreamURL + "/v1",
			APIKey:  apiKey,
			Models:  []ModelConfig{{Alias: "local", Model: "upstream-model"}},
		}},
	}
}
