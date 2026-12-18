package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestModelHealthCheckAPIChecksOnlySelectedModelAndProvider(t *testing.T) {
	const apiKey = "model-health-secret"
	var selectedRequests atomic.Int32
	var otherRequests atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/selected/v1/models":
			selectedRequests.Add(1)
			if r.Method != http.MethodGet {
				t.Errorf("upstream method = %q, want GET", r.Method)
			}
			if got := r.Header.Get("Authorization"); got != "Bearer "+apiKey {
				t.Errorf("authorization = %q", got)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": []map[string]string{{"id": "selected-upstream-model"}, {"id": "another-model"}},
			})
		case "/other/v1/models":
			otherRequests.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"id": "other-model"}}})
		default:
			t.Errorf("unexpected upstream path %q", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	config := Config{Providers: []Provider{
		{Name: "selected", BaseURL: upstream.URL + "/selected/v1", APIKey: apiKey, Models: []ModelConfig{
			{Alias: "chosen", Model: "selected-upstream-model"},
			{Alias: "sibling", Model: "another-model"},
		}},
		{Name: "other", BaseURL: upstream.URL + "/other/v1", APIKey: "other-secret", Models: []ModelConfig{
			{Alias: "elsewhere", Model: "other-model"},
		}},
	}}
	response := performModelHealthCheck(t, New(config), http.MethodPost, `{"model":"chosen"}`)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", response.Code, http.StatusOK, response.Body.String())
	}
	var result modelHealthCheckResult
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result.Model != "chosen" || result.Provider != "selected" || result.UpstreamModel != "selected-upstream-model" ||
		result.Status != "healthy" || result.Message != "模型已在服务商模型列表中，可访问。" || result.DurationMS == nil || *result.DurationMS < 0 {
		t.Fatalf("result = %+v", result)
	}
	if selectedRequests.Load() != 1 || otherRequests.Load() != 0 {
		t.Fatalf("upstream requests: selected=%d other=%d, want 1 and 0", selectedRequests.Load(), otherRequests.Load())
	}
	if strings.Contains(response.Body.String(), apiKey) || strings.Contains(response.Body.String(), "other-secret") {
		t.Fatalf("response leaked an API key: %s", response.Body.String())
	}
}

func TestModelHealthCheckAPIMissingModelAndUpstreamFailureAreSafe(t *testing.T) {
	const apiKey = "model-health-failure-secret"
	var mode atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if mode.Load() == 0 {
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"id": "different-model"}}})
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("upstream private failure for " + apiKey))
	}))
	defer upstream.Close()
	config := Config{Providers: []Provider{{
		Name: "protected", BaseURL: upstream.URL + "/v1", APIKey: apiKey,
		Models: []ModelConfig{{Alias: "configured", Model: "configured-upstream-model"}},
	}}}
	handler := New(config)

	missingResponse := performModelHealthCheck(t, handler, http.MethodPost, `{"model":"configured"}`)
	var missing modelHealthCheckResult
	if err := json.Unmarshal(missingResponse.Body.Bytes(), &missing); err != nil {
		t.Fatalf("decode missing-model response: %v", err)
	}
	if missingResponse.Code != http.StatusOK || missing.Status != "unavailable" || missing.Message != "服务商模型列表中未发现该模型。" {
		t.Fatalf("missing-model response = %d, %+v", missingResponse.Code, missing)
	}
	if missing.DurationMS == nil || *missing.DurationMS < 0 {
		t.Fatalf("missing-model response has no valid duration: %s", missingResponse.Body.String())
	}

	mode.Store(1)
	failureResponse := performModelHealthCheck(t, handler, http.MethodPost, `{"model":"configured"}`)
	var failure modelHealthCheckResult
	if err := json.Unmarshal(failureResponse.Body.Bytes(), &failure); err != nil {
		t.Fatalf("decode upstream-failure response: %v", err)
	}
	if failureResponse.Code != http.StatusOK || failure.Status != "unavailable" || failure.Message != "无法检查服务商模型列表，请检查 API 地址、认证或网络。" {
		t.Fatalf("upstream-failure response = %d, %+v", failureResponse.Code, failure)
	}
	if failure.DurationMS == nil || *failure.DurationMS < 0 {
		t.Fatalf("upstream-failure response has no valid duration: %s", failureResponse.Body.String())
	}
	if strings.Contains(failureResponse.Body.String(), apiKey) || strings.Contains(failureResponse.Body.String(), "upstream private failure") {
		t.Fatalf("upstream-failure response leaked sensitive data: %s", failureResponse.Body.String())
	}
}

