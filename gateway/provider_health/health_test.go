package provider_health

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCheckReportsModelsCapabilitiesAndMissingModel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.Error(w, "unexpected path", http.StatusBadRequest)
			return
		}
		if r.Header.Get("Authorization") != "Bearer demo-key" {
			http.Error(w, "missing authorization", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{
			map[string]any{"id": "known", "capabilities": Capabilities{Text: true, Vision: true}},
		}})
	}))
	defer server.Close()

	report := Check(context.Background(), []Provider{{
		Name: "demo", BaseURL: server.URL + "/v1", APIKey: "demo-key",
		Models: []Model{{Alias: "usable", ID: "known"}, {Alias: "missing", ID: "absent"}},
	}})
	if len(report.Providers) != 1 || report.CheckedAt == "" {
		t.Fatalf("report = %#v", report)
	}
	provider := report.Providers[0]
	if provider.Status != "degraded" || len(provider.Models) != 2 {
		t.Fatalf("provider = %#v", provider)
	}
	if provider.Models[0].Status != "healthy" || !provider.Models[0].Capabilities.Vision {
		t.Fatalf("available model = %#v", provider.Models[0])
	}
	if provider.Models[1].Status != "unavailable" || provider.Models[1].Error == "" {
		t.Fatalf("missing model = %#v", provider.Models[1])
	}
	for _, model := range provider.Models {
		if model.LatencyMS != provider.LatencyMS {
			t.Errorf("model latency = %d, want provider latency %d", model.LatencyMS, provider.LatencyMS)
		}
	}
}

func TestCheckReportsProviderFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "maintenance", http.StatusServiceUnavailable)
	}))
	defer server.Close()

	report := Check(context.Background(), []Provider{{
		Name: "offline", BaseURL: server.URL, Models: []Model{{Alias: "m", ID: "model"}},
	}})
	if report.Providers[0].Status != "unavailable" || report.Providers[0].Error == "" || report.Providers[0].Models[0].Status != "unavailable" {
		t.Fatalf("report = %#v", report)
	}
}

func TestCheckDoesNotExposeCredentialsInProviderError(t *testing.T) {
	const apiKey = "fixture-secret-key"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("upstream rejected Authorization: Bearer " + apiKey))
	}))
	defer server.Close()

	report := Check(context.Background(), []Provider{{
		Name: "unauthorized", BaseURL: server.URL, APIKey: apiKey,
		Models: []Model{{Alias: "m", ID: "model"}},
	}})
	provider := report.Providers[0]
	for _, message := range []string{provider.Error, provider.Models[0].Error} {
		if strings.Contains(message, apiKey) || strings.Contains(message, "Bearer") {
			t.Fatalf("provider health error exposed credentials: %q", message)
		}
	}
}

func TestCheckDoesNotExposeURLQueryInNetworkError(t *testing.T) {
	const apiKey = "network-failure-secret-key"
	const queryToken = "network-failure-query-token"
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	baseURL := server.URL + "/v1?token=" + queryToken
	server.Close()

	report := Check(context.Background(), []Provider{{
		Name: "offline", BaseURL: baseURL, APIKey: apiKey,
		Models: []Model{{Alias: "m", ID: "model"}},
	}})
	provider := report.Providers[0]
	wantError := "无法请求服务商模型列表，请检查 API 地址、认证或网络。"
	if provider.Status != "unavailable" || provider.Error != wantError || provider.Models[0].Error != wantError {
		t.Fatalf("report = %#v", report)
	}
	if provider.Models[0].LatencyMS != provider.LatencyMS {
		t.Errorf("model latency = %d, want provider latency %d", provider.Models[0].LatencyMS, provider.LatencyMS)
	}
	encoded, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("encode report: %v", err)
	}
	for _, sensitive := range []string{apiKey, queryToken, baseURL, "Bearer"} {
		if strings.Contains(string(encoded), sensitive) {
			t.Errorf("report exposed sensitive request data %q: %s", sensitive, encoded)
		}
	}
}

