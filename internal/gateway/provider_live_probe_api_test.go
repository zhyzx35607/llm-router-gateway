package gateway

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProviderLiveProbeModelsAndNonStreamingHandler(t *testing.T) {
	firstKey, secondKey := "first-probe-secret", "second-probe-secret"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer "+secondKey {
			t.Errorf("authorization = %q", got)
		}
		var request struct {
			Model    string `json:"model"`
			Stream   bool   `json:"stream"`
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode upstream request: %v", err)
			return
		}
		if request.Model != "second-upstream-model" || request.Stream || len(request.Messages) != 1 ||
			request.Messages[0].Role != "user" || request.Messages[0].Content != "probe prompt" {
			t.Errorf("upstream request = %+v", request)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"probe reply"}}]}`)
	}))
	defer upstream.Close()

	server := httptest.NewServer(New(Config{Providers: []Provider{
		{Name: "first", BaseURL: upstream.URL + "/v1", APIKey: firstKey, Models: []ModelConfig{{Alias: "local", Model: "first-upstream-model"}}},
		{Name: "second", BaseURL: upstream.URL + "/v1", APIKey: secondKey, Models: []ModelConfig{{Alias: "local", Model: "second-upstream-model"}}},
	}}))
	defer server.Close()

	modelsResponse, err := http.Get(server.URL + "/dashboard/api/provider-live-probe/models")
	if err != nil {
		t.Fatal(err)
	}
	modelsBody, err := io.ReadAll(modelsResponse.Body)
	modelsResponse.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if modelsResponse.StatusCode != http.StatusOK || strings.Contains(string(modelsBody), firstKey) || strings.Contains(string(modelsBody), secondKey) {
		t.Fatalf("model list status or key redaction failed: %d %s", modelsResponse.StatusCode, modelsBody)
	}
	var modelList struct {
		Providers []struct {
			Name   string `json:"name"`
			Models []struct {
				Alias string `json:"alias"`
				Model string `json:"model"`
			} `json:"models"`
		} `json:"providers"`
	}
	if err := json.Unmarshal(modelsBody, &modelList); err != nil {
		t.Fatal(err)
	}
	if len(modelList.Providers) != 2 || modelList.Providers[0].Name != "first" || len(modelList.Providers[0].Models) != 1 ||
		modelList.Providers[0].Models[0].Alias != "local" || modelList.Providers[0].Models[0].Model != "first-upstream-model" ||
		modelList.Providers[1].Name != "second" || len(modelList.Providers[1].Models) != 1 {
		t.Fatalf("model list = %+v", modelList.Providers)
	}

	probeResponse, err := http.Post(server.URL+"/dashboard/api/provider-live-probe", "application/json", strings.NewReader(
		`{"provider":"second","model":"local","message":"probe prompt"}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	defer probeResponse.Body.Close()
	var result providerLiveProbeResult
	if err := json.NewDecoder(probeResponse.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if probeResponse.StatusCode != http.StatusOK || result.Content != "probe reply" || result.StatusCode != http.StatusOK || result.Error != "" {
		t.Fatalf("probe response = %d %+v", probeResponse.StatusCode, result)
	}
}

func TestProviderLiveProbeStreamingErrorRedactsProviderKey(t *testing.T) {
	const secret = "stream-probe-secret"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(w, "data: {\"error\":{\"message\":\"credential %s was rejected\"}}\n\n", secret)
	}))
	defer upstream.Close()

	server := httptest.NewServer(New(Config{Providers: []Provider{{
		Name: "stream-provider", BaseURL: upstream.URL + "/v1", APIKey: secret,
		Models: []ModelConfig{{Alias: "local", Model: "upstream-model"}},
	}}}))
	defer server.Close()

	response, err := http.Post(server.URL+"/dashboard/api/provider-live-probe", "application/json", strings.NewReader(
		`{"provider":"stream-provider","model":"local","message":"probe prompt","stream":true}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || !strings.HasPrefix(response.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("stream status/content type = %d %q: %s", response.StatusCode, response.Header.Get("Content-Type"), body)
	}
	if strings.Contains(string(body), secret) || !strings.Contains(string(body), "[redacted]") {
		t.Fatalf("stream error did not redact provider key: %s", body)
	}
	var terminal providerLiveProbeStreamEvent
	for _, line := range strings.Split(string(body), "\n") {
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &terminal); err != nil {
			t.Fatalf("decode stream event: %v", err)
		}
	}
	if !terminal.Done || !strings.Contains(terminal.Error, "[redacted]") {
		t.Fatalf("terminal event = %+v", terminal)
	}
}

func TestProviderLiveProbeCompletionRedactsProviderKey(t *testing.T) {
	const secret = "live-probe-secret"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Stream bool `json:"stream"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode upstream request: %v", err)
			return
		}
		if !request.Stream {
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"content":"begin %s end"}}]}`, secret)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":\"begin live-\"}}]}\n\n")
		_, _ = fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":\"probe-secret end\"}}]}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer upstream.Close()

	server := httptest.NewServer(New(Config{Providers: []Provider{{
		Name: "live-probe", BaseURL: upstream.URL + "/v1", APIKey: secret,
		Models: []ModelConfig{{Alias: "local", Model: "upstream-model"}},
	}}}))
	defer server.Close()

	regularResponse, err := http.Post(server.URL+"/dashboard/api/provider-live-probe", "application/json", strings.NewReader(
		`{"provider":"live-probe","model":"local","message":"probe prompt"}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	regularBody, err := io.ReadAll(regularResponse.Body)
	regularResponse.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	var regularResult providerLiveProbeResult
	if err := json.Unmarshal(regularBody, &regularResult); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(regularBody), secret) || regularResult.Content != "begin [redacted] end" {
		t.Fatalf("regular probe exposed provider key: %s", regularBody)
	}

	streamResponse, err := http.Post(server.URL+"/dashboard/api/provider-live-probe", "application/json", strings.NewReader(
		`{"provider":"live-probe","model":"local","message":"probe prompt","stream":true}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	defer streamResponse.Body.Close()
	streamBody, err := io.ReadAll(streamResponse.Body)
	if err != nil {
		t.Fatal(err)
	}
	var streamedContent strings.Builder
	var terminal providerLiveProbeStreamEvent
	for _, line := range strings.Split(string(streamBody), "\n") {
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		var event providerLiveProbeStreamEvent
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &event); err != nil {
			t.Fatalf("decode stream event: %v", err)
		}
		streamedContent.WriteString(event.Delta)
		if event.Done {
			terminal = event
		}
	}
	if streamResponse.StatusCode != http.StatusOK || strings.Contains(string(streamBody), secret) ||
		streamedContent.String() != "begin [redacted] end" || !terminal.Done || terminal.Error != "" {
		t.Fatalf("stream probe exposed provider key or failed: %s", streamBody)
	}
}
