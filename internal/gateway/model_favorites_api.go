package gateway

import (
	"encoding/json"
	"io"
	"net/http"
)

func (g *Gateway) handleModelFavorites(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"models": g.modelFavorites.List()})
	case http.MethodPut:
		var input struct {
			Models []string `json:"models"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
		if err := decoder.Decode(&input); err != nil || input.Models == nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求内容无效"})
			return
		}
		var trailing any
		if err := decoder.Decode(&trailing); err != io.EOF {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求内容无效"})
			return
		}
		configuredModels := make(map[string]struct{}, len(g.modelList))
		for _, model := range g.modelList {
			configuredModels[modelCompareID(model)] = struct{}{}
		}
		savedModels := make(map[string]struct{})
		for _, modelID := range g.modelFavorites.List() {
			savedModels[modelID] = struct{}{}
		}
		for _, modelID := range input.Models {
			_, configured := configuredModels[modelID]
			_, alreadySaved := savedModels[modelID]
			if !configured && !alreadySaved {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "收藏列表包含未配置的模型"})
				return
			}
		}
		if err := g.modelFavorites.Replace(input.Models); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"models": g.modelFavorites.List()})
	default:
		w.Header().Set("Allow", "GET, PUT")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不受支持"})
	}
}
