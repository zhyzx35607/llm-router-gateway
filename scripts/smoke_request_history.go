// Command smoke_request_history exercises request history through the real
// llm-router process and a local OpenAI-compatible upstream.
package main

import (
	"encoding/json"
	"errors"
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
	"sync/atomic"
	"time"
)

const (
	providerName       = "smoke-history-provider"
	modelAlias         = "smoke-history-model"
	upstreamModel      = "smoke-history-upstream-model"
	providerSecret     = "smoke-history-provider-secret-4f8a"
	callerSecret       = "smoke-history-caller-secret-91c2"
	promptSecret       = "smoke-history-prompt-secret-a7d3"
	failureMarker      = "smoke-history-force-failure"
	successContent     = "smoke history success"
	gatewayReadyPeriod = 8 * time.Second
)

type historyRecord struct {
	ID            string `json:"id"`
	CreatedAt     string `json:"created_at"`
	Model         string `json:"model"`
	Provider      string `json:"provider"`
	Upstream      string `json:"upstream"`
	UpstreamModel string `json:"upstream_model"`
	StatusCode    int    `json:"status_code"`
	Status        string `json:"status"`
	Content       string `json:"content"`
	Attempts      []struct {
		Model         string `json:"model"`
		Provider      string `json:"provider"`
		UpstreamModel string `json:"upstream_model"`
	} `json:"attempts"`
	Usage *struct {
		TotalTokens int `json:"total_tokens"`
	} `json:"usage"`
}

type historyResponse struct {
	Requests []historyRecord `json:"requests"`
	Count    int             `json:"count"`
}

type requestDetail struct {
	Request       historyRecord   `json:"request"`
	ReplayRequest json.RawMessage `json:"replay_request"`
}

type chatResponse struct {
	StatusCode int
	RequestID  string
}

