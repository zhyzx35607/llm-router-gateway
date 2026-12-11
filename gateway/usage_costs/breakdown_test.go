package usage_costs

import (
	"math"
	"testing"

	"github.com/zhyzx35607/llm-router-gateway/gateway/key_usage"
)

func TestUsageBreakdownPreservesUnknownCostsAndClientIdentity(t *testing.T) {
	store := NewMemory()
	clientID := key_usage.IDFromKey("breakdown-test-client")
	input, output, latency := int64(100), int64(20), int64(30)
	for _, record := range []Record{
		{ID: "priced", CreatedAt: "2026-12-10T10:00:00Z", KeyID: clientID, Model: "alpha", LatencyMS: &latency, Usage: &Usage{InputTokens: &input, OutputTokens: &output}},
		{ID: "partial", CreatedAt: "2026-12-10T11:00:00Z", KeyID: clientID, Model: "alpha", Usage: &Usage{InputTokens: &input}},
		{ID: "unpriced", CreatedAt: "2026-12-10T12:00:00Z", KeyID: key_usage.UnkeyedID, Model: "beta", Usage: &Usage{InputTokens: &input, OutputTokens: &output}},
		{ID: "legacy", CreatedAt: "2026-12-10T13:00:00Z", Model: "alpha"},
	} {
		if err := store.Append(record); err != nil {
			t.Fatal(err)
		}
	}
	inputRate, outputRate := 0.01, 0.02
	if err := store.SetPrice(Price{Model: "alpha", InputUSDPer1K: &inputRate, OutputUSDPer1K: &outputRate}); err != nil {
		t.Fatal(err)
	}
	report, err := store.UsageBreakdown("2026-12-10", "2026-12-10", "", "")
	if err != nil {
		t.Fatal(err)
	}
	metrics := report.Summary
	if metrics.Requests != 4 || metrics.UnknownUsageRequests != 2 || metrics.UnpricedRequests != 1 ||
		metrics.InputTokens == nil || *metrics.InputTokens != 300 || metrics.OutputTokens == nil || *metrics.OutputTokens != 40 ||
		metrics.AverageLatencyMS == nil || *metrics.AverageLatencyMS != 30 ||
		metrics.EstimatedCostUSD == nil || math.Abs(*metrics.EstimatedCostUSD-0.0014) > 1e-12 {
		t.Fatalf("partial totals or missing-value counts are incorrect: %+v", metrics)
	}
	seenUnpriced := false
	for _, row := range report.Rows {
		if row.EstimatedCostUSD == nil {
			seenUnpriced = true
		} else if seenUnpriced {
			t.Fatalf("known-cost rows must precede rows with unknown cost: %+v", report.Rows)
		}
	}
	for _, identity := range []struct {
		clientID, requestID string
		unknown, unpriced   bool
	}{
		{key_usage.UnkeyedID, "unpriced", false, true},
		{key_usage.LegacyUnknownID, "legacy", true, false},
	} {
		filtered, err := store.UsageBreakdown("", "", "", identity.clientID)
		if err != nil {
			t.Fatal(err)
		}
		if len(filtered.Rows) != 1 || len(filtered.Requests) != 1 {
			t.Fatalf("client %q was not isolated: %+v", identity.clientID, filtered)
		}
		request, row := filtered.Requests[0], filtered.Rows[0]
		if request.ID != identity.requestID || request.ClientID != identity.clientID || row.ClientID != identity.clientID ||
			request.ClientLabel != key_usage.Label(identity.clientID) || request.UnknownUsage != identity.unknown || request.Unpriced != identity.unpriced ||
			request.EstimatedCostUSD != nil || row.EstimatedCostUSD != nil || row.AverageLatencyMS != nil {
			t.Fatalf("client identity or unknown values changed: request=%+v row=%+v", request, row)
		}
	}
}

func TestUsageBreakdownRejectsInvalidFilters(t *testing.T) {
	for _, filter := range [][3]string{
		{"2026-02-30", "", ""},
		{"", "not-a-date", ""},
		{"2026-12-11", "2026-12-10", ""},
		{"", "", "raw-api-key"},
	} {
		if _, err := NewMemory().UsageBreakdown(filter[0], filter[1], "", filter[2]); err == nil {
			t.Errorf("accepted invalid filters: %q", filter)
		}
	}
}
