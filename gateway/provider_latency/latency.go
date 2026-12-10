// Package provider_latency compares configured OpenAI-compatible models using
// streaming requests to their real upstream endpoints.
package provider_latency

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const requestTimeout = 2 * time.Minute

// Model is the configured route information needed for a latency request.
type Model struct {
	ID            string
	Name          string
	Provider      string
	UpstreamModel string
	BaseURL       string
	APIKey        string
}

// Result contains the timings and response from one upstream request.
type Result struct {
	ModelID       string `json:"model_id"`
	Name          string `json:"name"`
	Provider      string `json:"provider"`
	UpstreamModel string `json:"upstream_model"`
	TTFTMS        *int64 `json:"ttft_ms"`
	TotalMS       int64  `json:"total_ms"`
	StatusCode    int    `json:"status_code,omitempty"`
	Status        string `json:"status"`
	Content       string `json:"content"`
	Error         string `json:"error,omitempty"`
}

// Compare sends one streaming completion request to every model concurrently.
func Compare(ctx context.Context, client *http.Client, models []Model, prompt, systemPrompt string) []Result {
	if client == nil {
		client = http.DefaultClient
	}
	results := make([]Result, len(models))
	var wg sync.WaitGroup
	for index, model := range models {
		wg.Add(1)
		go func(index int, model Model) {
			defer wg.Done()
			results[index] = compareOne(ctx, client, model, prompt, systemPrompt)
		}(index, model)
	}
	wg.Wait()
	return results
}

func compareOne(ctx context.Context, client *http.Client, model Model, prompt, systemPrompt string) (result Result) {
	result = Result{
		ModelID: model.ID, Name: model.Name, Provider: model.Provider,
		UpstreamModel: model.UpstreamModel, Status: "failed",
	}
	endpoint, err := completionURL(model.BaseURL)
	if err != nil {
		result.Error = "上游地址无效"
		return result
	}
	messages := make([]map[string]string, 0, 2)
	if strings.TrimSpace(systemPrompt) != "" {
		messages = append(messages, map[string]string{"role": "system", "content": systemPrompt})
	}
	messages = append(messages, map[string]string{"role": "user", "content": prompt})
	body, err := json.Marshal(map[string]any{
		"model": model.UpstreamModel, "messages": messages, "stream": true,
	})
	if err != nil {
		result.Error = "无法生成模型请求"
		return result
	}
	requestContext, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(requestContext, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		result.Error = "无法创建上游请求"
		return result
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "text/event-stream")
	if model.APIKey != "" {
		request.Header.Set("Authorization", "Bearer "+model.APIKey)
	}
	started := time.Now()
	defer func() {
		result.TotalMS = time.Since(started).Milliseconds()
	}()
	response, err := client.Do(request)
	if err != nil {
		result.Error = "上游请求失败，请检查网关连接和模型配置"
		return result
	}
	defer response.Body.Close()
	result.StatusCode = response.StatusCode
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		result.Error = fmt.Sprintf("上游返回 HTTP %d", response.StatusCode)
		return result
	}
	if err := readStream(response, started, &result); err != nil {
		result.Error = err.Error()
		return result
	}
	result.Status = "success"
	return result
}

func readStream(response *http.Response, started time.Time, result *Result) error {
	scanner := bufio.NewScanner(response.Body)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	var content strings.Builder
	firstTextReceived := false
	streamComplete := false
	defer func() {
		result.Content = content.String()
	}()
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			streamComplete = true
			break
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return errors.New("上游返回了无效的流式响应")
		}
		for _, choice := range chunk.Choices {
			if choice.Delta.Content == "" {
				continue
			}
			if !firstTextReceived {
				elapsed := time.Since(started).Milliseconds()
				result.TTFTMS = &elapsed
				firstTextReceived = true
			}
			content.WriteString(choice.Delta.Content)
		}
	}
	if err := scanner.Err(); err != nil {
		return errors.New("读取上游流式响应失败")
	}
	if !streamComplete {
		return errors.New("上游流式响应未正常结束")
	}
	return nil
}

func completionURL(base string) (string, error) {
	parsed, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
		return "", errors.New("invalid upstream URL")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/") + "/chat/completions"
	parsed.RawPath = ""
	return parsed.String(), nil
}
