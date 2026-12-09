package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	modelfallback "github.com/zhyzx35607/llm-router-gateway/gateway/model_fallback"
)

func TestModelFallbackAPIStoresOrderedModels(t *testing.T) {
	upstream := httptest.NewServer(http.NotFoundHandler())
	defer upstream.Close()
	defaults := []modelfallback.Model{
		{Alias: "preferred", Provider: "primary"},
		{Alias: "backup-a", Provider: "secondary"},
		{Alias: "backup-b", Provider: "tertiary"},
	}
	path := filepath.Join(t.TempDir(), "model-fallbacks.json")
	store, err := modelfallback.Open(path, defaults)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(New(Config{
		Providers: []Provider{
			{Name: "primary", BaseURL: upstream.URL, Models: []ModelConfig{{Alias: "preferred", Model: "primary-model"}}},
			{Name: "secondary", BaseURL: upstream.URL, Models: []ModelConfig{{Alias: "backup-a", Model: "backup-a-model"}}},
			{Name: "tertiary", BaseURL: upstream.URL, Models: []ModelConfig{{Alias: "backup-b", Model: "backup-b-model"}}},
		},
		ModelFallbackStore: store,
	}))
	defer server.Close()

	request, err := http.NewRequest(http.MethodPut, server.URL+"/dashboard/api/model-fallbacks", strings.NewReader(`{"model":"preferred","provider":"primary","fallback_models":["backup-b","backup-a"]}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("save fallback order returned %d", response.StatusCode)
	}

	reopened, err := modelfallback.Open(path, defaults)
	if err != nil {
		t.Fatal(err)
	}
	saved, ok := reopened.Get("primary", "preferred")
	if !ok || len(saved.FallbackModels) != 2 || saved.FallbackModels[0] != "backup-b" || saved.FallbackModels[1] != "backup-a" {
		t.Fatalf("persisted fallback order = %+v", saved.FallbackModels)
	}

	response, err = http.Get(server.URL + "/dashboard/api/model-fallbacks")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var payload struct {
		Models []modelfallback.Model `json:"models"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	for _, model := range payload.Models {
		if model.Alias == "preferred" && model.Provider == "primary" {
			if len(model.FallbackModels) != 2 || model.FallbackModels[0] != "backup-b" || model.FallbackModels[1] != "backup-a" {
				t.Fatalf("API fallback order = %+v", model.FallbackModels)
			}
			return
		}
	}
	t.Fatal("API response omitted configured primary model")
}
