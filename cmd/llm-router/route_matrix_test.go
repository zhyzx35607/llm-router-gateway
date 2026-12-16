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
        fallback_models:
          - beta-model
          - gamma-model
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
  - name: gamma
    base_url: %q
    api_key: test-key
    models:
      - alias: gamma-model
        model: upstream-gamma
`, server.URL, server.URL, server.URL)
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
	for _, expected := range []string{
		"alpha-model",
		`服务商 "alpha"`,
		"匹配规则：路由策略 \"direct\"",
		"选中路由：服务商 alpha，模型 alpha-model（上游模型 upstream-alpha）",
		"候选路由（按尝试顺序）",
		`选择原因：路由策略 "direct" 未配置模型优先级，因此使用请求别名 "alpha-model"。`,
		"未匹配",
		"unknown-model",
		"[unknown_model] 未找到模型别名",
		"beta-model",
		`服务商 "beta"`,
		"shared-model",
	} {
		if !strings.Contains(text, expected) {
			t.Errorf("batch output does not contain %q:\n%s", expected, text)
		}
	}
	firstFallback := strings.Index(text, "2. 备用：服务商 beta，模型 beta-model")
	secondFallback := strings.Index(text, "3. 备用：服务商 gamma，模型 gamma-model")
	if firstFallback < 0 || secondFallback < 0 || firstFallback >= secondFallback {
		t.Errorf("configured fallback order is not preserved:\n%s", text)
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
	writeRouteMatrixTestFile(t, filepath.Join(tempDir, "profiles.json"), []byte(`{"profiles":[{"name":"known"},{"name":"blocked","model_priorities":["alpha-model"],"excluded_providers":["alpha"]}]}`))
	inputPath := filepath.Join(tempDir, "requests.json")
	writeRouteMatrixTestFile(t, inputPath, []byte(`[
		{"model":"alpha-model","profile":"unknown"},
		{"model":"alpha-model","profile":"blocked"},
		{"model":"alpha-model","profile":"known"}
	]`))

	var output bytes.Buffer
	if err := runRoutePreview([]string{"--config", configPath, "--input-file", inputPath}, &output); err != nil {
		t.Fatalf("runRoutePreview() error = %v; output: %s", err, output.String())
	}
	text := output.String()
	if !strings.Contains(text, `[1] 模型 "alpha-model"：未匹配（[unknown_profile] 未找到路由策略 "unknown"。）`) {
		t.Errorf("output does not identify the unknown profile as unmatched: %s", text)
	}
	if !strings.Contains(text, `[2] 模型 "alpha-model"：未匹配（[no_available_route]`) {
		t.Errorf("output does not identify the blocked profile as unmatched: %s", text)
	}
	if !strings.Contains(text, `[3] 模型 "alpha-model"：命中服务商 "alpha"`) {
		t.Errorf("output does not continue to the later request: %s", text)
	}
}

func TestRunRoutePreviewSingleReportsStructuredUnmatchedReason(t *testing.T) {
	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, "config.yaml")
	writeRouteMatrixTestFile(t, configPath, []byte(`providers:
  - name: alpha
    models:
      - alias: alpha-model
        model: upstream-alpha
