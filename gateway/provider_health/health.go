// Package provider_health probes OpenAI-compatible providers and reports which
// configured models they currently advertise.
package provider_health

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const degradedAfter = time.Second

// Capabilities describes the request types a model accepts.
type Capabilities struct {
	Text   bool `json:"text"`
	Vision bool `json:"vision"`
	Tools  bool `json:"tools"`
	Speech bool `json:"speech"`
}

// Model is the configured model identity used as probe input.
type Model struct {
	Alias        string       `json:"alias"`
	ID           string       `json:"id"`
	Capabilities Capabilities `json:"capabilities"`
}

// Provider is the configured provider identity used as probe input.
type Provider struct {
	Name    string  `json:"name"`
	BaseURL string  `json:"base_url"`
	APIKey  string  `json:"-"`
	Models  []Model `json:"models"`
}

// ModelResult is the latest availability result for a configured model.
type ModelResult struct {
	ID           string       `json:"id"`
	Alias        string       `json:"alias"`
	Status       string       `json:"status"`
	LatencyMS    int64        `json:"latency_ms"`
	Error        string       `json:"error,omitempty"`
	Capabilities Capabilities `json:"capabilities"`
}

// ProviderResult is the latest availability result for a provider.
type ProviderResult struct {
	Name      string        `json:"name"`
	Status    string        `json:"status"`
	CheckedAt string        `json:"checked_at"`
	LatencyMS int64         `json:"latency_ms"`
	Error     string        `json:"error,omitempty"`
	Models    []ModelResult `json:"models"`
}

// Report contains one completed probe run.
type Report struct {
	CheckedAt string           `json:"checked_at"`
	Providers []ProviderResult `json:"providers"`
}

// Check requests each provider's OpenAI-compatible /models endpoint and
// matches its response against the configured model IDs.
func Check(ctx context.Context, providers []Provider) Report {
	report := Report{Providers: make([]ProviderResult, len(providers))}
	client := &http.Client{Timeout: 5 * time.Second}
	var wg sync.WaitGroup
	for i, provider := range providers {
		wg.Add(1)
		go func(i int, provider Provider) {
			defer wg.Done()
			report.Providers[i] = checkProvider(ctx, client, provider)
		}(i, provider)
	}
	wg.Wait()
	report.CheckedAt = time.Now().UTC().Format(time.RFC3339Nano)
	return report
}

type modelList struct {
	Data []struct {
		ID           string        `json:"id"`
		Capabilities *Capabilities `json:"capabilities"`
	} `json:"data"`
}

func checkProvider(ctx context.Context, client *http.Client, provider Provider) ProviderResult {
	started := time.Now()
	result := ProviderResult{
		Name:   provider.Name,
		Status: "unavailable",
		Models: make([]ModelResult, 0, len(provider.Models)),
	}
	endpoint, err := modelsEndpoint(provider.BaseURL)
	if err == nil {
		var request *http.Request
		request, err = http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err == nil {
			request.Header.Set("Accept", "application/json")
			if provider.APIKey != "" {
				request.Header.Set("Authorization", "Bearer "+provider.APIKey)
			}
			var response *http.Response
			response, err = client.Do(request)
			if err == nil {
				defer response.Body.Close()
				if response.StatusCode < 200 || response.StatusCode >= 300 {
					body, _ := io.ReadAll(io.LimitReader(response.Body, 512))
					detail := strings.TrimSpace(string(body))
					err = fmt.Errorf("GET /models returned %s", response.Status)
					if detail != "" {
						err = fmt.Errorf("%w: %s", err, detail)
					}
				} else {
					var models modelList
					if decodeErr := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&models); decodeErr != nil {
						err = fmt.Errorf("decode /models response: %w", decodeErr)
					} else {
						available := make(map[string]*Capabilities, len(models.Data))
						for _, model := range models.Data {
							available[model.ID] = model.Capabilities
						}
						result.LatencyMS = time.Since(started).Milliseconds()
						result.Status = "healthy"
						if result.LatencyMS >= degradedAfter.Milliseconds() {
							result.Status = "degraded"
						}
						for _, configured := range provider.Models {
							modelResult := ModelResult{
								ID: configured.ID, Alias: configured.Alias, Status: "healthy",
								LatencyMS: result.LatencyMS, Capabilities: configuredCapabilities(configured.Capabilities),
							}
							modelCapabilities, exists := available[configured.ID]
							if !exists {
								modelResult.Status = "unavailable"
								modelResult.Error = fmt.Sprintf("model %q is not listed by provider", configured.ID)
								if result.Status == "healthy" {
									result.Status = "degraded"
								}
							} else if modelCapabilities != nil {
								modelResult.Capabilities = *modelCapabilities
							}
							if result.LatencyMS >= degradedAfter.Milliseconds() && modelResult.Status == "healthy" {
								modelResult.Status = "degraded"
								modelResult.Error = "provider response took at least 1 second"
							}
							result.Models = append(result.Models, modelResult)
						}
					}
				}
			}
		}
	}
	result.LatencyMS = time.Since(started).Milliseconds()
	result.CheckedAt = time.Now().UTC().Format(time.RFC3339Nano)
	if err != nil {
		result.Error = err.Error()
		for _, configured := range provider.Models {
			result.Models = append(result.Models, ModelResult{
				ID: configured.ID, Alias: configured.Alias, Status: "unavailable",
				LatencyMS: result.LatencyMS, Error: err.Error(),
				Capabilities: configuredCapabilities(configured.Capabilities),
			})
		}
	}
	return result
}

func configuredCapabilities(capabilities Capabilities) Capabilities {
	if capabilities == (Capabilities{}) {
		return Capabilities{Text: true}
	}
	return capabilities
}

func modelsEndpoint(baseURL string) (string, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
		return "", fmt.Errorf("provider base URL must be an HTTP(S) URL without credentials")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/") + "/models"
	parsed.RawPath = ""
	return parsed.String(), nil
}
