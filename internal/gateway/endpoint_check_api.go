package gateway

import (
	"encoding/json"
	"io"
	"net/http"

	endpointcheck "github.com/zhyzx35607/llm-router-gateway/gateway/endpoint_check"
)

const endpointCheckAPIPath = "/dashboard/api/endpoint-check"

func (g *Gateway) handleEndpointCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "仅支持 POST 请求"})
		return
	}

	var input struct {
		Provider string `json:"provider"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求 JSON 无效"})
		return
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求 JSON 无效"})
		return
	}

	targets := make([]endpointcheck.Target, 0, len(g.healthProviders))
	for _, provider := range g.healthProviders {
		targets = append(targets, endpointcheck.Target{
			Name: provider.Name, BaseURL: provider.BaseURL, APIKey: provider.APIKey,
		})
	}

	var selected []endpointcheck.Target
	if input.Provider == "" {
		selected = targets
	} else {
		for _, target := range targets {
			if target.Name == input.Provider {
				selected = append(selected, target)
				break
			}
		}
		if len(selected) == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "未知的服务商"})
			return
		}
	}

	results := make([]endpointcheck.Result, 0, len(selected))
	if input.Provider == "" {
		results = endpointcheck.CheckAll(r.Context(), selected)
	} else {
		results = append(results, endpointcheck.Check(r.Context(), selected[0]))
	}

	response := struct {
		Results []endpointCheckResult `json:"results"`
	}{Results: make([]endpointCheckResult, 0, len(results))}
	for _, result := range results {
		response.Results = append(response.Results, endpointCheckResult{
			Name: result.Name, Status: result.Status, Message: result.Message,
			DurationMS: result.DurationMS, StatusCode: result.StatusCode,
		})
	}
	writeJSON(w, http.StatusOK, response)
}

type endpointCheckResult struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	Message    string `json:"message"`
	DurationMS int64  `json:"duration_ms"`
	StatusCode int    `json:"status_code"`
}
