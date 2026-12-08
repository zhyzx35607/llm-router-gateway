// Package audio_transcription relays the OpenAI-compatible audio transcription
// request to a configured provider.
package audio_transcription

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"path"
	"path/filepath"
	"strings"
)

const (
	maxAudioBytes    = 25 << 20
	maxRequestBytes  = maxAudioBytes + (1 << 20)
	maxResponseBytes = 8 << 20
)

// Model contains the configured upstream target for one gateway model alias.
type Model struct {
	UpstreamModel string
	BaseURL       string
	APIKey        string
}

// ResolveModels finds the ordered upstream targets for an alias and request.
// The request is available so the gateway can honor routing profile headers.
type ResolveModels func(r *http.Request, alias string) ([]Model, error)

// NewHandler returns a handler for POST /v1/audio/transcriptions. It accepts
// file, model, and an optional language field.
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
			http.Error(w, "transcription model resolver is unavailable", http.StatusInternalServerError)
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)
		parseErr := r.ParseMultipartForm(1 << 20)
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
		if parseErr != nil {
			var maxBytesError *http.MaxBytesError
			if errors.As(parseErr, &maxBytesError) {
				http.Error(w, "audio upload exceeds 25 MiB", http.StatusRequestEntityTooLarge)
				return
			}
			http.Error(w, "expected multipart fields file, model, and optional language", http.StatusBadRequest)
			return
		}
		form := r.MultipartForm
		if form == nil || len(form.File["file"]) != 1 {
			http.Error(w, "exactly one audio file is required", http.StatusBadRequest)
			return
		}
		if hasUnexpectedFormFields(form) {
			http.Error(w, "supported fields are file, model, and language", http.StatusBadRequest)
			return
		}
		alias, err := singleValue(form.Value, "model", true)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		language, err := singleValue(form.Value, "language", false)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if len(language) > 64 {
			http.Error(w, "language must be at most 64 characters", http.StatusBadRequest)
			return
		}

		models, err := resolve(r, alias)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if len(models) == 0 {
			http.Error(w, "model is not configured", http.StatusBadRequest)
			return
		}

		fileHeader := form.File["file"][0]
		if fileHeader.Size <= 0 {
			http.Error(w, "audio file must not be empty", http.StatusBadRequest)
			return
		}
		if fileHeader.Size > maxAudioBytes {
			http.Error(w, "audio upload exceeds 25 MiB", http.StatusRequestEntityTooLarge)
			return
		}
		file, err := fileHeader.Open()
		if err != nil {
			http.Error(w, "could not read audio file", http.StatusBadRequest)
			return
		}
		audio, err := io.ReadAll(io.LimitReader(file, maxAudioBytes+1))
		_ = file.Close()
		if err != nil {
			http.Error(w, "could not read audio file", http.StatusBadRequest)
			return
		}
		if len(audio) == 0 {
			http.Error(w, "audio file must not be empty", http.StatusBadRequest)
			return
		}
		if len(audio) > maxAudioBytes {
			http.Error(w, "audio upload exceeds 25 MiB", http.StatusRequestEntityTooLarge)
			return
		}
		for index, model := range models {
			response, err := sendTranscription(r, client, model, fileHeader, audio, language)
			if err != nil {
				if index < len(models)-1 {
					continue
				}
				http.Error(w, "upstream transcription request failed", http.StatusBadGateway)
				return
			}
			responseBody, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
			_ = response.Body.Close()
			if err != nil || len(responseBody) > maxResponseBytes {
				if index < len(models)-1 {
					continue
				}
				http.Error(w, "could not read upstream transcription response", http.StatusBadGateway)
				return
			}
			if (response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= http.StatusInternalServerError) && index < len(models)-1 {
				continue
			}
			if response.StatusCode >= 200 && response.StatusCode < 300 {
				var result struct {
					Text *string `json:"text"`
				}
				if err := json.Unmarshal(responseBody, &result); err != nil || result.Text == nil {
					http.Error(w, "upstream returned an invalid transcription response", http.StatusBadGateway)
					return
				}
				responseBody, _ = json.Marshal(struct {
					Text string `json:"text"`
				}{Text: *result.Text})
				w.Header().Set("Content-Type", "application/json")
			} else if contentType := response.Header.Get("Content-Type"); contentType != "" {
				w.Header().Set("Content-Type", contentType)
			}
			for _, name := range []string{"Cache-Control", "X-Request-Id", "Retry-After"} {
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

func sendTranscription(r *http.Request, client *http.Client, model Model, fileHeader *multipart.FileHeader, audio []byte, language string) (*http.Response, error) {
	endpoint, err := transcriptionURL(model.BaseURL)
	if err != nil {
		return nil, err
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	filename := path.Base(strings.ReplaceAll(fileHeader.Filename, "\\", "/"))
	if filename == "." || filename == "/" || filename == "" {
		filename = "audio"
	}
	partType := fileHeader.Header.Get("Content-Type")
	if partType == "" {
		partType = mime.TypeByExtension(filepath.Ext(filename))
	}
	if partType == "" {
		partType = "application/octet-stream"
	}
	partHeader := make(textproto.MIMEHeader)
	partHeader.Set("Content-Disposition", mime.FormatMediaType("form-data", map[string]string{
		"name": "file", "filename": filename,
	}))
	partHeader.Set("Content-Type", partType)
	part, err := writer.CreatePart(partHeader)
	if err == nil {
		_, err = part.Write(audio)
	}
	if err == nil {
		err = writer.WriteField("model", model.UpstreamModel)
	}
	if err == nil && language != "" {
		err = writer.WriteField("language", language)
	}
	if err == nil {
		err = writer.Close()
	}
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(r.Context(), http.MethodPost, endpoint, &body)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.Header.Set("Accept", "application/json")
	if model.APIKey != "" {
		request.Header.Set("Authorization", "Bearer "+model.APIKey)
	}
	return client.Do(request)
}

func hasUnexpectedFormFields(form *multipart.Form) bool {
	for key := range form.Value {
		if key != "model" && key != "language" {
			return true
		}
	}
	for key := range form.File {
		if key != "file" {
			return true
		}
	}
	return false
}

func singleValue(values map[string][]string, name string, required bool) (string, error) {
	entries := values[name]
	if len(entries) == 0 {
		if required {
			return "", fmt.Errorf("%s is required", name)
		}
		return "", nil
	}
	if len(entries) != 1 {
		return "", fmt.Errorf("%s must appear once", name)
	}
	value := strings.TrimSpace(entries[0])
	if value == "" && required {
		return "", fmt.Errorf("%s is required", name)
	}
	return value, nil
}

func transcriptionURL(base string) (string, error) {
	parsed, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil {
		return "", err
	}
	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
		return "", fmt.Errorf("upstream must be an HTTP(S) URL")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/") + "/audio/transcriptions"
	return parsed.String(), nil
}
