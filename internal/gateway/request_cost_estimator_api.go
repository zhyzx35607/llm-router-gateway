package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/zhyzx35607/llm-router-gateway/gateway/request_preview"
	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
)

type requestCostEstimateRequest struct {
	Prompt          string `json:"prompt"`
	SystemPrompt    string `json:"system_prompt,omitempty"`
	MaxOutputTokens int    `json:"max_output_tokens"`
}

// handleRequestCostEstimate estimates a prompt against every configured model
// using the same editable rates used by the usage dashboard. Prices in the
// store are USD per thousand tokens; request_preview expects USD per million.
func (g *Gateway) handleRequestCostEstimate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "请求方法不受支持", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	var input requestCostEstimateRequest
	if err := decoder.Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求内容无效"})
		return
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求内容无效"})
		return
	}
	if strings.TrimSpace(input.Prompt) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请输入提示词"})
		return
	}
	if input.MaxOutputTokens < 1 || input.MaxOutputTokens > 1_000_000 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "最大输出令牌数必须是 1 到 1,000,000 之间的整数"})
		return
	}

	prices := make(map[string]usage_costs.Price)
	for _, price := range g.usageCosts.Prices() {
		prices[price.Provider+"\x00"+price.Model] = price
	}
	models := make([]request_preview.Model, 0, len(g.modelList))
	for _, model := range g.modelList {
		price, found := prices[model.Provider.Name+"\x00"+model.Alias]
		if !found {
			price = prices["\x00"+model.Alias]
		}
		item := request_preview.Model{
			ID: modelCompareID(model), Name: model.Alias, Provider: model.Provider.Name,
			Route: model.Model, InputPricingAvailable: price.InputUSDPer1K != nil,
			OutputPricingAvailable: price.OutputUSDPer1K != nil,
		}
		if price.InputUSDPer1K != nil {
			item.InputCostPerMillion = *price.InputUSDPer1K * 1000
		}
		if price.OutputUSDPer1K != nil {
			item.OutputCostPerMillion = *price.OutputUSDPer1K * 1000
		}
		models = append(models, item)
	}

	messages := make([]request_preview.Message, 0, 2)
	if strings.TrimSpace(input.SystemPrompt) != "" {
		messages = append(messages, request_preview.Message{Role: "system", Content: input.SystemPrompt})
	}
	messages = append(messages, request_preview.Message{Role: "user", Content: input.Prompt})
	preview, err := request_preview.Estimate(messages, input.MaxOutputTokens, models)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无法估算提示词令牌数"})
		return
	}
	writeJSON(w, http.StatusOK, preview)
}
