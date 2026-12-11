package usage_costs

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/gateway/key_usage"
)

// BreakdownClient is a pseudonymous API client option for the usage report.
type BreakdownClient struct {
	ClientID    string `json:"client_id"`
	ClientLabel string `json:"client_label"`
}

// BreakdownMetrics are totals shared by the report summary and grouped rows.
type BreakdownMetrics struct {
	Requests             int      `json:"requests"`
	InputTokens          *int64   `json:"input_tokens"`
	OutputTokens         *int64   `json:"output_tokens"`
	AverageLatencyMS     *float64 `json:"average_latency_ms"`
	EstimatedCostUSD     *float64 `json:"estimated_cost_usd"`
	UnknownUsageRequests int      `json:"unknown_usage_requests"`
	UnpricedRequests     int      `json:"unpriced_requests"`
}

// BreakdownRow groups matching requests by client, model, and provider.
type BreakdownRow struct {
	ClientID    string `json:"client_id"`
	ClientLabel string `json:"client_label"`
	Model       string `json:"model"`
	Provider    string `json:"provider"`
	BreakdownMetrics
}

// BreakdownRequest is a request record with cost and pseudonymous client data.
type BreakdownRequest struct {
	ID               string   `json:"id"`
	CreatedAt        string   `json:"created_at"`
	ClientID         string   `json:"client_id"`
	ClientLabel      string   `json:"client_label"`
	Model            string   `json:"model"`
	Provider         string   `json:"provider"`
	Status           string   `json:"status"`
	StatusCode       int      `json:"status_code"`
	LatencyMS        *int64   `json:"latency_ms"`
	InputTokens      *int64   `json:"input_tokens"`
	OutputTokens     *int64   `json:"output_tokens"`
	EstimatedCostUSD *float64 `json:"estimated_cost_usd"`
	UnknownUsage     bool     `json:"unknown_usage"`
	Unpriced         bool     `json:"unpriced"`
}

// Breakdown contains selector options from the date range and results matching
// all selected filters.
type Breakdown struct {
	Summary  BreakdownMetrics   `json:"summary"`
	Models   []string           `json:"models"`
	Clients  []BreakdownClient  `json:"clients"`
	Rows     []BreakdownRow     `json:"rows"`
	Requests []BreakdownRequest `json:"requests"`
}

type breakdownAccumulator struct {
	metrics    BreakdownMetrics
	latencySum int64
	latencyN   int
	costSum    float64
	costN      int
}

func (a *breakdownAccumulator) add(record Record, cost *float64, unknownUsage, unpriced bool) {
	a.metrics.Requests++
	if record.Usage != nil {
		addKnown(&a.metrics.InputTokens, record.Usage.InputTokens)
		addKnown(&a.metrics.OutputTokens, record.Usage.OutputTokens)
	}
	if record.LatencyMS != nil && *record.LatencyMS >= 0 {
		a.latencySum += *record.LatencyMS
		a.latencyN++
	}
	if unknownUsage {
		a.metrics.UnknownUsageRequests++
	} else if unpriced {
		a.metrics.UnpricedRequests++
	} else if cost != nil {
		a.costSum += *cost
		a.costN++
	}
}

func (a *breakdownAccumulator) finish() BreakdownMetrics {
	if a.latencyN > 0 {
		average := float64(a.latencySum) / float64(a.latencyN)
		a.metrics.AverageLatencyMS = &average
	}
	if a.costN > 0 {
		cost := a.costSum
		a.metrics.EstimatedCostUSD = &cost
	}
	return a.metrics
}

type breakdownRowKey struct {
	clientID string
	provider string
	model    string
}