func TestModelHealthCheckAPIReportsUnknownAndRejectsInvalidRequests(t *testing.T) {
	var upstreamRequests atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		upstreamRequests.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{}})
	}))
	defer upstream.Close()

	config := Config{Providers: []Provider{
		{Name: "first", BaseURL: upstream.URL + "/first/v1", Models: []ModelConfig{{Alias: "shared", Model: "first-model"}, {Alias: "unique", Model: "unique-model"}}},
		{Name: "second", BaseURL: upstream.URL + "/second/v1", Models: []ModelConfig{{Alias: "SHARED", Model: "second-model"}}},
	}}
	handler := New(config)
	unknownResponse := performModelHealthCheck(t, handler, http.MethodPost, `{"model":"unknown"}`)
	var unknown modelHealthCheckResult
	if err := json.Unmarshal(unknownResponse.Body.Bytes(), &unknown); err != nil {
		t.Fatalf("decode unknown-model response: %v", err)
	}
	if unknownResponse.Code != http.StatusOK || unknown.Status != "unconfigured" || unknown.Message != "未找到已配置模型，请检查模型别名并刷新模型列表。" {
		t.Fatalf("unknown-model response = %d, %+v", unknownResponse.Code, unknown)
	}
	var unknownPayload map[string]json.RawMessage
	if err := json.Unmarshal(unknownResponse.Body.Bytes(), &unknownPayload); err != nil {
		t.Fatalf("decode unknown-model payload: %v", err)
	}
	if _, exists := unknownPayload["duration_ms"]; exists {
		t.Fatalf("unknown-model response includes a duration: %s", unknownResponse.Body.String())
	}

	for _, test := range []struct {
		name   string
		method string
		body   string
	}{
		{name: "ambiguous alias", method: http.MethodPost, body: `{"model":"shared"}`},
		{name: "unconfigured alias", method: http.MethodPost, body: `{"model":""}`},
		{name: "invalid JSON", method: http.MethodPost, body: `{`},
		{name: "unsupported method", method: http.MethodGet},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := performModelHealthCheck(t, handler, test.method, test.body)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d; body: %s", response.Code, http.StatusBadRequest, response.Body.String())
			}
			var payload map[string]string
			if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
				t.Fatalf("error response is not JSON: %v", err)
			}
			if strings.TrimSpace(payload["error"]) == "" {
				t.Fatalf("error response has no message: %v", payload)
			}
		})
	}
	if got := upstreamRequests.Load(); got != 0 {
		t.Fatalf("rejected requests reached upstream %d times", got)
	}
}

func TestModelHealthCheckResultPreservesZeroDuration(t *testing.T) {
	durationMS := int64(0)
	payload, err := json.Marshal(modelHealthCheckResult{DurationMS: &durationMS})
	if err != nil {
		t.Fatalf("encode result: %v", err)
	}
	var result modelHealthCheckResult
	if err := json.Unmarshal(payload, &result); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	if result.DurationMS == nil || *result.DurationMS != 0 {
		t.Fatalf("zero duration was not preserved: %s", payload)
	}
}

func performModelHealthCheck(t *testing.T, handler http.Handler, method, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, modelHealthCheckAPIPath, strings.NewReader(body))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}
