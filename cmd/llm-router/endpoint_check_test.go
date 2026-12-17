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

func TestRunEndpointCheckFiltersProviderAndPrintsResult(t *testing.T) {
	var firstRequests, secondRequests int
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		firstRequests++
		w.WriteHeader(http.StatusOK)
	}))
	defer first.Close()
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secondRequests++
		if r.Header.Get("Authorization") != "Bearer cli-test-secret" {
			t.Errorf("Authorization = %q, want configured Bearer key", r.Header.Get("Authorization"))
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer second.Close()

	configPath := writeEndpointCheckConfig(t, fmt.Sprintf(`providers:
  - name: alpha
    base_url: %q
    models:
      - alias: alpha-model
        model: upstream-alpha
  - name: beta
    base_url: %q
    api_key: cli-test-secret
    models:
      - alias: beta-model
        model: upstream-beta
`, first.URL, second.URL))

	var output bytes.Buffer
	if err := runEndpointCheck([]string{"--config", configPath, "--provider", "BETA"}, &output); err == nil || !strings.Contains(err.Error(), "端点检查未通过") {
		t.Fatalf("runEndpointCheck() error = %v; want failed-check error; output: %s", err, output.String())
	}
	if firstRequests != 0 || secondRequests != 1 {
		t.Errorf("requests = alpha %d, beta %d; want alpha 0, beta 1", firstRequests, secondRequests)
	}
	text := output.String()
	for _, expected := range []string{"目标：beta", "状态：配置错误（config_error）", "耗时：", "HTTP 401", "请检查 API Key"} {
		if !strings.Contains(text, expected) {
			t.Errorf("output does not contain %q: %s", expected, text)
		}
	}
	if strings.Contains(text, "cli-test-secret") {
		t.Errorf("output disclosed API key: %s", text)
	}
}

func TestRunEndpointCheckChecksAllConfiguredProviders(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	configPath := writeEndpointCheckConfig(t, fmt.Sprintf(`providers:
  - name: alpha
    base_url: %q
    models:
      - alias: alpha-model
        model: upstream-alpha
  - name: beta
    base_url: %q
    models:
      - alias: beta-model
        model: upstream-beta
`, server.URL, server.URL))
	var output bytes.Buffer
	if err := runEndpointCheck([]string{"--config", configPath}, &output); err != nil {
		t.Fatalf("runEndpointCheck() error = %v; output: %s", err, output.String())
	}
	if requests.Load() != 2 || !strings.Contains(output.String(), "目标：alpha") || !strings.Contains(output.String(), "目标：beta") {
		t.Errorf("requests/output = %d/%s", requests.Load(), output.String())
	}
}

func TestRunEndpointCheckReportsConfigurationProblems(t *testing.T) {
	var output bytes.Buffer
	if err := runEndpointCheck([]string{"--config", filepath.Join(t.TempDir(), "missing.yaml")}, &output); err == nil || !strings.Contains(err.Error(), "配置问题：无法加载网关配置") {
		t.Errorf("missing config error = %v", err)
	}

	configPath := writeEndpointCheckConfig(t, `providers:
  - name: alpha
    base_url: http://127.0.0.1
    models:
      - alias: alpha-model
        model: upstream-alpha
`)
	if err := runEndpointCheck([]string{"--config", configPath, "--provider", "missing"}, &output); err == nil || !strings.Contains(err.Error(), "配置问题：配置中不存在服务商") {
		t.Errorf("unknown provider error = %v", err)
	}
}

func TestRunEndpointCheckHelpIsChinese(t *testing.T) {
	var output bytes.Buffer
	if err := runEndpointCheck([]string{"--help"}, &output); err != nil {
		t.Fatalf("runEndpointCheck(--help) error = %v", err)
	}
	for _, expected := range []string{"用法：llm-router endpoint-check", "网关 YAML 配置文件", "服务商名称"} {
		if !strings.Contains(output.String(), expected) {
			t.Errorf("help output does not contain %q: %s", expected, output.String())
		}
	}
}

func writeEndpointCheckConfig(t *testing.T, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}
