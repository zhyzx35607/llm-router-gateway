package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	model_presets "github.com/zhyzx35607/llm-router-gateway/gateway/model_presets"
)

func TestModelPresetImportMapsDashboardFieldsAndRejectsConflictsAtomically(t *testing.T) {
	config := testConfig("http://127.0.0.1:1", "")
	config.PresetStore = model_presets.NewMemory()
	server := httptest.NewServer(New(config))
	defer server.Close()
	request := func(method, body string) *http.Response {
		t.Helper()
		response, err := http.NewRequest(method, server.URL+"/dashboard/api/model-presets/import", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		response.Header.Set("Content-Type", "application/json")
		result, err := http.DefaultClient.Do(response)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}

	result := request(http.MethodPost, `{"presets":[{"name":"writing","provider":"test-upstream","model":"local","temperature":0.7,"max_tokens":120,"system_prompt":"Be concise."},{"name":"coding","provider":"test-upstream","model_alias":"local","temperature":0.1,"max_output_tokens":900}]}`)
	if result.StatusCode != http.StatusCreated {
		t.Fatalf("import status = %d", result.StatusCode)
	}
	var payload struct {
		Presets []modelPresetView `json:"presets"`
	}
	if err := json.NewDecoder(result.Body).Decode(&payload); err != nil {
		result.Body.Close()
		t.Fatal(err)
	}
	result.Body.Close()
	if len(payload.Presets) != 2 || payload.Presets[0].Model != "local" || payload.Presets[0].MaxTokens != 120 || payload.Presets[0].SystemPrompt != "Be concise." || payload.Presets[1].MaxTokens != 900 {
		t.Fatalf("imported presets = %+v", payload.Presets)
	}

	result = request(http.MethodPost, `{"presets":[{"name":"new-entry","provider":"test-upstream","model":"local","temperature":0.5,"max_tokens":40},{"name":"WRITING","provider":"test-upstream","model":"local","temperature":0.5,"max_tokens":40}]}`)
	defer result.Body.Close()
	if result.StatusCode != http.StatusBadRequest {
		t.Fatalf("conflicting import status = %d: %s", result.StatusCode, result.Body)
	}
	if _, ok := config.PresetStore.Get("new-entry"); ok || len(config.PresetStore.List()) != 2 {
		t.Fatal("conflicting import partially changed the preset store")
	}
}
