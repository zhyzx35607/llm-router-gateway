// Command smoke-model-presets exercises a saved model preset through the
// dashboard API and a live OpenAI-compatible provider.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type gatewayConfig struct {
	Server struct {
		Address string `yaml:"address"`
	} `yaml:"server"`
	Providers    []providerConfig `yaml:"providers"`
	ModelPresets string           `yaml:"model_presets"`
}

type providerConfig struct {
	Name    string        `yaml:"name"`
	BaseURL string        `yaml:"base_url"`
	APIKey  string        `yaml:"api_key"`
	Models  []modelConfig `yaml:"models"`
}

type modelConfig struct {
	Alias string `yaml:"alias"`
	Model string `yaml:"model"`
}

type preset struct {
	Name          string  `json:"name"`
	Provider      string  `json:"provider"`
	Model         string  `json:"model"`
	UpstreamModel string  `json:"upstream_model"`
	Temperature   float64 `json:"temperature"`
	MaxTokens     int     `json:"max_tokens"`
}

type requestRecord struct {
	RequestedModel string `json:"requested_model"`
	Model          string `json:"model"`
	Provider       string `json:"provider"`
	Upstream       string `json:"upstream"`
	UpstreamModel  string `json:"upstream_model"`
	StatusCode     int    `json:"status_code"`
}

func main() {
	launch := flag.Bool("launch", false, "launch an isolated local gateway for the smoke test")
	liveProvider := flag.Bool("live-provider", false, "send a real completion to the configured provider")
	flag.Parse()
	if flag.NArg() != 0 || !*launch || !*liveProvider {
		fmt.Fprintln(os.Stderr, "usage: go run ./scripts/smoke-model-presets --launch --live-provider")
		os.Exit(2)
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "model preset smoke failed:", err)
		os.Exit(1)
	}
}

