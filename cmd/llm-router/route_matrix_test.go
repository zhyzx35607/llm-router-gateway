package main

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestRunRoutePreviewBatchContinuesAfterUnknownModelWithoutNetwork(t *testing.T) {
	tempDir := t.TempDir()
	var upstreamRequests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		upstreamRequests.Add(1)
	}))
	defer server.Close()

	configPath := filepath.Join(tempDir, "config.yaml")
	config := fmt.Sprintf(`routing_profiles: profiles.json
providers:
  - name: alpha
    base_url: %q
    api_key: test-key
    models:
      - alias: alpha-model
        model: upstream-alpha
      - alias: shared-model
        model: upstream-alpha-shared
  - name: beta
    base_url: %q
    api_key: test-key
    models:
      - alias: beta-model
        model: upstream-beta
      - alias: shared-model
        model: upstream-beta-shared
`, server.URL, server.URL)
	writeRouteMatrixTestFile(t, configPath, []byte(config))
	writeRouteMatrixTestFile(t, filepath.Join(tempDir, "profiles.json"), []byte(`{"profiles":[{"name":"direct"}]}`))

	inputPath := filepath.Join(tempDir, "requests.json")
	writeRouteMatrixTestFile(t, inputPath, []byte(`[
		{"model":"alpha-model","profile":"direct"},
		{"model":"unknown-model"},
		{"model":"beta-model"},
		{"model":"shared-model","provider":"beta"}
	]`))

	var output bytes.Buffer
	err := runRoutePreview([]string{"--config", configPath, "--input-file", inputPath}, &output)
	if err != nil {
		t.Fatalf("runRoutePreview() error = %v; output: %s", err, output.String())
	}

	text := output.String()
	for _, expected := range []string{"alpha-model", `服务商 "alpha"`, "未匹配", "unknown-model", "beta-model", `服务商 "beta"`, "shared-model"} {
		if !strings.Contains(text, expected) {
			t.Errorf("batch output does not contain %q:\n%s", expected, text)
		}
	}
	unknownIndex := strings.Index(text, "未匹配")
	if unknownIndex < 0 {
		t.Fatalf("output does not identify the unknown model as unmatched:\n%s", text)
	}
	followingModelIndex := strings.Index(text[unknownIndex+len("未匹配"):], "beta-model")
	if followingModelIndex < 0 {
		t.Fatalf("output does not report the later model after the unmatched request:\n%s", text)
	}
	sharedModelPinnedToBeta := false
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "shared-model") && strings.Contains(line, "beta") {
			sharedModelPinnedToBeta = true
			break
		}
	}
	if !sharedModelPinnedToBeta {
		t.Errorf("provider override did not route shared-model to beta:\n%s", text)
	}
	if got := upstreamRequests.Load(); got != 0 {
		t.Errorf("route preview sent %d upstream requests; want none", got)
	}
}

func TestRunRoutePreviewBatchRequiresModel(t *testing.T) {
	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, "config.yaml")
	writeRouteMatrixTestFile(t, configPath, []byte(`providers:
  - name: alpha
    models:
      - alias: alpha-model
        model: upstream-alpha
`))
	inputPath := filepath.Join(tempDir, "requests.json")
	writeRouteMatrixTestFile(t, inputPath, []byte(`[{"profile":"optional-profile","provider":"alpha"}]`))

	var output bytes.Buffer
	err := runRoutePreview([]string{"--config", configPath, "--input-file", inputPath}, &output)
	if err == nil {
		t.Fatalf("runRoutePreview() error = nil for an input without model; output: %s", output.String())
	}
	if !strings.Contains(strings.ToLower(err.Error()), "model") {
		t.Errorf("error %q does not explain that model is required", err)
	}
}

func TestRunRoutePreviewBatchReportsUnknownProfileAndContinues(t *testing.T) {
	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, "config.yaml")
	writeRouteMatrixTestFile(t, configPath, []byte(`routing_profiles: profiles.json
providers:
  - name: alpha
    models:
      - alias: alpha-model
        model: upstream-alpha
`))
	writeRouteMatrixTestFile(t, filepath.Join(tempDir, "profiles.json"), []byte(`{"profiles":[{"name":"known"}]}`))
	inputPath := filepath.Join(tempDir, "requests.json")
	writeRouteMatrixTestFile(t, inputPath, []byte(`[
		{"model":"alpha-model","profile":"unknown"},
		{"model":"alpha-model","profile":"known"}
	]`))

	var output bytes.Buffer
	if err := runRoutePreview([]string{"--config", configPath, "--input-file", inputPath}, &output); err != nil {
		t.Fatalf("runRoutePreview() error = %v; output: %s", err, output.String())
	}
	text := output.String()
	if !strings.Contains(text, `[1] 模型 "alpha-model"：未匹配`) || !strings.Contains(text, `routing profile "unknown" not found`) {
		t.Errorf("output does not identify the unknown profile as unmatched: %s", text)
	}
	if !strings.Contains(text, `[2] 模型 "alpha-model"：命中服务商 "alpha"`) {
		t.Errorf("output does not continue to the later request: %s", text)
	}
}

func writeRouteMatrixTestFile(t *testing.T, path string, contents []byte) {
	t.Helper()
	if err := os.WriteFile(path, contents, 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
