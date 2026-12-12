package gateway

import (
	"encoding/csv"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
)

func TestUsageCalendarFiltersRealUsageAndExportsUnknownAsBlank(t *testing.T) {
	store := usage_costs.NewMemory()
	inputRate, outputRate := 2.0, 4.0
	if err := store.SetPrice(usage_costs.Price{Model: "alpha", Provider: "local", InputUSDPer1K: &inputRate, OutputUSDPer1K: &outputRate}); err != nil {
		t.Fatal(err)
	}
	input, output := int64(1000), int64(500)
	unknownInput := int64(100)
	for _, record := range []usage_costs.Record{
		{ID: "priced", CreatedAt: "2026-12-10T00:30:00+02:00", Provider: "local", Model: "alpha", Usage: &usage_costs.Usage{InputTokens: &input, OutputTokens: &output}},
		{ID: "unknown", CreatedAt: "2026-12-09T12:00:00Z", Provider: "local", Model: "beta"},
		{ID: "unpriced", CreatedAt: "2026-12-09T13:00:00Z", Provider: "local", Model: "gamma", Usage: &usage_costs.Usage{InputTokens: &unknownInput, OutputTokens: &output}},
		{ID: "outside", CreatedAt: "2026-12-10T12:00:00Z", Provider: "local", Model: "alpha", Usage: &usage_costs.Usage{InputTokens: &input, OutputTokens: &output}},
	} {
		if err := store.Append(record); err != nil {
			t.Fatal(err)
		}
	}

	server := httptest.NewServer(New(Config{UsageCostsStore: store}))
	defer server.Close()
	query := url.Values{"from": {"2026-12-09"}, "to": {"2026-12-09"}}
	response, err := http.Get(server.URL + "/dashboard/api/usage-calendar?" + query.Encode())
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("calendar status = %d, body = %s", response.StatusCode, body)
	}
	var result struct {
		TimeZone string                   `json:"time_zone"`
		Days     []usage_costs.DailyModel `json:"days"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatal(err)
	}
	if result.TimeZone != "UTC" || len(result.Days) != 3 {
		t.Fatalf("UTC date filtering returned unexpected rows: %+v", result)
	}
	rows := make(map[string]usage_costs.DailyModel, len(result.Days))
	for _, row := range result.Days {
		rows[row.Model] = row
	}
	if row := rows["alpha"]; row.Date != "2026-12-09" || row.Requests != 1 || row.EstimatedCostUSD == nil || math.Abs(*row.EstimatedCostUSD-4) > 1e-12 {
		t.Fatalf("priced UTC row is incorrect: %+v", row)
	}
	if row := rows["beta"]; row.UnknownUsageRequests != 1 || row.EstimatedCostUSD != nil {
		t.Fatalf("missing upstream usage should stay unknown: %+v", row)
	}
	if row := rows["gamma"]; row.UnpricedRequests != 1 || row.EstimatedCostUSD != nil {
		t.Fatalf("missing model price should stay unknown: %+v", row)
	}

	query.Set("model", "beta")
	response, err = http.Get(server.URL + "/dashboard/api/usage-calendar/export.csv?" + query.Encode())
	if err != nil {
		t.Fatal(err)
	}
	csvBody, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("calendar CSV status = %d, body = %s", response.StatusCode, csvBody)
	}
	records, err := csv.NewReader(strings.NewReader(string(csvBody))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 || records[1][0] != "2026-12-09" || records[1][2] != "beta" || records[1][7] != "" || records[1][8] != "" || records[1][9] != "1" {
		t.Fatalf("filtered CSV should preserve blank unknown cost and request count: %v", records)
	}
}