func run() error {
	apiKey := firstNonEmpty(os.Getenv("MODEL_PRESETS_API_KEY"), os.Getenv("OPENAI_API_KEY"))
	if apiKey == "" {
		return errors.New("set MODEL_PRESETS_API_KEY or OPENAI_API_KEY for the live provider")
	}
	baseURL := firstNonEmpty(os.Getenv("MODEL_PRESETS_BASE_URL"), os.Getenv("OPENAI_BASE_URL"), "https://api.openai.com/v1")
	parsedBase, err := url.Parse(baseURL)
	if err != nil || (parsedBase.Scheme != "http" && parsedBase.Scheme != "https") || parsedBase.Host == "" || parsedBase.User != nil {
		return errors.New("MODEL_PRESETS_BASE_URL must be a valid HTTP(S) provider URL without embedded credentials")
	}
	modelID := strings.TrimSpace(os.Getenv("MODEL_PRESETS_MODEL"))
	if modelID == "" {
		modelID = discoverModel(baseURL, apiKey)
	}

	root, err := findRoot()
	if err != nil {
		return err
	}
	if err := os.Chdir(root); err != nil {
		return fmt.Errorf("enter repository: %w", err)
	}
	tmpDir, err := os.MkdirTemp(root, ".smoke-model-presets-")
	if err != nil {
		return fmt.Errorf("create temporary smoke directory: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("choose local port: %w", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()

	config := gatewayConfig{ModelPresets: "model-presets.json"}
	config.Server.Address = fmt.Sprintf("127.0.0.1:%d", port)
	config.Providers = []providerConfig{{
		Name: "live-provider", BaseURL: baseURL, APIKey: "${MODEL_PRESETS_SMOKE_KEY}",
		Models: []modelConfig{{Alias: "live-model", Model: modelID}},
	}}
	configData, err := yaml.Marshal(config)
	if err != nil {
		return fmt.Errorf("encode temporary gateway config: %w", err)
	}
	configPath := filepath.Join(tmpDir, "gateway.yaml")
	if err := os.WriteFile(configPath, configData, 0600); err != nil {
		return fmt.Errorf("write temporary gateway config: %w", err)
	}

	binaryPath := filepath.Join(tmpDir, "llm-router")
	build := exec.Command("go", "build", "-o", binaryPath, "./cmd/llm-router")
	build.Dir = root
	if output, err := build.CombinedOutput(); err != nil {
		return fmt.Errorf("build gateway: %w\n%s", err, strings.TrimSpace(string(output)))
	}

	var logs bytes.Buffer
	server := exec.Command(binaryPath, "--config", configPath)
	server.Dir = root
	server.Env = withoutEnv(os.Environ(), "MODEL_PRESETS_SMOKE_KEY")
	server.Env = append(server.Env, "MODEL_PRESETS_SMOKE_KEY="+apiKey)
	server.Stdout = &logs
	server.Stderr = &logs
	if err := server.Start(); err != nil {
		return fmt.Errorf("start gateway: %w", err)
	}
	done := make(chan struct{})
	var processErr error
	go func() {
		processErr = server.Wait()
		close(done)
	}()
	defer func() {
		select {
		case <-done:
		default:
			_ = server.Process.Kill()
			<-done
		}
	}()

	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	client := &http.Client{Timeout: 2 * time.Minute}
	if err := waitReady(client, base+"/v1/models", done, &processErr, &logs); err != nil {
		return err
	}

	name := fmt.Sprintf("smoke-%d", time.Now().UnixNano())
	created, err := requestJSON[preset](client, http.MethodPost, base+"/dashboard/api/model-presets", map[string]any{
		"name": name, "provider": "live-provider", "model": "live-model", "temperature": 0.2, "max_tokens": 16,
	})
	if err != nil {
		return fmt.Errorf("create preset through dashboard API: %w", err)
	}
	if created.Name != name || created.Provider != "live-provider" || created.UpstreamModel != modelID {
		return fmt.Errorf("dashboard resolved preset unexpectedly: name=%q provider=%q upstream_model=%q", created.Name, created.Provider, created.UpstreamModel)
	}

	completion, err := requestJSON[struct {
		Model   string `json:"model"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}](client, http.MethodPost, base+"/v1/chat/completions", map[string]any{
		"model": name, "messages": []map[string]string{{"role": "user", "content": "Reply with the single word ready."}},
	})
	if err != nil {
		return fmt.Errorf("send live completion using preset name: %w", err)
	}
	if len(completion.Choices) == 0 || strings.TrimSpace(completion.Choices[0].Message.Content) == "" {
		return errors.New("live provider returned no completion content")
	}
	if completion.Model != "" && completion.Model != modelID {
		return fmt.Errorf("provider response model %q does not match resolved upstream model %q", completion.Model, modelID)
	}

	requests, err := requestJSON[struct {
		Requests []requestRecord `json:"requests"`
	}](client, http.MethodGet, base+"/api/requests?range=all", nil)
	if err != nil {
		return fmt.Errorf("read gateway request record: %w", err)
	}
	var found *requestRecord
	for i := range requests.Requests {
		if requests.Requests[i].RequestedModel == name {
			found = &requests.Requests[i]
			break
		}
	}
	expectedUpstream := fmt.Sprintf("live-provider (%s%s)", parsedBase.Host, strings.TrimRight(parsedBase.Path, "/"))
	if found == nil || found.Provider != "live-provider" || found.Model != "live-model" || found.UpstreamModel != modelID || found.Upstream != expectedUpstream || found.StatusCode != http.StatusOK {
		return fmt.Errorf("gateway did not record the expected resolved request: %#v", found)
	}

	fmt.Printf("Live completion succeeded with preset %q; dashboard resolved it to %s/%s, and the gateway recorded provider %s.\n", name, created.Provider, created.UpstreamModel, found.Provider)
	return nil
}

func waitReady(client *http.Client, endpoint string, done <-chan struct{}, processErr *error, logs *bytes.Buffer) error {
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-done:
			if *processErr != nil {
				return fmt.Errorf("gateway exited before becoming ready: %w\n%s", *processErr, strings.TrimSpace(logs.String()))
			}
			return fmt.Errorf("gateway exited before becoming ready: %s", strings.TrimSpace(logs.String()))
		default:
		}
		response, err := client.Get(endpoint)
		if err == nil {
			_ = response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return nil
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	return errors.New("gateway did not become ready within 30 seconds")
}

func requestJSON[T any](client *http.Client, method, endpoint string, body any) (T, error) {
	var result T
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return result, err
		}
		reader = bytes.NewReader(encoded)
	}
	request, err := http.NewRequest(method, endpoint, reader)
	if err != nil {
		return result, err
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := client.Do(request)
	if err != nil {
		return result, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return result, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return result, fmt.Errorf("%s %s returned HTTP %d: %s", method, endpoint, response.StatusCode, strings.TrimSpace(string(data)))
	}
	if len(data) == 0 || len(data) >= 4<<20 {
		return result, errors.New("response was empty or exceeded 4 MiB")
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return result, fmt.Errorf("decode response: %w", err)
	}
	return result, nil
}

func findRoot() (string, error) {
	current, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(current, "go.mod")); err == nil {
			return current, nil
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
		current = parent
	}
	_, source, _, ok := runtime.Caller(0)
	if ok {
		return filepath.Clean(filepath.Join(filepath.Dir(source), "../..")), nil
	}
	return "", errors.New("could not find repository root (go.mod)")
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func withoutEnv(environment []string, key string) []string {
	prefix := key + "="
	filtered := make([]string, 0, len(environment)+1)
	for _, value := range environment {
		if !strings.HasPrefix(value, prefix) {
			filtered = append(filtered, value)
		}
	}
	return filtered
}

func discoverModel(baseURL, apiKey string) string {
	parsed, _ := url.Parse(baseURL)
	parsed.Path = strings.TrimRight(parsed.Path, "/") + "/models"
	request, err := http.NewRequest(http.MethodGet, parsed.String(), nil)
	if err != nil {
		return "gpt-4o-mini"
	}
	request.Header.Set("Authorization", "Bearer "+apiKey)
	response, err := (&http.Client{Timeout: 8 * time.Second}).Do(request)
	if err != nil {
		return "gpt-4o-mini"
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "gpt-4o-mini"
	}
	var result struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(&result); err != nil {
		return "gpt-4o-mini"
	}
	first := ""
	for _, model := range result.Data {
		id := strings.TrimSpace(model.ID)
		if id == "" {
			continue
		}
		if first == "" {
			first = id
		}
		if id == "gpt-4o-mini" {
			return id
		}
	}
	if first != "" {
		return first
	}
	return "gpt-4o-mini"
}