func TestCheckDoesNotExposeUpstreamResponseDetails(t *testing.T) {
	const apiKey = "upstream-response-secret-key"
	const queryToken = "upstream-response-query-token"
	for _, test := range []struct {
		name      string
		response  string
		wantError string
	}{
		{
			name:      "status reason",
			response:  "HTTP/1.1 401 upstream-private-status Bearer " + apiKey + "\r\nContent-Length: 0\r\nConnection: close\r\n\r\n",
			wantError: "服务商模型列表请求失败，请检查 API 地址、认证或服务状态。",
		},
		{
			name:      "malformed status line",
			response:  "upstream-private-status Bearer " + apiKey + "\r\n\r\n",
			wantError: "无法请求服务商模型列表，请检查 API 地址、认证或网络。",
		},
		{
			name:      "invalid JSON",
			response:  "HTTP/1.1 200 OK\r\nConnection: close\r\n\r\nupstream-private-body Bearer " + apiKey,
			wantError: "无法解析服务商模型列表，请确认 API 地址提供兼容的 JSON 响应。",
		},
		{
			name:      "trailing JSON value",
			response:  "HTTP/1.1 200 OK\r\nConnection: close\r\n\r\n{\"data\":[{\"id\":\"model\"}]} {}",
			wantError: "无法解析服务商模型列表，请确认 API 地址提供兼容的 JSON 响应。",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				connection, buffer, err := w.(http.Hijacker).Hijack()
				if err != nil {
					t.Errorf("hijack response: %v", err)
					return
				}
				defer connection.Close()
				if _, err := buffer.WriteString(test.response); err != nil {
					t.Errorf("write response: %v", err)
					return
				}
				if err := buffer.Flush(); err != nil {
					t.Errorf("flush response: %v", err)
				}
			}))
			defer server.Close()
			baseURL := server.URL + "/v1?token=" + queryToken

			report := Check(context.Background(), []Provider{{
				Name: "malformed", BaseURL: baseURL, APIKey: apiKey,
				Models: []Model{{Alias: "m", ID: "model"}},
			}})
			provider := report.Providers[0]
			if provider.Status != "unavailable" || provider.Error != test.wantError || provider.Models[0].Error != test.wantError {
				t.Fatalf("report = %#v", report)
			}
			encoded, err := json.Marshal(report)
			if err != nil {
				t.Fatalf("encode report: %v", err)
			}
			for _, sensitive := range []string{apiKey, queryToken, baseURL, "Bearer", "upstream-private"} {
				if strings.Contains(string(encoded), sensitive) {
					t.Errorf("report exposed sensitive upstream data %q: %s", sensitive, encoded)
				}
			}
		})
	}
}

func TestCheckDoesNotFollowRedirectsWithCredentials(t *testing.T) {
	const apiKey = "redirect-secret-key"
	var redirectedRequests atomic.Int32
	redirectTarget := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirectedRequests.Add(1)
		if got := r.Header.Get("Authorization"); got != "" {
			t.Errorf("redirected request authorization = %q, want no credentials", got)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]string{"id": "model"}}})
	}))
	defer redirectTarget.Close()

	redirectSource := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", redirectTarget.URL+"/models")
		w.WriteHeader(http.StatusFound)
	}))
	defer redirectSource.Close()

	report := Check(context.Background(), []Provider{{
		Name: "redirecting", BaseURL: redirectSource.URL, APIKey: apiKey,
		Models: []Model{{Alias: "m", ID: "model"}},
	}})
	if report.Providers[0].Status != "unavailable" || redirectedRequests.Load() != 0 {
		t.Fatalf("redirect result = %#v, redirected requests = %d; want unavailable and no follow", report.Providers[0], redirectedRequests.Load())
	}
}

func TestCheckMarksSlowModelsDegraded(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(1100 * time.Millisecond)
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]string{"id": "slow"}}})
	}))
	defer server.Close()

	report := Check(context.Background(), []Provider{{
		Name: "slow", BaseURL: server.URL, Models: []Model{{Alias: "slow", ID: "slow"}},
	}})
	provider := report.Providers[0]
	if provider.Status != "degraded" || provider.Models[0].Status != "degraded" || provider.Models[0].Error == "" {
		t.Fatalf("report = %#v", report)
	}
	if provider.Models[0].LatencyMS != provider.LatencyMS || provider.LatencyMS < degradedAfter.Milliseconds() {
		t.Errorf("model latency = %d, provider latency = %d, want equal values at least %d", provider.Models[0].LatencyMS, provider.LatencyMS, degradedAfter.Milliseconds())
	}
}
