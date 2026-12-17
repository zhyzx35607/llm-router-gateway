package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEndpointCheckAPIAllAndSingleProvider(t *testing.T) {
	const (
		successKey = "endpoint-success-secret"
		configKey  = "endpoint-config-secret"
	)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("upstream method = %q, want GET", r.Method)
		}
		switch r.URL.Path {
		case "/success/v1/models":
			if got := r.Header.Get("Authorization"); got != "Bearer "+successKey {
				t.Errorf("success authorization = %q", got)
			}
			w.WriteHeader(http.StatusOK)
		case "/config/v1/models":
			if got := r.Header.Get("Authorization"); got != "Bearer "+configKey {
				t.Errorf("config authorization = %q", got)
			}
			w.WriteHeader(http.StatusUnauthorized)
		default:
			t.Errorf("unexpected endpoint path %q", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer upstream.Close()

	unreachable := httptest.NewServer(http.NotFoundHandler())
	unreachableURL := unreachable.URL
	unreachable.Close()

	config := Config{Providers: []Provider{
		{Name: "success", BaseURL: upstream.URL + "/success/v1", APIKey: successKey},
		{Name: "needs-auth", BaseURL: upstream.URL + "/config/v1", APIKey: configKey},
		{Name: "offline", BaseURL: unreachableURL + "/v1", APIKey: "offline-secret"},
		{Name: "invalid-address", BaseURL: "not-a-url"},
	}}
	server := httptest.NewServer(New(config))
	defer server.Close()

	allResponse, err := http.Post(server.URL+endpointCheckAPIPath, "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	var all struct {
		Results []endpointCheckResult `json:"results"`
	}
	if err := json.NewDecoder(allResponse.Body).Decode(&all); err != nil {
		allResponse.Body.Close()
		t.Fatal(err)
	}
	allResponse.Body.Close()
	if allResponse.StatusCode != http.StatusOK {
		t.Fatalf("all endpoint checks status = %d", allResponse.StatusCode)
	}
	if got, want := len(all.Results), 4; got != want {
		t.Fatalf("all endpoint checks count = %d, want %d", got, want)
	}
	byName := make(map[string]endpointCheckResult, len(all.Results))
	for _, result := range all.Results {
		byName[result.Name] = result
	}
	for name, wantStatus := range map[string]string{
		"success":         "success",
		"needs-auth":      "config_error",
		"offline":         "unreachable",
		"invalid-address": "config_error",
	} {
		if got := byName[name].Status; got != wantStatus {
			t.Errorf("%s status = %q, want %q", name, got, wantStatus)
		}
	}
	if got := byName["needs-auth"].StatusCode; got != http.StatusUnauthorized {
		t.Errorf("config status code = %d, want %d", got, http.StatusUnauthorized)
	}
	responseBody, err := json.Marshal(all)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{successKey, configKey, "offline-secret"} {
		if strings.Contains(string(responseBody), secret) {
			t.Errorf("endpoint check response leaked API key %q", secret)
		}
	}

	singleResponse, err := http.Post(server.URL+endpointCheckAPIPath, "application/json", strings.NewReader(`{"provider":"success"}`))
	if err != nil {
		t.Fatal(err)
	}
	var single struct {
		Results []endpointCheckResult `json:"results"`
	}
	if err := json.NewDecoder(singleResponse.Body).Decode(&single); err != nil {
		singleResponse.Body.Close()
		t.Fatal(err)
	}
	singleResponse.Body.Close()
	if singleResponse.StatusCode != http.StatusOK || len(single.Results) != 1 || single.Results[0].Name != "success" {
		t.Fatalf("single endpoint check = status %d, results %+v", singleResponse.StatusCode, single.Results)
	}
}

func TestEndpointCheckAPIRejectsUnknownProviderMethodAndJSON(t *testing.T) {
	handler := New(testConfig("http://127.0.0.1:1/v1", "secret"))
	for _, test := range []struct {
		name   string
		method string
		body   string
	}{
		{name: "unknown provider", method: http.MethodPost, body: `{"provider":"other"}`},
		{name: "malformed JSON", method: http.MethodPost, body: `{`},
		{name: "unsupported method", method: http.MethodGet, body: ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(test.method, endpointCheckAPIPath, strings.NewReader(test.body))
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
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
}
