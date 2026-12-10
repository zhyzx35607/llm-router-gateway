package gateway

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/zhyzx35607/llm-router-gateway/gateway/prompt_templates"
)

const promptTemplatesPath = "/dashboard/api/prompt-templates"

func (g *Gateway) handlePromptTemplates(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, promptTemplatesPath)
	if path == "" {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, map[string]any{"templates": g.promptTemplates.List()})
		case http.MethodPost:
			var input prompt_templates.Template
			if err := decodePromptTemplate(w, r, &input); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			created, err := g.promptTemplates.Create(input)
			if err != nil {
				writePromptTemplateError(w, err)
				return
			}
			writeJSON(w, http.StatusCreated, created)
		default:
			w.Header().Set("Allow", "GET, POST")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
		return
	}

	switch path {
	case "/render":
		g.renderPromptTemplate(w, r)
		return
	case "/run":
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "prompt template id is required"})
		return
	case "/import":
		g.importPromptTemplates(w, r)
		return
	case "/export":
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename=\"prompt-templates.json\"")
		writeJSON(w, http.StatusOK, map[string]any{"templates": g.promptTemplates.List()})
		return
	}

	if !strings.HasPrefix(path, "/") {
		http.NotFound(w, r)
		return
	}
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	id := parts[0]
	if len(parts) == 2 && parts[1] == "run" {
		g.runPromptTemplate(w, r, id)
		return
	}
	if len(parts) == 2 && parts[1] == "duplicate" {
		g.duplicatePromptTemplate(w, r, id)
		return
	}
	if len(parts) != 1 {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case http.MethodGet:
		template, exists := g.promptTemplates.Get(id)
		if !exists {
			writePromptTemplateError(w, prompt_templates.ErrNotFound)
			return
		}
		writeJSON(w, http.StatusOK, template)
	case http.MethodPut:
		var input prompt_templates.Template
		if err := decodePromptTemplate(w, r, &input); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		updated, err := g.promptTemplates.Update(id, input)
		if err != nil {
			writePromptTemplateError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, updated)
	case http.MethodDelete:
		if err := g.promptTemplates.Delete(id); err != nil {
			writePromptTemplateError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.Header().Set("Allow", "GET, PUT, DELETE")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (g *Gateway) runPromptTemplate(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var input struct {
		Model  string            `json:"model"`
		Values map[string]string `json:"values"`
	}
	if err := decodePromptTemplate(w, r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if strings.TrimSpace(input.Model) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "model is required"})
		return
	}
	template, exists := g.promptTemplates.Get(id)
	if !exists {
		writePromptTemplateError(w, prompt_templates.ErrNotFound)
		return
	}
	rendered, err := prompt_templates.Render(template.Prompt, input.Values)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	requestBody, err := json.Marshal(map[string]any{
		"model":    strings.TrimSpace(input.Model),
		"messages": []map[string]string{{"role": "user", "content": rendered}},
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "could not encode chat request"})
		return
	}
	chatRequest := r.Clone(r.Context())
	chatRequest.Method = http.MethodPost
	chatRequest.URL.Path = "/v1/chat/completions"
	chatRequest.URL.RawPath = ""
	chatRequest.URL.RawQuery = ""
	chatRequest.Body = io.NopCloser(bytes.NewReader(requestBody))
	chatRequest.ContentLength = int64(len(requestBody))
	chatRequest.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	g.handleChat(response, chatRequest)
	result := response.Result()
	defer result.Body.Close()
	if result.StatusCode < http.StatusOK || result.StatusCode >= http.StatusMultipleChoices {
		copyResponseHeaders(w.Header(), result.Header)
		w.WriteHeader(result.StatusCode)
		_, _ = io.Copy(w, result.Body)
		return
	}
	var completion json.RawMessage
	if err := json.NewDecoder(result.Body).Decode(&completion); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "invalid chat completion response"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"rendered_prompt": rendered,
		"completion":      completion,
	})
}

func (g *Gateway) renderPromptTemplate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var input struct {
		Prompt string            `json:"prompt"`
		Values map[string]string `json:"values"`
	}
	if err := decodePromptTemplate(w, r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if strings.TrimSpace(input.Prompt) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "prompt is required"})
		return
	}
	rendered, err := prompt_templates.Render(input.Prompt, input.Values)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"rendered_prompt": rendered,
		"fields":          prompt_templates.Fields(input.Prompt),
	})
}

func (g *Gateway) duplicatePromptTemplate(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var input struct {
		Name string `json:"name"`
	}
	if err := decodePromptTemplate(w, r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	duplicated, err := g.promptTemplates.Duplicate(id, input.Name)
	if err != nil {
		writePromptTemplateError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, duplicated)
}

func (g *Gateway) importPromptTemplates(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
	data, err := io.ReadAll(r.Body)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid import body"})
		return
	}
	var templates []prompt_templates.Template
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		err = json.Unmarshal(trimmed, &templates)
	} else {
		var input struct {
			Templates []prompt_templates.Template `json:"templates"`
		}
		err = json.Unmarshal(trimmed, &input)
		templates = input.Templates
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid template import JSON"})
		return
	}
	imported, err := g.promptTemplates.Import(templates)
	if err != nil {
		writePromptTemplateError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"templates": imported})
}

func decodePromptTemplate(w http.ResponseWriter, r *http.Request, input any) error {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(input); err != nil {
		return fmt.Errorf("invalid request body")
	}
	return nil
}

func writePromptTemplateError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	if errors.Is(err, prompt_templates.ErrNotFound) {
		status = http.StatusNotFound
	} else if errors.Is(err, prompt_templates.ErrInvalid) {
		status = http.StatusBadRequest
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
