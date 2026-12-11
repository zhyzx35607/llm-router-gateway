package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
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
}

func TestConfiguredModelFallbackRetriesStreamReadFailureBeforeResponse(t *testing.T) {
	preferred := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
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
	if response.StatusCode != http.StatusOK || response.Header.Get("X-LLM-Router-Model") != "backup" || response.Header.Get("X-LLM-Router-Fallback") != "true" || !strings.Contains(string(body), "backup stream") {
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
	if request.RequestedModel != "preferred" || request.Model != "backup" || request.Provider != "backup-provider" || !request.Fallback || request.FallbackReason != "上游响应读取失败" || request.Content != "backup stream" {
		t.Fatalf("fallback request record = %+v", request)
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
