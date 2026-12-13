package gateway

import (
	"encoding/csv"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/zhyzx35607/llm-router-gateway/gateway/key_usage"
	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
)

func TestUsageBreakdownAPIFiltersAndExportsRequestDetails(t *testing.T) {
	store := usage_costs.NewMemory()
	firstClient := key_usage.IDFromKey("breakdown-client-one")
	secondClient := key_usage.IDFromKey("breakdown-client-two")
	inputRate, outputRate := 0.01, 0.02
	if err := store.SetPrice(usage_costs.Price{
		Provider: "local", Model: "alpha",
		InputUSDPer1K: &inputRate, OutputUSDPer1K: &outputRate,
	}); err != nil {
		t.Fatal(err)
	}

	inputA, outputA, latencyA, firstTokenA, outputDurationA := int64(100), int64(20), int64(30), int64(12), int64(18)
	inputB, outputB, latencyB := int64(50), int64(10), int64(50)
	inputOther, outputOther, latencyOther := int64(200), int64(25), int64(70)
	records := []usage_costs.Record{
		{ID: "alpha-first-client-older", CreatedAt: "2026-12-10T09:00:00Z", KeyID: firstClient, Provider: "local", Model: "alpha", LatencyMS: &latencyA, FirstTokenMS: &firstTokenA, OutputDurationMS: &outputDurationA, Usage: &usage_costs.Usage{InputTokens: &inputA, OutputTokens: &outputA}},
		{ID: "alpha-first-client-newer", CreatedAt: "2026-12-10T10:00:00Z", KeyID: firstClient, Provider: "local", Model: "alpha", LatencyMS: &latencyB, Usage: &usage_costs.Usage{InputTokens: &inputB, OutputTokens: &outputB}},
		{ID: "alpha-second-client", CreatedAt: "2026-12-10T11:00:00Z", KeyID: secondClient, Provider: "local", Model: "alpha", LatencyMS: &latencyOther, Usage: &usage_costs.Usage{InputTokens: &inputOther, OutputTokens: &outputOther}},
		{ID: "beta-first-client", CreatedAt: "2026-12-10T12:00:00Z", KeyID: firstClient, Provider: "local", Model: "beta", LatencyMS: &latencyOther, Usage: &usage_costs.Usage{InputTokens: &inputOther, OutputTokens: &outputOther}},
		{ID: "outside-date", CreatedAt: "2026-12-09T12:00:00Z", KeyID: firstClient, Provider: "local", Model: "gamma", LatencyMS: &latencyOther, Usage: &usage_costs.Usage{InputTokens: &inputOther, OutputTokens: &outputOther}},
	}
	for _, record := range records {
		if err := store.Append(record); err != nil {
			t.Fatal(err)
		}
	}

	server := httptest.NewServer(New(Config{UsageCostsStore: store}))
	defer server.Close()
	query := url.Values{
		"from":      {"2026-12-10"},
		"to":        {"2026-12-10"},
		"model":     {"alpha"},
		"client_id": {firstClient},
	}
	response, err := http.Get(server.URL + "/dashboard/api/usage-breakdown?" + query.Encode())
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("breakdown status = %d, body = %s", response.StatusCode, body)
	}
	var result struct {
		Summary  usage_costs.BreakdownMetrics   `json:"summary"`
		Models   []string                       `json:"models"`
		Clients  []usage_costs.BreakdownClient  `json:"clients"`
		Rows     []usage_costs.BreakdownRow     `json:"rows"`
		Requests []usage_costs.BreakdownRequest `json:"requests"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatal(err)
	}
	if result.Summary.Requests != 2 || result.Summary.InputTokens == nil || *result.Summary.InputTokens != 150 ||
		result.Summary.OutputTokens == nil || *result.Summary.OutputTokens != 30 ||
		result.Summary.AverageLatencyMS == nil || *result.Summary.AverageLatencyMS != 40 ||
		result.Summary.EstimatedCostUSD == nil || math.Abs(*result.Summary.EstimatedCostUSD-0.0021) > 1e-12 {
		t.Fatalf("filtered totals are incorrect: %+v", result.Summary)
	}
	if len(result.Models) != 2 || result.Models[0] != "alpha" || result.Models[1] != "beta" || len(result.Clients) != 2 {
		t.Fatalf("date-range selector options are incorrect: models=%v clients=%+v", result.Models, result.Clients)
	}
	if len(result.Rows) != 1 || result.Rows[0].ClientID != firstClient || result.Rows[0].Model != "alpha" || result.Rows[0].Requests != 2 {
		t.Fatalf("grouped rows do not match filters: %+v", result.Rows)
	}
	if len(result.Requests) != 2 || result.Requests[0].ID != "alpha-first-client-newer" || result.Requests[1].ID != "alpha-first-client-older" ||
		result.Requests[0].ClientID != firstClient || result.Requests[0].InputTokens == nil || *result.Requests[0].InputTokens != 50 ||
		result.Requests[0].EstimatedCostUSD == nil || math.Abs(*result.Requests[0].EstimatedCostUSD-0.0007) > 1e-12 {
		t.Fatalf("request details do not match filtered totals: %+v", result.Requests)
	}

	detailResponse, err := http.Get(server.URL + "/api/requests/alpha-first-client-older")
	if err != nil {
		t.Fatal(err)
	}
	var detail struct {
		Request RequestRecord `json:"request"`
	}
	if err := json.NewDecoder(detailResponse.Body).Decode(&detail); err != nil {
		detailResponse.Body.Close()
		t.Fatal(err)
	}
	detailResponse.Body.Close()
	if detailResponse.StatusCode != http.StatusOK || detail.Request.ID != "alpha-first-client-older" ||
		detail.Request.Usage == nil || detail.Request.Usage.PromptTokens != 100 ||
		detail.Request.FirstTokenMS == nil || *detail.Request.FirstTokenMS != 12 ||
		detail.Request.OutputDurationMS == nil || *detail.Request.OutputDurationMS != 18 ||
		detail.Request.EstimatedCostUSD == nil || math.Abs(*detail.Request.EstimatedCostUSD-0.0014) > 1e-12 {
		t.Fatalf("persisted request detail does not match usage record: %+v", detail.Request)
	}

	for _, export := range []struct {
		path       string
		rowCount   int
		headerCell string
		requestID  string
	}{
		{path: "/dashboard/api/usage-breakdown/export.csv", rowCount: 2, headerCell: "客户端"},
		{path: "/dashboard/api/usage-breakdown/requests/export.csv", rowCount: 3, headerCell: "请求 ID", requestID: "alpha-first-client-newer"},
	} {
		exportResponse, err := http.Get(server.URL + export.path + "?" + query.Encode())
		if err != nil {
			t.Fatal(err)
		}
		rows, readErr := csv.NewReader(exportResponse.Body).ReadAll()
		exportResponse.Body.Close()
		if readErr != nil {
			t.Fatal(readErr)
		}
		if exportResponse.StatusCode != http.StatusOK || len(rows) != export.rowCount || rows[0][0] != export.headerCell {
			t.Fatalf("filtered export %q has status %d and rows %+v", export.path, exportResponse.StatusCode, rows)
		}
		if export.requestID == "" {
			if rows[1][1] != firstClient {
				t.Fatalf("summary export %q has client %q, want %q", export.path, rows[1][1], firstClient)
			}
		} else if rows[1][0] != export.requestID && rows[2][0] != export.requestID {
			t.Fatalf("request export %q omitted filtered request %q", export.path, export.requestID)
		}
	}
}
