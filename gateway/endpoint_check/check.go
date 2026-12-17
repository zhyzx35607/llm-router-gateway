// Package endpoint_check probes OpenAI-compatible provider model endpoints.
package endpoint_check

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	StatusSuccess     = "success"
	StatusUnreachable = "unreachable"
	StatusConfigError = "config_error"

	requestTimeout = 5 * time.Second
)

// Target contains the connection settings for one provider.
type Target struct {
	Name    string
	BaseURL string
	APIKey  string
}

// Result describes the outcome of a single endpoint check.
type Result struct {
	Name       string
	Status     string
	Message    string
	DurationMS int64
	StatusCode int
}

// Check requests the target's /models endpoint using an optional Bearer key.
func Check(ctx context.Context, target Target) Result {
	return check(ctx, newHTTPClient(), target)
}

// CheckAll checks each target concurrently and preserves the input order.
func CheckAll(ctx context.Context, targets []Target) []Result {
	results := make([]Result, len(targets))
	client := newHTTPClient()
	var wait sync.WaitGroup
	for index, target := range targets {
		wait.Add(1)
		go func(index int, target Target) {
			defer wait.Done()
			results[index] = check(ctx, client, target)
		}(index, target)
	}
	wait.Wait()
	return results
}

func newHTTPClient() *http.Client {
	return &http.Client{
		Timeout: requestTimeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func check(ctx context.Context, client *http.Client, target Target) Result {
	started := time.Now()
	result := Result{Name: target.Name}
	finish := func(status, message string) Result {
		result.Status = status
		result.Message = message
		result.DurationMS = time.Since(started).Milliseconds()
		return result
	}

	endpoint, err := modelsEndpoint(target.BaseURL)
	if err != nil {
		return finish(StatusConfigError, "配置错误：服务商 API 地址无效，请检查 HTTP(S) 地址格式。")
	}
	if strings.ContainsAny(target.APIKey, "\r\n") {
		return finish(StatusConfigError, "配置错误：API Key 包含无效字符。")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return finish(StatusConfigError, "配置错误：无法构造服务商检查请求，请检查 API 地址。")
	}
	request.Header.Set("Accept", "application/json")
	if target.APIKey != "" {
		request.Header.Set("Authorization", "Bearer "+target.APIKey)
	}

	response, err := client.Do(request)
	if err != nil {
		if isTimeout(err) {
			return finish(StatusUnreachable, "请求超时，服务暂时不可用。")
		}
		return finish(StatusUnreachable, "无法连接服务，服务暂时不可用。")
	}
	defer response.Body.Close()
	result.StatusCode = response.StatusCode
	if response.StatusCode >= http.StatusOK && response.StatusCode < http.StatusMultipleChoices {
		return finish(StatusSuccess, "服务可访问。")
	}
	if response.StatusCode == http.StatusRequestTimeout || response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= http.StatusInternalServerError {
		return finish(StatusUnreachable, "服务暂时不可用（HTTP "+strconv.Itoa(response.StatusCode)+"），请稍后重试。")
	}
	return finish(StatusConfigError, configErrorMessage(response.StatusCode))
}

func isTimeout(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var networkError net.Error
	return errors.As(err, &networkError) && networkError.Timeout()
}

func configErrorMessage(statusCode int) string {
	switch statusCode {
	case http.StatusBadRequest:
		return "配置错误：服务商拒绝了 /models 请求（HTTP 400），请检查 API 地址和接口兼容性。"
	case http.StatusUnauthorized:
		return "配置错误：认证失败（HTTP 401），请检查 API Key。"
	case http.StatusForbidden:
		return "配置错误：访问被拒绝（HTTP 403），请检查 API Key 权限或服务商访问策略。"
	case http.StatusNotFound:
		return "配置错误：未找到 /models 接口（HTTP 404），请检查 API 地址。"
	default:
		return "配置错误：服务商拒绝了请求（HTTP " + strconv.Itoa(statusCode) + "），请检查 API 地址、认证和权限。"
	}
}

func modelsEndpoint(baseURL string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil || parsed.Opaque != "" {
		return "", errors.New("invalid provider base URL")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/") + "/models"
	parsed.RawPath = ""
	return parsed.String(), nil
}
