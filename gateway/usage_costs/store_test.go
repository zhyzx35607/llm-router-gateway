package usage_costs

import (
	"bytes"
	"math"
	"path/filepath"
	"strings"
	"testing"
)

func TestPersistentSummaryRepricesHistoryAndExportsUnknownUsage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "usage-costs.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	input, output, cached := int64(100), int64(10), int64(40)
	for _, record := range []Record{
		{ID: "known", CreatedAt: "2026-12-06T10:00:00Z", Model: "alpha", Usage: &Usage{InputTokens: &input, OutputTokens: &output, CachedInputTokens: &cached}},
		{ID: "unknown", CreatedAt: "2026-12-06T11:00:00Z", Model: "alpha"},
		{ID: "missing-price", CreatedAt: "2026-12-06T12:00:00Z", Model: "beta"},
	} {
		if err := store.Append(record); err != nil {
			t.Fatal(err)
		}
	}
	inRate, outRate, cachedRate := 0.01, 0.02, 0.001
	if err := store.SetPrice(Price{Model: "alpha", InputUSDPer1K: &inRate, OutputUSDPer1K: &outRate, CachedInputUSDPer1K: &cachedRate}); err != nil {
		t.Fatal(err)
	}
	rows, err := store.Summary("2026-12-06", "2026-12-06")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Model != "alpha" || rows[0].Requests != 2 || rows[0].UnknownUsageRequests != 1 || rows[0].EstimatedCostUSD == nil || math.Abs(*rows[0].EstimatedCostUSD-0.00084) > 1e-12 {
		t.Fatalf("unexpected known/unknown summary: %+v", rows)
	}
	newInputRate := 0.02
	if err := store.SetPrice(Price{Model: "alpha", InputUSDPer1K: &newInputRate, OutputUSDPer1K: &outRate, CachedInputUSDPer1K: &cachedRate}); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	store, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	rows, err = store.Summary("2026-12-06", "2026-12-06")
	if err != nil {
		t.Fatal(err)
	}
	actual := 0.0
	if rows[0].EstimatedCostUSD != nil {
		actual = *rows[0].EstimatedCostUSD
	}
	if rows[0].EstimatedCostUSD == nil || math.Abs(actual-0.00144) > 1e-12 {
		t.Fatalf("history was not recalculated with current prices: %+v, cost=%v", rows[0], actual)
	}
	var csv bytes.Buffer
	if err := WriteCSV(&csv, rows); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(csv.String(), "用量未知请求") || !strings.Contains(csv.String(), "2026-12-06,beta,1,,,,,1,0") {
		t.Fatalf("CSV should leave an unknown cost blank: %q", csv.String())
	}
}
