package gateway

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	routingpresets "github.com/zhyzx35607/llm-router-gateway/gateway/routing_presets"
)

const routingPresetsPath = "/dashboard/api/routing-presets"

func (g *Gateway) handleRoutingPresets(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, routingPresetsPath)
	if path == "" {
		switch r.Method {
		case http.MethodGet:
			g.writeRoutingPresets(w)
		case http.MethodPost:
			var preset routingpresets.Preset
			if err := decodeRoutingPreset(r, w, &preset); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if err := g.validateRoutingPreset(preset); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if err := g.routingPresets.Create(preset); err != nil {
				g.writeRoutingPresetError(w, err)
				return
			}
			g.writeRoutingPresets(w, http.StatusCreated)
		default:
			w.Header().Set("Allow", "GET, POST")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
		return
	}

	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) == 1 {
		name := parts[0]
		switch r.Method {
		case http.MethodPut:
			var preset routingpresets.Preset
			if err := decodeRoutingPreset(r, w, &preset); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if err := g.validateRoutingPreset(preset); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if err := g.routingPresets.Update(name, preset); err != nil {
				g.writeRoutingPresetError(w, err)
				return
			}
			g.writeRoutingPresets(w)
		case http.MethodDelete:
			if err := g.routingPresets.Delete(name); err != nil {
				g.writeRoutingPresetError(w, err)
				return
			}
			g.writeRoutingPresets(w)
		default:
			w.Header().Set("Allow", "PUT, DELETE")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
		return
	}
	if len(parts) == 2 && parts[1] == "activate" && r.Method == http.MethodPost {
		if err := g.routingPresets.SetActive(parts[0]); err != nil {
			g.writeRoutingPresetError(w, err)
			return
		}
		g.writeRoutingPresets(w)
		return
	}
	w.Header().Set("Allow", "GET, POST, PUT, DELETE")
	http.Error(w, "not found", http.StatusNotFound)
}

func decodeRoutingPreset(r *http.Request, w http.ResponseWriter, preset *routingpresets.Preset) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(preset); err != nil {
		return fmt.Errorf("无效的路由方案 JSON: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("无效的路由方案 JSON: 请求中包含多个 JSON 值")
	}
	return nil
}

func (g *Gateway) validateRoutingPreset(preset routingpresets.Preset) error {
	return validateRoutingPresets([]routingpresets.Preset{preset}, g.configuredProviders(), g.routingProfiles)
}

func (g *Gateway) configuredProviders() []Provider {
	providers := make([]Provider, 0, len(g.modelByProvider))
	seen := make(map[string]bool, len(g.modelByProvider))
	for _, model := range g.modelList {
		if seen[model.Provider.Name] {
			continue
		}
		seen[model.Provider.Name] = true
		providers = append(providers, model.Provider)
	}
	return providers
}

func (g *Gateway) writeRoutingPresets(w http.ResponseWriter, status ...int) {
	activeName := ""
	if active, ok := g.routingPresets.Active(); ok {
		activeName = active.Name
	}
	responseStatus := http.StatusOK
	if len(status) > 0 {
		responseStatus = status[0]
	}
	writeJSON(w, responseStatus, map[string]any{
		"presets": g.routingPresets.List(),
		"active":  activeName,
	})
}

func (g *Gateway) writeRoutingPresetError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, routingpresets.ErrExists):
		http.Error(w, err.Error(), http.StatusConflict)
	case errors.Is(err, routingpresets.ErrNotFound):
		http.Error(w, err.Error(), http.StatusNotFound)
	case errors.Is(err, routingpresets.ErrInvalid):
		http.Error(w, err.Error(), http.StatusBadRequest)
	default:
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (g *Gateway) routingPresetRoutes(preset routingpresets.Preset) ([]Model, error) {
	var selected *Model
	for index := range g.modelList {
		model := &g.modelList[index]
		if !strings.EqualFold(model.Alias, preset.Model) {
			continue
		}
		if preset.Provider != "" && !strings.EqualFold(model.Provider.Name, preset.Provider) {
			continue
		}
		selected = model
		break
	}
	if selected == nil {
		return nil, fmt.Errorf("路由方案 %q 引用了未配置的模型或服务商", preset.Name)
	}
	routes, err := g.routesForModel(*selected, nil)
	if err != nil || preset.RouterProfile == "" {
		return routes, err
	}
	profileRoutes, err := g.routesForRequest(preset.RouterProfile, selected.Alias)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(routes)+len(profileRoutes))
	for _, model := range routes {
		seen[routeHopKey(model.Provider.Name, model.Alias)] = true
	}
	for _, model := range profileRoutes {
		key := routeHopKey(model.Provider.Name, model.Alias)
		if !seen[key] {
			seen[key] = true
			routes = append(routes, model)
		}
	}
	return routes, nil
}