// UsageBreakdown calculates client/model totals and request details. Selector
// options include all values present in the date range regardless of model or
// client selection, while rows and requests honor both selectors.
func (s *Store) UsageBreakdown(from, to, model, clientID string) (Breakdown, error) {
	start, err := parseDate(from)
	if err != nil {
		return Breakdown{}, fmt.Errorf("invalid from date: %w", err)
	}
	end, err := parseDate(to)
	if err != nil {
		return Breakdown{}, fmt.Errorf("invalid to date: %w", err)
	}
	if !start.IsZero() && !end.IsZero() && start.After(end) {
		return Breakdown{}, errors.New("from date must not be after to date")
	}
	clientID = strings.TrimSpace(clientID)
	if clientID != "" && clientID != key_usage.UnkeyedID && clientID != key_usage.LegacyUnknownID && !key_usage.ValidID(clientID) {
		return Breakdown{}, errors.New("invalid client_id")
	}
	model = strings.TrimSpace(model)

	s.mu.RLock()
	records := make([]Record, len(s.records))
	for i := range s.records {
		records[i] = cloneRecord(s.records[i])
	}
	prices := make(map[string]Price, len(s.prices))
	for key, price := range s.prices {
		prices[key] = clonePrice(price)
	}
	s.mu.RUnlock()

	result := Breakdown{
		Models:   make([]string, 0),
		Clients:  make([]BreakdownClient, 0),
		Rows:     make([]BreakdownRow, 0),
		Requests: make([]BreakdownRequest, 0),
	}
	models := make(map[string]struct{})
	clients := make(map[string]struct{})
	rows := make(map[breakdownRowKey]*breakdownAccumulator)
	var summary breakdownAccumulator
	type datedRequest struct {
		request BreakdownRequest
		created time.Time
	}
	matchedRequests := make([]datedRequest, 0)

	for _, record := range records {
		createdAt, parseErr := time.Parse(time.RFC3339Nano, record.CreatedAt)
		if parseErr != nil {
			continue
		}
		day := createdAt.UTC().Format("2006-01-02")
		date, _ := time.Parse("2006-01-02", day)
		if (!start.IsZero() && date.Before(start)) || (!end.IsZero() && date.After(end)) {
			continue
		}

		models[record.Model] = struct{}{}
		recordClientID := effectiveKeyID(record.KeyID)
		clients[recordClientID] = struct{}{}
		if (model != "" && record.Model != model) || (clientID != "" && recordClientID != clientID) {
			continue
		}

		cost, unknownUsage, unpriced := estimateCost(record, prices)
		summary.add(record, cost, unknownUsage, unpriced)
		rowKey := breakdownRowKey{clientID: recordClientID, provider: record.Provider, model: record.Model}
		row := rows[rowKey]
		if row == nil {
			row = &breakdownAccumulator{}
			rows[rowKey] = row
		}
		row.add(record, cost, unknownUsage, unpriced)

		var inputTokens, outputTokens *int64
		if record.Usage != nil {
			inputTokens = cloneInt64(record.Usage.InputTokens)
			outputTokens = cloneInt64(record.Usage.OutputTokens)
		}
		matchedRequests = append(matchedRequests, datedRequest{
			request: BreakdownRequest{
				ID: record.ID, CreatedAt: record.CreatedAt,
				ClientID: recordClientID, ClientLabel: key_usage.Label(recordClientID),
				Model: record.Model, Provider: record.Provider, Status: record.Status,
				StatusCode: record.StatusCode, LatencyMS: cloneInt64(record.LatencyMS),
				InputTokens: inputTokens, OutputTokens: outputTokens,
				EstimatedCostUSD: cost, UnknownUsage: unknownUsage, Unpriced: unpriced,
			},
			created: createdAt,
		})
	}
	result.Summary = summary.finish()
	for model := range models {
		result.Models = append(result.Models, model)
	}
	sort.Strings(result.Models)
	for id := range clients {
		result.Clients = append(result.Clients, BreakdownClient{ClientID: id, ClientLabel: key_usage.Label(id)})
	}
	sort.Slice(result.Clients, func(i, j int) bool {
		if result.Clients[i].ClientLabel == result.Clients[j].ClientLabel {
			return result.Clients[i].ClientID < result.Clients[j].ClientID
		}
		return result.Clients[i].ClientLabel < result.Clients[j].ClientLabel
	})
	for key, accumulator := range rows {
		result.Rows = append(result.Rows, BreakdownRow{
			ClientID: key.clientID, ClientLabel: key_usage.Label(key.clientID),
			Model: key.model, Provider: key.provider,
			BreakdownMetrics: accumulator.finish(),
		})
	}
	sort.Slice(result.Rows, func(i, j int) bool {
		left, right := result.Rows[i], result.Rows[j]
		if (left.EstimatedCostUSD != nil) != (right.EstimatedCostUSD != nil) {
			return left.EstimatedCostUSD != nil
		}
		if left.EstimatedCostUSD != nil && *left.EstimatedCostUSD != *right.EstimatedCostUSD {
			return *left.EstimatedCostUSD > *right.EstimatedCostUSD
		}
		if left.ClientLabel != right.ClientLabel {
			return left.ClientLabel < right.ClientLabel
		}
		if left.ClientID != right.ClientID {
			return left.ClientID < right.ClientID
		}
		if left.Model != right.Model {
			return left.Model < right.Model
		}
		return left.Provider < right.Provider
	})
	sort.SliceStable(matchedRequests, func(i, j int) bool {
		return matchedRequests[i].created.After(matchedRequests[j].created)
	})
	for _, item := range matchedRequests {
		result.Requests = append(result.Requests, item.request)
	}
	return result, nil
}
