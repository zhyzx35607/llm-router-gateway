package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
)

type fallbackRoundTripper func(*http.Request) (*http.Response, error)

func (roundTrip fallbackRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return roundTrip(request)
}

func TestConfiguredModelFallbackRetriesTransportFailure(t *testing.T) {
	unavailable := httptest.NewServer(http.NotFoundHandler())
	preferredURL := unavailable.URL + "/v1"
	unavailable.Close()

	backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Model string `json:"model"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode backup request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if request.Model != "backup-model" {
			t.Errorf("backup received model %q", request.Model)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		writeTestCompletion(w, "backup response")
	}))
	defer backup.Close()

	gateway := httptest.NewServer(New(Config{Providers: []Provider{
		{Name: "preferred-provider", BaseURL: preferredURL, Models: []ModelConfig{{Alias: "preferred", Model: "preferred-model", FallbackModels: []string{"backup"}}}},
		{Name: "backup-provider", BaseURL: backup.URL + "/v1", Models: []ModelConfig{{Alias: "backup", Model: "backup-model"}}},
	}}))
	defer gateway.Close()

	response, err := http.Post(gateway.URL+"/v1/chat/completions", "application/json", strings.NewReader(`{"model":"preferred","messages":[{"role":"user","content":"hello"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	body, readErr := io.ReadAll(response.Body)
	response.Body.Close()
	if readErr != nil {
		t.Fatal(readErr)
	}
	if response.StatusCode != http.StatusOK || response.Header.Get("X-LLM-Router-Model") != "backup" || response.Header.Get("X-LLM-Router-Fallback") != "true" || !strings.Contains(string(body), "backup response") {
		t.Fatalf("response = status %d model %q fallback %q body %s", response.StatusCode, response.Header.Get("X-LLM-Router-Model"), response.Header.Get("X-LLM-Router-Fallback"), body)
	}

	historyResponse, err := http.Get(gateway.URL + "/api/requests?range=all")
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
	if request.RequestedModel != "preferred" || request.Model != "backup" || request.Provider != "backup-provider" || !request.Fallback || request.FallbackReason != "上游网络请求失败" || request.Content != "backup response" {
		t.Fatalf("fallback request record = %+v", request)
	}
	var replayRequest struct {
		Model          string `json:"model"`
		RouterProvider string `json:"router_provider"`
	}
	detailResponse, err := http.Get(gateway.URL + "/api/requests/" + request.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer detailResponse.Body.Close()
	var detail struct {
		ReplayRequest json.RawMessage `json:"replay_request"`
	}
	if err := json.NewDecoder(detailResponse.Body).Decode(&detail); err != nil {
		t.Fatal(err)
	}
	if detailResponse.StatusCode != http.StatusOK {
		t.Fatalf("request detail status = %d", detailResponse.StatusCode)
	}
	if err := json.Unmarshal(detail.ReplayRequest, &replayRequest); err != nil {
		t.Fatalf("decode fallback replay request: %v", err)
	}
	if replayRequest.Model != "preferred" || replayRequest.RouterProvider != "" {
		t.Fatalf("fallback replay request = %+v, want the original model without a pinned fallback provider", replayRequest)
	}
	if len(request.Attempts) != 2 || request.Attempts[0].StatusCode != 0 || request.Attempts[0].Outcome != "failed" || request.Attempts[0].Reason != "上游网络请求失败" {
		t.Fatalf("transport failure attempts = %+v", request.Attempts)
	}
}

func TestConfiguredModelFallbackRetriesStreamReadFailureBeforeResponse(t *testing.T) {
	const preferredDelay, backupDelay = 20 * time.Millisecond, 10 * time.Millisecond
	preferred := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		time.Sleep(preferredDelay)
		panic(http.ErrAbortHandler)
	}))
	defer preferred.Close()

	backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Model string `json:"model"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode backup request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if request.Model != "backup-model" {
			t.Errorf("backup received model %q", request.Model)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"backup stream\"}}]}\n\n")
		w.(http.Flusher).Flush()
		time.Sleep(backupDelay)
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer backup.Close()

	path := filepath.Join(t.TempDir(), "prices.json")
	store, err := usage_costs.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	gateway := httptest.NewServer(New(Config{UsageCostsStore: store, Providers: []Provider{
		{Name: "preferred-provider", BaseURL: preferred.URL + "/v1", Models: []ModelConfig{{Alias: "preferred", Model: "preferred-model", FallbackModels: []string{"backup"}}}},
		{Name: "backup-provider", BaseURL: backup.URL + "/v1", Models: []ModelConfig{{Alias: "backup", Model: "backup-model"}}},
	}}))
	defer gateway.Close()

	response, err := http.Post(gateway.URL+"/v1/chat/completions", "application/json", strings.NewReader(`{"model":"preferred","stream":true,"messages":[{"role":"user","content":"hello"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	body, readErr := io.ReadAll(response.Body)
	response.Body.Close()
	if readErr != nil {
		t.Fatal(readErr)
	}
	if response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != "text/event-stream" || response.Header.Get("X-LLM-Router-Requested-Model") != "preferred" || response.Header.Get("X-LLM-Router-Model") != "backup" || response.Header.Get("X-LLM-Router-Provider") != "backup-provider" || response.Header.Get("X-LLM-Router-Upstream-Model") != "backup-model" || response.Header.Get("X-LLM-Router-Fallback") != "true" || !strings.Contains(string(body), "backup stream") {
		t.Fatalf("response = status %d content type %q requested model %q model %q provider %q upstream model %q fallback %q body %s",
			response.StatusCode, response.Header.Get("Content-Type"), response.Header.Get("X-LLM-Router-Requested-Model"), response.Header.Get("X-LLM-Router-Model"), response.Header.Get("X-LLM-Router-Provider"), response.Header.Get("X-LLM-Router-Upstream-Model"), response.Header.Get("X-LLM-Router-Fallback"), body)
	}

	historyResponse, err := http.Get(gateway.URL + "/api/requests?range=all")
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
	if request.RequestedModel != "preferred" || request.Model != "backup" || request.Provider != "backup-provider" || !request.Fallback || request.FallbackReason != "上游响应读取失败" || request.Content != "backup stream" {
		t.Fatalf("fallback request record = %+v", request)
	}
	if len(request.Attempts) != 2 {
		t.Fatalf("stream attempts = %+v", request.Attempts)
	}
	first, second := request.Attempts[0], request.Attempts[1]
	if first.Model != "preferred" || first.Provider != "preferred-provider" || first.UpstreamModel != "preferred-model" ||
		first.StatusCode != http.StatusOK || first.Outcome != "failed" || first.Reason != "上游响应读取失败" {
		t.Fatalf("failed stream attempt = %+v", first)
	}
	if second.Model != "backup" || second.Provider != "backup-provider" || second.UpstreamModel != "backup-model" ||
		second.StatusCode != http.StatusOK || second.Outcome != "completed" || second.Reason != "" {
		t.Fatalf("successful stream attempt = %+v", second)
	}
	if first.LatencyMS < preferredDelay.Milliseconds() || second.LatencyMS < backupDelay.Milliseconds() || first.LatencyMS+second.LatencyMS > request.LatencyMS {
		t.Fatalf("attempt latencies = %dms + %dms, request = %dms", first.LatencyMS, second.LatencyMS, request.LatencyMS)
	}

	gateway.Close()
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := usage_costs.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	restarted := New(Config{UsageCostsStore: reopened})
	result := httptest.NewRecorder()
	restarted.ServeHTTP(result, httptest.NewRequest(http.MethodGet, "/api/requests/"+request.ID, nil))
	if result.Code != http.StatusOK {
		t.Fatalf("request detail after restart: %d %s", result.Code, result.Body)
	}
	var detail struct {
		Request RequestRecord `json:"request"`
	}
	if err := json.NewDecoder(result.Body).Decode(&detail); err != nil {
		t.Fatal(err)
	}
	restored := detail.Request
	if restored.ID != request.ID || !restored.Fallback || restored.FallbackReason != first.Reason || restored.UpstreamModel != second.UpstreamModel || !slices.Equal(restored.Attempts, request.Attempts) {
		t.Fatalf("request detail after restart = %+v", restored)
	}
}

func TestConfiguredModelFallbackStopsWhenRequestContextIsCanceled(t *testing.T) {
	primaryStarted := make(chan struct{})
	backupCalled := make(chan struct{}, 1)
	gateway := New(Config{Providers: []Provider{
		{Name: "preferred-provider", BaseURL: "http://primary.example/v1", Models: []ModelConfig{{Alias: "preferred", Model: "preferred-model", FallbackModels: []string{"backup"}}}},
		{Name: "backup-provider", BaseURL: "http://backup.example/v1", Models: []ModelConfig{{Alias: "backup", Model: "backup-model"}}},
	}})
	gateway.client = &http.Client{Transport: fallbackRoundTripper(func(request *http.Request) (*http.Response, error) {
		if request.URL.Host == "primary.example" {
			close(primaryStarted)
			<-request.Context().Done()
			return nil, request.Context().Err()
		}
		backupCalled <- struct{}{}
		return nil, errors.New("unexpected backup request")
	})}

	ctx, cancel := context.WithCancel(context.Background())
	request := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(`{"model":"preferred","messages":[]}`)).WithContext(ctx)
	response := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		gateway.ServeHTTP(response, request)
		close(done)
	}()

	select {
	case <-primaryStarted:
		cancel()
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("primary request did not start")
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("gateway did not stop after request cancellation")
	}
	select {
	case <-backupCalled:
		t.Fatal("gateway retried the backup after request cancellation")
	default:
	}
}

func TestConfiguredModelFallbackRetriesEmptyStreamEOF(t *testing.T) {
	preferred := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
	}))
	defer preferred.Close()

	backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Model string `json:"model"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode backup request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if request.Model != "backup-model" {
			t.Errorf("backup received model %q", request.Model)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"backup stream\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer backup.Close()

	gateway := httptest.NewServer(New(Config{Providers: []Provider{
		{Name: "preferred-provider", BaseURL: preferred.URL + "/v1", Models: []ModelConfig{{Alias: "preferred", Model: "preferred-model", FallbackModels: []string{"backup"}}}},
		{Name: "backup-provider", BaseURL: backup.URL + "/v1", Models: []ModelConfig{{Alias: "backup", Model: "backup-model"}}},
	}}))
	defer gateway.Close()

	response, err := http.Post(gateway.URL+"/v1/chat/completions", "application/json", strings.NewReader(`{"model":"preferred","stream":true,"messages":[{"role":"user","content":"hello"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	body, readErr := io.ReadAll(response.Body)
	response.Body.Close()
	if readErr != nil {
		t.Fatal(readErr)
	}
	if response.StatusCode != http.StatusOK || response.Header.Get("X-LLM-Router-Model") != "backup" || !strings.Contains(string(body), "backup stream") {
		t.Fatalf("response = status %d model %q body %s", response.StatusCode, response.Header.Get("X-LLM-Router-Model"), body)
	}

	historyResponse, err := http.Get(gateway.URL + "/api/requests?range=all")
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
	if len(history.Requests) != 1 || len(history.Requests[0].Attempts) != 2 || history.Requests[0].Attempts[0].Outcome != "failed" || history.Requests[0].Attempts[1].Model != "backup" {
		t.Fatalf("request attempts = %+v", history.Requests)
	}
}