`))

	var output bytes.Buffer
	if err := runRoutePreview([]string{"--config", configPath, "--model", "unknown-model"}, &output); err != nil {
		t.Fatalf("runRoutePreview() error = %v; output: %s", err, output.String())
	}
	for _, expected := range []string{"匹配状态：未匹配", "未匹配原因：[unknown_model] 未找到模型别名 \"unknown-model\"。"} {
		if !strings.Contains(output.String(), expected) {
			t.Errorf("single output does not contain %q:\n%s", expected, output.String())
		}
	}
}

func TestRunRoutePreviewComparesAllProfilesAndOrderedFallbacksWithoutNetwork(t *testing.T) {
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
      - alias: shared-model
        model: upstream-shared
        fallback_models:
          - delta-model
          - beta-model
  - name: beta
    base_url: %q
    api_key: test-key
    models:
      - alias: beta-model
        model: upstream-beta
  - name: gamma
    base_url: %q
    api_key: test-key
    models:
      - alias: gamma-model
        model: upstream-gamma
  - name: delta
    base_url: %q
    api_key: test-key
    models:
      - alias: delta-model
        model: upstream-delta
`, server.URL, server.URL, server.URL, server.URL)
	writeRouteMatrixTestFile(t, configPath, []byte(config))
	writeRouteMatrixTestFile(t, filepath.Join(tempDir, "profiles.json"), []byte(`{"profiles":[
		{"name":"alpha-first","model_priorities":["shared-model","beta-model","gamma-model"]},
		{"name":"beta-first","model_priorities":["beta-model","gamma-model"]},
		{"name":"blocked","model_priorities":["shared-model","beta-model"],"excluded_providers":["alpha","beta","gamma","delta"]}
	]}`))

	var output bytes.Buffer
	err := runRoutePreview([]string{"--config", configPath, "--model", "shared-model", "--compare-profiles", "--provider", "alpha", "--profile", "blocked"}, &output)
	if err != nil {
		t.Fatalf("runRoutePreview() error = %v; output: %s", err, output.String())
	}
	text := output.String()
	for _, expected := range []string{
		"对比 3 个路由策略",
		`策略 "alpha-first"：选中 alpha/shared-model（上游模型 upstream-shared）；备用顺序：delta/delta-model（上游模型 upstream-delta） -> beta/beta-model（上游模型 upstream-beta） -> gamma/gamma-model（上游模型 upstream-gamma）`,
		`策略 "beta-first"：选中 beta/beta-model（上游模型 upstream-beta）；备用顺序：gamma/gamma-model（上游模型 upstream-gamma）`,
		`策略 "blocked"：未匹配（[no_available_route]`,
	} {
		if !strings.Contains(text, expected) {
			t.Errorf("comparison output does not contain %q:\n%s", expected, text)
		}
	}
	if got := upstreamRequests.Load(); got != 0 {
		t.Errorf("route comparison sent %d upstream requests; want none", got)
	}
}

func TestRunRoutePreviewComparesEveryProfileForBatchRequest(t *testing.T) {
	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, "config.yaml")
	writeRouteMatrixTestFile(t, configPath, []byte(`routing_profiles: profiles.json
providers:
  - name: alpha
    models:
      - alias: alpha-model
        model: upstream-alpha
  - name: beta
    models:
      - alias: beta-model
        model: upstream-beta
`))
	writeRouteMatrixTestFile(t, filepath.Join(tempDir, "profiles.json"), []byte(`{"profiles":[
		{"name":"prefer-beta","model_priorities":["beta-model"]},
		{"name":"prefer-alpha","model_priorities":["alpha-model"]}
	]}`))
	inputPath := filepath.Join(tempDir, "requests.json")
	writeRouteMatrixTestFile(t, inputPath, []byte(`[
		{"model":"alpha-model","profile":"prefer-alpha","provider":"alpha"},
		{"model":"beta-model","provider":"alpha"}
	]`))

	var output bytes.Buffer
	if err := runRoutePreview([]string{"--config", configPath, "--input-file", inputPath, "--compare-profiles"}, &output); err != nil {
		t.Fatalf("runRoutePreview() error = %v; output: %s", err, output.String())
	}
	text := output.String()
	for _, expected := range []string{
		"策略对比：共 2 条请求，对比 2 个路由策略",
		`[1] 模型 "alpha-model"：`,
		`策略 "prefer-beta"：选中 beta/beta-model`,
		`策略 "prefer-alpha"：选中 alpha/alpha-model`,
		`[2] 模型 "beta-model"：`,
	} {
		if !strings.Contains(text, expected) {
			t.Errorf("batch comparison output does not contain %q:\n%s", expected, text)
		}
	}
}

func TestRunRoutePreviewComparisonReportsNoConfiguredProfiles(t *testing.T) {
	tempDir := t.TempDir()
	configPath := filepath.Join(tempDir, "config.yaml")
	writeRouteMatrixTestFile(t, configPath, []byte(`providers:
  - name: alpha
    models:
      - alias: alpha-model
        model: upstream-alpha
`))
	inputPath := filepath.Join(tempDir, "requests.json")
	writeRouteMatrixTestFile(t, inputPath, []byte(`[{"model":"alpha-model"}]`))

	var output bytes.Buffer
	if err := runRoutePreview([]string{"--config", configPath, "--input-file", inputPath, "--compare-profiles"}, &output); err != nil {
		t.Fatalf("runRoutePreview() error = %v; output: %s", err, output.String())
	}
	if !strings.Contains(output.String(), "未配置路由策略，无法进行策略对比") {
		t.Errorf("comparison output does not clearly report missing profiles: %s", output.String())
	}
}

func writeRouteMatrixTestFile(t *testing.T, path string, contents []byte) {
	t.Helper()
	if err := os.WriteFile(path, contents, 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
