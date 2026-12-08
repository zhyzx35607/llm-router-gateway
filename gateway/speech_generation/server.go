// Package speech_generation relays OpenAI-compatible speech generation
// requests to configured providers.
package speech_generation

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
)

const (
	maxRequestBytes  = 64 << 10
	maxInputRunes    = 4096
	maxResponseBytes = 32 << 20
)

var supportedVoices = map[string]bool{
	"alloy": true, "ash": true, "ballad": true, "coral": true,
	"echo": true, "fable": true, "onyx": true, "nova": true,
	"sage": true, "shimmer": true, "verse": true, "marin": true,
	"cedar": true,
}

// Model contains the configured upstream target for one gateway model alias.
type Model struct {
	UpstreamModel string
	BaseURL       string
	APIKey        string
}

// ResolveModels finds the ordered upstream targets for an alias and request.
// The request is available so the gateway can honor routing profile headers.
type ResolveModels func(r *http.Request, alias string) ([]Model, error)

type speechRequest struct {
	Model          string `json:"model"`
	Input          string `json:"input"`
	Voice          string `json:"voice"`
	ResponseFormat string `json:"response_format,omitempty"`
}

// NewHandler returns a handler for POST /v1/audio/speech. The only output
// format is MP3.
func NewHandler(resolve ResolveModels, client *http.Client) http.Handler {
	if client == nil {
		client = &http.Client{}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if resolve == nil {
			http.Error(w, "speech model resolver is unavailable", http.StatusInternalServerError)
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		var input speechRequest
		if err := decoder.Decode(&input); err != nil {
			var maxBytesError *http.MaxBytesError
			if errors.As(err, &maxBytesError) {
				http.Error(w, "speech request exceeds 64 KiB", http.StatusRequestEntityTooLarge)
				return
			}
			http.Error(w, "expected JSON fields model, input, voice, and optional response_format", http.StatusBadRequest)
			return
		}
		var trailing any
		if err := decoder.Decode(&trailing); err != io.EOF {
			http.Error(w, "request must contain exactly one JSON object", http.StatusBadRequest)
			return
		}
		input.Model = strings.TrimSpace(input.Model)
		input.Voice = strings.TrimSpace(input.Voice)
		if input.Model == "" {
			http.Error(w, "model is required", http.StatusBadRequest)
			return
		}
		if strings.TrimSpace(input.Input) == "" {
			http.Error(w, "input is required", http.StatusBadRequest)
			return
		}
		if len([]rune(input.Input)) > maxInputRunes {
			http.Error(w, "input must be at most 4096 characters", http.StatusBadRequest)
			return
		}
		if !supportedVoices[input.Voice] {
			http.Error(w, "voice is not supported", http.StatusBadRequest)
			return
		}
		if input.ResponseFormat != "" && input.ResponseFormat != "mp3" {
			http.Error(w, "only mp3 response_format is supported", http.StatusBadRequest)
			return
		}

		models, err := resolve(r, input.Model)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if len(models) == 0 {
			http.Error(w, "model is not configured", http.StatusBadRequest)
			return
		}
		for index, model := range models {
			response, err := sendSpeech(r, client, model, input)
			if err != nil {
				if index < len(models)-1 {
					continue
				}
				http.Error(w, "upstream speech request failed", http.StatusBadGateway)
				return
			}
			responseBody, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
			_ = response.Body.Close()
			if err != nil || len(responseBody) > maxResponseBytes {
				if index < len(models)-1 {
					continue
				}
				http.Error(w, "could not read upstream speech response", http.StatusBadGateway)
				return
			}
			if (response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= http.StatusInternalServerError) && index < len(models)-1 {
				continue
			}
			if response.StatusCode >= 200 && response.StatusCode < 300 {
				if len(responseBody) == 0 || !isMP3(response.Header.Get("Content-Type")) {
					http.Error(w, "upstream returned an invalid MP3 response", http.StatusBadGateway)
					return
				}
				w.Header().Set("Content-Type", "audio/mpeg")
				w.Header().Set("Content-Length", fmt.Sprint(len(responseBody)))
				w.Header().Set("Cache-Control", "no-store")
				for _, name := range []string{"X-Request-Id", "Retry-After"} {
					if value := response.Header.Get(name); value != "" {
						w.Header().Set(name, value)
					}
				}
				w.WriteHeader(response.StatusCode)
				_, _ = w.Write(responseBody)
				return
			}
			if contentType := response.Header.Get("Content-Type"); contentType != "" {
				w.Header().Set("Content-Type", contentType)
			} else {
				w.Header().Set("Content-Type", "application/json")
			}
			for _, name := range []string{"X-Request-Id", "Retry-After"} {
				if value := response.Header.Get(name); value != "" {
					w.Header().Set(name, value)
				}
			}
			w.WriteHeader(response.StatusCode)
			_, _ = w.Write(responseBody)
			return
		}
	})
}

func sendSpeech(r *http.Request, client *http.Client, model Model, input speechRequest) (*http.Response, error) {
	endpoint, err := speechURL(model.BaseURL)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(map[string]string{
		"model":           model.UpstreamModel,
		"input":           input.Input,
		"voice":           input.Voice,
		"response_format": "mp3",
	})
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(r.Context(), http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "audio/mpeg")
	if model.APIKey != "" {
		request.Header.Set("Authorization", "Bearer "+model.APIKey)
	}
	return client.Do(request)
}

func isMP3(contentType string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	return err == nil && (mediaType == "audio/mpeg" || mediaType == "audio/mp3")
}

func speechURL(base string) (string, error) {
	parsed, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil {
		return "", err
	}
	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
		return "", fmt.Errorf("upstream must be an HTTP(S) URL")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/") + "/audio/speech"
	return parsed.String(), nil
}
