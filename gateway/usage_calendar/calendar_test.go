package usage_calendar

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"

	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
)

func TestCalendarFiltersRealRecordsAndPreservesUnknownCost(t *testing.T) {
	store := usage_costs.NewMemory()
	inputRate, outputRate := 1.0, 2.0
	if err := store.SetPrice(Price{Model: "alpha", Provider: "provider", InputUSDPer1K: &inputRate, OutputUSDPer1K: &outputRate}); err != nil {
		t.Fatal(err)
	}
	if err := store.SetPrice(Price{Model: "gamma", Provider: "provider", InputUSDPer1K: &inputRate, OutputUSDPer1K: &outputRate}); err != nil {
		t.Fatal(err)
	}
	input, output, zero := int64(2000), int64(1000), int64(0)
	for _, record := range []usage_costs.Record{
		{ID: "priced", CreatedAt: "2026-12-12T00:30:00+02:00", Model: "alpha", Provider: "provider", Usage: &usage_costs.Usage{InputTokens: &input, OutputTokens: &output}},
		{ID: "unknown-usage", CreatedAt: "2026-12-11T13:00:00Z", Model: "alpha", Provider: "provider"},
		{ID: "unknown-price", CreatedAt: "2026-12-11T14:00:00Z", Model: "beta", Provider: "provider", Usage: &usage_costs.Usage{InputTokens: &zero, OutputTokens: &zero}},
		{ID: "complete", CreatedAt: "2026-12-11T15:00:00Z", Model: "gamma", Provider: "provider", Usage: &usage_costs.Usage{InputTokens: &input, OutputTokens: &output}},
	} {
		if err := store.Append(record); err != nil {
			t.Fatal(err)
		}
	}

	rows, err := Summary(store, "2026-12-11", "2026-12-11", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[0].Date != "2026-12-11" || rows[0].EstimatedCostUSD != nil || rows[0].UnknownUsageRequests != 1 {
		t.Fatalf("UTC date aggregate should flag incomplete priced model as unknown: %+v", rows)
	}
	if got := rows[0].Model; got != "alpha" {
		t.Fatalf("first model = %q, want alpha", got)
	}
	for _, row := range rows {
		if row.Model == "alpha" && (row.EstimatedCostUSD != nil || row.KnownEstimatedCostUSD == nil || *row.KnownEstimatedCostUSD != 4 || row.UnknownUsageRequests != 1) {
			t.Fatalf("mixed usage must keep a $4 known-cost subtotal while the complete total remains unknown: %+v", row)
		}
		if row.Model == "beta" && (row.EstimatedCostUSD != nil || row.UnpricedRequests != 1) {
			t.Fatalf("missing price must remain unknown: %+v", row)
		}
		if row.Model == "gamma" && (row.EstimatedCostUSD == nil || *row.EstimatedCostUSD != 4) {
			t.Fatalf("known rates should calculate 2,000 input plus 1,000 output tokens as $4: %+v", row)
		}
	}

	filtered, err := Summary(store, "2026-12-11", "2026-12-11", " beta ")
	if err != nil || len(filtered) != 1 || filtered[0].Model != "beta" {
		t.Fatalf("model filter = %+v, error = %v", filtered, err)
	}
	requests, err := New(store).Requests("2026-12-11", "2026-12-11", "alpha")
	if err != nil || len(requests) != 2 || !requests[1].UnknownUsage {
		t.Fatalf("request details must preserve missing usage: %+v, error = %v", requests, err)
	}

	var exported bytes.Buffer
	if err := WriteCSV(&exported, filtered); err != nil {
		t.Fatal(err)
	}
	records, err := csv.NewReader(strings.NewReader(exported.String())).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 || records[1][7] != "" || records[1][8] != "" || records[1][10] != "1" {
		t.Fatalf("CSV must leave unknown cost blank and flag unpriced request: %v", records)
	}
}
