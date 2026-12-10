package gateway

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/zhyzx35607/llm-router-gateway/gateway/prompt_library"
)

const promptLibraryPath = "/dashboard/api/prompt-library"

func (g *Gateway) handlePromptLibrary(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, promptLibraryPath)
	if path == "" {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, map[string]any{"templates": g.promptLibrary.List()})
		case http.MethodPost:
			input, err := decodePromptLibraryInput(w, r)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			created, err := g.promptLibrary.Create(input)
			if err != nil {
				writePromptLibraryError(w, err)
				return
			}
			writeJSON(w, http.StatusCreated, map[string]any{"template": created})
		default:
			w.Header().Set("Allow", "GET, POST")
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不受支持"})
		}
		return
	}

	if !strings.HasPrefix(path, "/") || strings.Contains(strings.TrimPrefix(path, "/"), "/") {
		http.NotFound(w, r)
		return
	}
	id := strings.TrimPrefix(path, "/")
	if id == "" {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case http.MethodGet:
		template, exists := g.promptLibrary.Get(id)
		if !exists {
			writePromptLibraryError(w, prompt_library.ErrNotFound)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"template": template})
	case http.MethodPut:
		input, err := decodePromptLibraryInput(w, r)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		updated, err := g.promptLibrary.Update(id, input)
		if err != nil {
			writePromptLibraryError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"template": updated})
	case http.MethodDelete:
		if err := g.promptLibrary.Delete(id); err != nil {
			writePromptLibraryError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.Header().Set("Allow", "GET, PUT, DELETE")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不受支持"})
	}
}

func decodePromptLibraryInput(w http.ResponseWriter, r *http.Request) (prompt_library.Template, error) {
	var input prompt_library.Template
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	if err := decoder.Decode(&input); err != nil {
		return prompt_library.Template{}, errors.New("请求内容无效，请检查模板字段和 JSON 格式")
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return prompt_library.Template{}, errors.New("请求内容无效，请仅提交一个 JSON 对象")
	}
	return input, nil
}

func writePromptLibraryError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, prompt_library.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "提示词模板不存在"})
	case errors.Is(err, prompt_library.ErrInvalid):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "模板名称、用途说明或提示词内容无效"})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "保存提示词模板失败"})
	}
}
