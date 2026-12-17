package gateway

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	routingplayground "github.com/zhyzx35607/llm-router-gateway/gateway/routing_playground"
)

const routingRulesAPIPath = "/dashboard/api/routing-rules"

func (g *Gateway) handleRoutingRules(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != routingRulesAPIPath && !strings.HasPrefix(r.URL.Path, routingRulesAPIPath+"/") {
		http.NotFound(w, r)
		return
	}

	path := strings.Trim(strings.TrimPrefix(r.URL.Path, routingRulesAPIPath), "/")
	if path == "" {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, map[string]any{"rules": g.routingRules.List()})
		case http.MethodPost:
			var rule routingplayground.Rule
			if err := decodeRoutingRule(w, r, &rule); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			if err := g.validateRoutingRuleModel(rule.Model); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			created, err := g.routingRules.Create(rule)
			if err != nil {
				writeRoutingRuleError(w, err)
				return
			}
			writeJSON(w, http.StatusCreated, map[string]any{"rule": created})
		default:
			w.Header().Set("Allow", "GET, POST")
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不受支持"})
		}
		return
	}

	parts := strings.Split(path, "/")
	if len(parts) == 1 && parts[0] == "models" {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不受支持"})
			return
		}
		g.writeRoutingRuleModels(w)
		return
	}
	if len(parts) == 1 && parts[0] == "preview" {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不受支持"})
			return
		}
		g.previewRoutingRule(w, r)
		return
	}
	if parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	if len(parts) == 1 {
		g.handleRoutingRule(w, r, parts[0])
		return
	}
	if len(parts) == 2 {
		switch parts[1] {
		case "move":
			g.moveRoutingRule(w, r, parts[0])
		case "enabled":
			g.setRoutingRuleEnabled(w, r, parts[0])
		default:
			http.NotFound(w, r)
		}
		return
	}
	http.NotFound(w, r)
}

func (g *Gateway) handleRoutingRule(w http.ResponseWriter, r *http.Request, id string) {
	switch r.Method {
	case http.MethodPut:
		var rule routingplayground.Rule
		if err := decodeRoutingRule(w, r, &rule); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := g.validateRoutingRuleModel(rule.Model); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		updated, err := g.routingRules.Update(id, rule)
		if err != nil {
			writeRoutingRuleError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"rule": updated})
	case http.MethodDelete:
		if err := g.routingRules.Delete(id); err != nil {
			writeRoutingRuleError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.Header().Set("Allow", "PUT, DELETE")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不受支持"})
	}
}

func (g *Gateway) moveRoutingRule(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不受支持"})
		return
	}
	var input struct {
		Direction string `json:"direction"`
	}
	if err := decodeRoutingRule(w, r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := g.routingRules.Move(id, input.Direction); err != nil {
		writeRoutingRuleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rules": g.routingRules.List()})
}

func (g *Gateway) setRoutingRuleEnabled(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不受支持"})
		return
	}
	var input struct {
		Enabled *bool `json:"enabled"`
	}
	if err := decodeRoutingRule(w, r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if input.Enabled == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "enabled 必须是布尔值"})
		return
	}
	updated, err := g.routingRules.SetEnabled(id, *input.Enabled)
	if err != nil {
		writeRoutingRuleError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rule": updated})
}

func (g *Gateway) writeRoutingRuleModels(w http.ResponseWriter) {
	type modelOption struct {
		Alias    string `json:"alias"`
		Provider string `json:"provider"`
	}
	models := make([]modelOption, 0, len(g.modelList))
	seen := make(map[string]bool, len(g.modelList))
	for _, model := range g.modelList {
		if seen[model.Alias] {
			continue
		}
		seen[model.Alias] = true
		models = append(models, modelOption{Alias: model.Alias, Provider: model.Provider.Name})
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": models})
}

func (g *Gateway) previewRoutingRule(w http.ResponseWriter, r *http.Request) {
	var input map[string]json.RawMessage
	if err := decodeRoutingRule(w, r, &input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	var model string
	if err := json.Unmarshal(input["model"], &model); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求模型名必须是字符串"})
		return
	}
	model = strings.TrimSpace(model)
	if model == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求模型名不能为空"})
		return
	}
	task := strings.TrimSpace(r.Header.Get("X-Router-Task"))
	if taskData, exists := input["task"]; exists {
		if err := json.Unmarshal(taskData, &task); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "task 必须是字符串"})
			return
		}
	}
	if taskData, exists := input["task_tag"]; exists {
		if err := json.Unmarshal(taskData, &task); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "task_tag 必须是字符串"})
			return
		}
	}
	contextLength, err := routingContextLength(input)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	selected, matched := g.routingRules.Select(routingplayground.Input{
		Model: model, Task: task, ContextLength: contextLength,
	})
	response := map[string]any{"matched": matched, "selected_model": ""}
	if matched {
		response["selected_model"] = selected.Model
		response["rule"] = map[string]any{
			"id": selected.RuleID, "name": selected.RuleName, "model": selected.Model, "match": selected.Match,
		}
	}
	writeJSON(w, http.StatusOK, response)
}

func (g *Gateway) validateRoutingRuleModel(alias string) error {
	alias = strings.TrimSpace(alias)
	for _, model := range g.modelList {
		if model.Alias == alias {
			return nil
		}
	}
	return errors.New("目标模型必须是网关中已配置的模型")
}

func decodeRoutingRule(w http.ResponseWriter, r *http.Request, target any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("请求内容无效，请检查 JSON 格式：%w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("请求内容无效，请仅提交一个 JSON 对象")
	}
	return nil
}

func writeRoutingRuleError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, routingplayground.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.Is(err, routingplayground.ErrInvalid):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
}
