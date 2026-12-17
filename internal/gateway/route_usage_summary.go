package gateway

import (
	"net/http"

	"github.com/zhyzx35607/llm-router-gateway/gateway/route_usage_summary"
)

type routeUsageSummaryTarget struct {
	Provider      string `json:"provider"`
	Model         string `json:"model"`
	UpstreamModel string `json:"upstream_model"`
	Requests      int    `json:"requests"`
	LastCalledAt  string `json:"last_called_at"`
	HasRecords    bool   `json:"has_records"`
}

type routeUsageSummaryResponse struct {
	TimeZone string                    `json:"time_zone"`
	Targets  []routeUsageSummaryTarget `json:"targets"`
}

func (g *Gateway) handleRouteUsageSummary(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}

	targets := make([]route_usage_summary.Target, 0, len(g.modelList))
	upstreamModels := make(map[route_usage_summary.Target]string, len(g.modelList))
	for _, model := range g.modelList {
		target := route_usage_summary.Target{Provider: model.Provider.Name, Model: model.Alias}
		targets = append(targets, target)
		upstreamModels[target] = model.Model
	}

	rows := route_usage_summary.Summarize(g.usageCosts.Snapshot(), targets)
	response := routeUsageSummaryResponse{
		TimeZone: "UTC",
		Targets:  make([]routeUsageSummaryTarget, 0, len(rows)),
	}
	for _, row := range rows {
		response.Targets = append(response.Targets, routeUsageSummaryTarget{
			Provider:      row.Provider,
			Model:         row.Model,
			UpstreamModel: upstreamModels[route_usage_summary.Target{Provider: row.Provider, Model: row.Model}],
			Requests:      row.Requests,
			LastCalledAt:  row.LastCalledAt,
			HasRecords:    row.HasRecords,
		})
	}
	writeJSON(w, http.StatusOK, response)
}
