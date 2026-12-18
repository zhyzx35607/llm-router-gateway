package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/zhyzx35607/llm-router-gateway/gateway/provider_health"
)

const modelHealthCheckAPIPath = "/dashboard/api/model-health-check"

func (g *Gateway) handleModelHealthCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "仅支持 POST 请求"})
		return
	}

	var input struct {
		Model string `json:"model"`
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
	if strings.TrimSpace(input.Model) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请提供已配置的模型别名"})
		return
	}

	var selected *Model
	for index := range g.modelList {
		if !strings.EqualFold(g.modelList[index].Alias, input.Model) {
			continue
		}
		if selected != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "模型别名对应多个服务商，无法唯一检查"})
			return
		}
		selected = &g.modelList[index]
	}
	if selected == nil {
		writeJSON(w, http.StatusOK, modelHealthCheckResult{
			Status:  "unconfigured",
			Message: "未找到已配置模型，请检查模型别名并刷新模型列表。",
		})
		return
	}

	var selectedProvider *provider_health.Provider
	for index := range g.healthProviders {
		if g.healthProviders[index].Name == selected.Provider.Name {
			selectedProvider = &g.healthProviders[index]
			break
		}
	}
	if selectedProvider == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "未找到模型对应的服务商配置"})
		return
	}
	provider := *selectedProvider
	provider.Models = []provider_health.Model{{Alias: selected.Alias, ID: selected.Model, Capabilities: selected.Capabilities}}
	report := provider_health.Check(r.Context(), []provider_health.Provider{provider})
	if len(report.Providers) != 1 || len(report.Providers[0].Models) != 1 {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "模型检查失败，请稍后重试"})
		return
	}
	result := report.Providers[0]
	modelResult := result.Models[0]
	message := "模型已在服务商模型列表中，可访问。"
	status := modelResult.Status
	if result.Status == "unavailable" {
		status = "unavailable"
		message = "无法检查服务商模型列表，请检查 API 地址、认证或网络。"
	} else if modelResult.Status == "unavailable" {
		message = "服务商模型列表中未发现该模型。"
	} else if modelResult.Status == "degraded" {
		message = "模型可用，但服务商响应较慢。"
	}
	writeJSON(w, http.StatusOK, modelHealthCheckResult{
		Model: selected.Alias, Provider: selected.Provider.Name, UpstreamModel: selected.Model,
		Status: status, Message: message, DurationMS: &modelResult.LatencyMS,
	})
}

type modelHealthCheckResult struct {
	Model         string `json:"model"`
	Provider      string `json:"provider"`
	UpstreamModel string `json:"upstream_model"`
	Status        string `json:"status"`
	Message       string `json:"message"`
	DurationMS    *int64 `json:"duration_ms,omitempty"`
}