func main() {
	if err := run(); err != nil {
		// Keep diagnostics generic. The test data intentionally contains secret
		// sentinels, which must never be copied into the smoke test output.
		fmt.Fprintf(os.Stderr, "request history smoke failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("Request history smoke passed. Verified successful and failed requests, filters, details, and redaction.")
}

func run() error {
	repoRoot, err := findRepoRoot()
	if err != nil {
		return err
	}
	tmpDir, err := os.MkdirTemp("", "llm-router-request-history-smoke-")
	if err != nil {
		return fmt.Errorf("create temporary directory: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	upstream, upstreamURL, upstreamState := startUpstream()
	defer upstream.Close()

	gatewayPort, err := freePort()
	if err != nil {
		return fmt.Errorf("allocate gateway port: %w", err)
	}
	configPath := filepath.Join(tmpDir, "gateway.yaml")
	config := fmt.Sprintf(`server:
  address: "127.0.0.1:%d"
providers:
  - name: %s
    base_url: %s/v1
    api_key: %s
    models:
      - alias: %s
        model: %s
`, gatewayPort, providerName, upstreamURL, providerSecret, modelAlias, upstreamModel)
	if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
		return fmt.Errorf("write gateway config: %w", err)
	}

	binaryPath := filepath.Join(tmpDir, "llm-router")
	build := exec.Command("go", "build", "-o", binaryPath, "./cmd/llm-router")
	build.Dir = repoRoot
	if output, err := build.CombinedOutput(); err != nil {
		return fmt.Errorf("build gateway: %w (%d bytes of compiler output)", err, len(output))
	}

	gateway := exec.Command(binaryPath, "--config", configPath)
	gateway.Dir = repoRoot
	gateway.Env = append(os.Environ(), "HOME="+tmpDir, "TMPDIR="+tmpDir)
	var gatewayOutput strings.Builder
	gateway.Stdout = &gatewayOutput
	gateway.Stderr = &gatewayOutput
	if err := gateway.Start(); err != nil {
		return fmt.Errorf("start gateway: %w", err)
	}
	defer stopProcess(gateway)

	gatewayURL := fmt.Sprintf("http://127.0.0.1:%d", gatewayPort)
	client := &http.Client{Timeout: 4 * time.Second}
	if err := waitForGateway(client, gatewayURL, gateway, gatewayReadyPeriod); err != nil {
		return err
	}
	if err := verifyModels(client, gatewayURL); err != nil {
		return err
	}

	successBody := fmt.Sprintf(`{"model":"%s","messages":[{"role":"user","content":"%s"}]}`, modelAlias, promptSecret)
	success, err := postChat(client, gatewayURL, successBody)
	if err != nil {
		return err
	}
	if success.StatusCode != http.StatusOK || success.RequestID == "" {
		return errors.New("successful chat request did not return HTTP 200 and a request ID")
	}

	failureBody := fmt.Sprintf(`{"model":"%s","messages":[{"role":"user","content":"%s"}]}`, modelAlias, failureMarker)
	failure, err := postChat(client, gatewayURL, failureBody)
	if err != nil {
		return err
	}
	if failure.StatusCode != http.StatusInternalServerError || failure.RequestID == "" || failure.RequestID == success.RequestID {
		return errors.New("failed chat request did not return a distinct HTTP 500 request ID")
	}
	if !upstreamState.authenticated.Load() || upstreamState.requests.Load() < 2 {
		return errors.New("local upstream did not receive authenticated success and failure requests")
	}

	all, allRaw, err := getHistory(client, gatewayURL, url.Values{"range": {"all"}})
	if err != nil {
		return err
	}
	if all.Count != 2 || len(all.Requests) != 2 {
		return errors.New("request history did not return both requests")
	}
	if containsAny(allRaw, providerSecret, callerSecret, promptSecret, "replay_request") {
		return errors.New("request history list contains sensitive data")
	}

	byID := make(map[string]historyRecord, len(all.Requests))
	for _, record := range all.Requests {
		byID[record.ID] = record
	}
	successRecord, successOK := byID[success.RequestID]
	failureRecord, failureOK := byID[failure.RequestID]
	if !successOK || !failureOK {
		return errors.New("request history omitted one of the request IDs")
	}
	if successRecord.Status != "completed" || successRecord.StatusCode != http.StatusOK || successRecord.Model != modelAlias || successRecord.Provider != providerName || successRecord.UpstreamModel != upstreamModel || successRecord.Content != successContent {
		return errors.New("successful request history record has unexpected fields")
	}
	if successRecord.Usage == nil || successRecord.Usage.TotalTokens != 6 || len(successRecord.Attempts) != 1 {
		return errors.New("successful request history record has unexpected usage or attempts")
	}
	if failureRecord.Status != "failed" || failureRecord.StatusCode != http.StatusInternalServerError || failureRecord.Model != modelAlias || failureRecord.Provider != providerName || len(failureRecord.Attempts) != 1 {
		return errors.New("failed request history record has unexpected fields")
	}

	if err := expectHistoryCount(client, gatewayURL, url.Values{"range": {"all"}, "status": {"completed"}}, 1, "completed status"); err != nil {
		return err
	}
	if err := expectHistoryCount(client, gatewayURL, url.Values{"range": {"all"}, "status": {"failed"}}, 1, "failed status"); err != nil {
		return err
	}
	if err := expectHistoryCount(client, gatewayURL, url.Values{"range": {"all"}, "upstream": {providerName}}, 2, "provider"); err != nil {
		return err
	}
	if err := expectHistoryCount(client, gatewayURL, url.Values{"range": {"all"}, "request_id": {failure.RequestID}}, 1, "request ID"); err != nil {
		return err
	}
	createdAt, err := time.Parse(time.RFC3339Nano, successRecord.CreatedAt)
	if err != nil {
		return errors.New("successful request history record has an invalid timestamp")
	}
	date := createdAt.UTC().Format("2006-01-02")
	if err := expectHistoryCount(client, gatewayURL, url.Values{"from": {date}, "to": {date}}, 2, "date"); err != nil {
		return err
	}

	detail, detailRaw, err := getDetail(client, gatewayURL, success.RequestID)
	if err != nil {
		return err
	}
	if detail.Request.ID != successRecord.ID || detail.Request.Status != successRecord.Status || detail.Request.StatusCode != successRecord.StatusCode || detail.Request.Provider != successRecord.Provider || detail.Request.Upstream != successRecord.Upstream {
		return errors.New("request detail does not match its history record")
	}
	if len(detail.ReplayRequest) == 0 || string(detail.ReplayRequest) == "null" || !strings.Contains(string(detail.ReplayRequest), promptSecret) {
		return errors.New("request detail did not include the replay input")
	}
	if containsAny(detailRaw, providerSecret, callerSecret) {
		return errors.New("request detail contains credentials")
	}
	return nil
}

type upstreamState struct {
	authenticated atomic.Bool
	requests      atomic.Int32
}

func startUpstream() (*http.Server, string, *upstreamState) {
	state := &upstreamState{}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		state.requests.Add(1)
		if r.Header.Get("Authorization") != "Bearer "+providerSecret {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		state.authenticated.Store(true)
		var input struct {
			Model    string `json:"model"`
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input.Model != upstreamModel || len(input.Messages) == 0 {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(input.Messages[0].Content, failureMarker) {
			w.WriteHeader(http.StatusInternalServerError)
			// This sentinel confirms that the upstream error path was exercised.
			// The caller and history checks ensure it is not persisted as a secret.
			_, _ = fmt.Fprintf(w, `{"error":{"message":"upstream failure %s"}}`, providerSecret)
			return
		}
		_, _ = fmt.Fprintf(w, `{"model":"%s","choices":[{"message":{"content":"%s"}}],"usage":{"prompt_tokens":4,"completion_tokens":2,"total_tokens":6}}`, upstreamModel, successContent)
	})
	listener := mustListenLocal()
	server := &http.Server{Handler: mux}
	go func() { _ = server.Serve(listener) }()
	return server, "http://" + listener.Addr().String(), state
}

func mustListenLocal() net.Listener {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	return listener
}

func freePort() (int, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port, nil
}

func postChat(client *http.Client, gatewayURL, body string) (chatResponse, error) {
	request, err := http.NewRequest(http.MethodPost, gatewayURL+"/v1/chat/completions", strings.NewReader(body))
	if err != nil {
		return chatResponse{}, errors.New("create chat request")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+callerSecret)
	response, err := client.Do(request)
	if err != nil {
		return chatResponse{}, errors.New("send chat request")
	}
	defer response.Body.Close()
	if _, err := io.Copy(io.Discard, response.Body); err != nil {
		return chatResponse{}, errors.New("read chat response")
	}
	return chatResponse{StatusCode: response.StatusCode, RequestID: response.Header.Get("X-LLM-Router-Request-ID")}, nil
}

func verifyModels(client *http.Client, gatewayURL string) error {
	body, status, err := getBytes(client, gatewayURL+"/v1/models")
	if err != nil || status != http.StatusOK {
		return errors.New("gateway did not serve /v1/models")
	}
	var response struct {
		Data []struct {
			ID      string `json:"id"`
			OwnedBy string `json:"owned_by"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &response); err != nil || len(response.Data) != 1 || response.Data[0].ID != modelAlias || response.Data[0].OwnedBy != providerName {
		return errors.New("gateway model discovery returned unexpected data")
	}
	return nil
}

func waitForGateway(client *http.Client, gatewayURL string, process *exec.Cmd, period time.Duration) error {
	deadline := time.Now().Add(period)
	for time.Now().Before(deadline) {
		if process.ProcessState != nil {
			return errors.New("gateway exited before becoming ready")
		}
		body, status, err := getBytes(client, gatewayURL+"/v1/models")
		if err == nil && status == http.StatusOK && len(body) > 0 {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return errors.New("gateway did not become ready")
}

func getHistory(client *http.Client, gatewayURL string, query url.Values) (historyResponse, []byte, error) {
	body, status, err := getBytes(client, gatewayURL+"/api/requests?"+query.Encode())
	if err != nil || status != http.StatusOK {
		return historyResponse{}, nil, errors.New("request history endpoint returned an error")
	}
	var result historyResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return historyResponse{}, nil, errors.New("request history endpoint returned invalid JSON")
	}
	return result, body, nil
}

func expectHistoryCount(client *http.Client, gatewayURL string, query url.Values, expected int, label string) error {
	result, _, err := getHistory(client, gatewayURL, query)
	if err != nil {
		return err
	}
	if result.Count != expected || len(result.Requests) != expected {
		return fmt.Errorf("request history %s filter returned an unexpected count", label)
	}
	return nil
}

func getDetail(client *http.Client, gatewayURL, requestID string) (requestDetail, []byte, error) {
	body, status, err := getBytes(client, gatewayURL+"/api/requests/"+url.PathEscape(requestID))
	if err != nil || status != http.StatusOK {
		return requestDetail{}, nil, errors.New("request detail endpoint returned an error")
	}
	var result requestDetail
	if err := json.Unmarshal(body, &result); err != nil {
		return requestDetail{}, nil, errors.New("request detail endpoint returned invalid JSON")
	}
	return result, body, nil
}

func getBytes(client *http.Client, endpoint string) ([]byte, int, error) {
	response, err := client.Get(endpoint)
	if err != nil {
		return nil, 0, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return nil, response.StatusCode, err
	}
	return body, response.StatusCode, nil
}

func containsAny(body []byte, values ...string) bool {
	text := string(body)
	for _, value := range values {
		if strings.Contains(text, value) {
			return true
		}
	}
	return false
}

func stopProcess(process *exec.Cmd) {
	if process.Process == nil {
		return
	}
	_ = process.Process.Kill()
	_ = process.Wait()
}

func findRepoRoot() (string, error) {
	candidates := []string{}
	if workingDirectory, err := os.Getwd(); err == nil {
		candidates = append(candidates, workingDirectory)
	}
	if _, sourcePath, _, ok := runtime.Caller(0); ok {
		candidates = append(candidates, filepath.Dir(sourcePath))
	}
	for _, candidate := range candidates {
		for directory := candidate; ; directory = filepath.Dir(directory) {
			if fileExists(filepath.Join(directory, "go.mod")) && fileExists(filepath.Join(directory, "cmd", "llm-router", "main.go")) {
				return directory, nil
			}
			parent := filepath.Dir(directory)
			if parent == directory {
				break
			}
		}
	}
	return "", errors.New("could not locate repository root")
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
