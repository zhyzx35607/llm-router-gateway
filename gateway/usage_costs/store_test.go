package usage_costs

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPersistentSummaryUsesOccurrencePriceAndPreservesUnknownUsage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "usage-costs.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	input, output, cached := int64(100), int64(10), int64(40)
	if err := store.Append(Record{ID: "before-price", CreatedAt: "2026-12-06T09:00:00Z", Model: "alpha", Usage: &Usage{InputTokens: &input, OutputTokens: &output, CachedInputTokens: &cached}}); err != nil {
		t.Fatal(err)
	}
	inRate, outRate, cachedRate := 10.0, 20.0, 1.0
	if err := store.SetPrice(Price{Model: "alpha", Currency: "USD", InputCostPer1MTokens: &inRate, OutputCostPer1MTokens: &outRate, CachedInputCostPer1MTokens: &cachedRate}); err != nil {
		t.Fatal(err)
	}
	for _, record := range []Record{
		{ID: "known", CreatedAt: "2026-12-06T10:00:00Z", Model: "alpha", Usage: &Usage{InputTokens: &input, OutputTokens: &output, CachedInputTokens: &cached}},
		{ID: "unknown", CreatedAt: "2026-12-06T11:00:00Z", Model: "alpha"},
		{ID: "missing-price", CreatedAt: "2026-12-06T12:00:00Z", Model: "beta", Usage: &Usage{InputTokens: &input, OutputTokens: &output}},
	} {
		if err := store.Append(record); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := store.Summary("2026-12-06", "2026-12-06")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[0].Model != "alpha" || rows[0].Currency != "" || rows[0].Requests != 1 || rows[0].UnknownUsageRequests != 0 || rows[0].UnpricedRequests != 1 || rows[0].EstimatedCost != nil {
		t.Fatalf("pre-price history should remain unpriced: %+v", rows)
	}
	if rows[1].Model != "alpha" || rows[1].Currency != "USD" || rows[1].Requests != 2 || rows[1].UnknownUsageRequests != 1 || rows[1].EstimatedCost == nil || math.Abs(*rows[1].EstimatedCost-0.00084) > 1e-12 {
		t.Fatalf("unexpected known/unknown summary: %+v", rows)
	}
	if rows[2].Model != "beta" || rows[2].Currency != "" || rows[2].EstimatedCost != nil || rows[2].UnpricedRequests != 1 {
		t.Fatalf("missing price should remain unknown: %+v", rows[1])
	}

	newInputRate := 20.0
	if err := store.SetPrice(Price{Model: "alpha", Currency: "USD", InputCostPer1MTokens: &newInputRate, OutputCostPer1MTokens: &outRate, CachedInputCostPer1MTokens: &cachedRate}); err != nil {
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
	if rows[0].EstimatedCost != nil || rows[1].EstimatedCost == nil || math.Abs(*rows[1].EstimatedCost-0.00084) > 1e-12 {
		t.Fatalf("history changed after editing its price: %+v", rows[:2])
	}
	var csv bytes.Buffer
	if err := WriteCSV(&csv, rows); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(csv.String(), "币种") || !strings.Contains(csv.String(), "2026-12-06,,beta,,1,100,10,,,0,1") {
		t.Fatalf("CSV should preserve currency and blank unknown cost: %q", csv.String())
	}
}

func TestSummarySeparatesProviderAndCurrencyAndFilters(t *testing.T) {
	store := NewMemory()
	in, out := int64(100), int64(10)
	inputRate, outputRate := 1.0, 2.0
	if err := store.SetPrice(Price{Provider: "first", Model: "shared", Currency: "USD", InputCostPer1MTokens: &inputRate, OutputCostPer1MTokens: &outputRate}); err != nil {
		t.Fatal(err)
	}
	for _, record := range []Record{
		{ID: "usd", CreatedAt: "2026-12-06T10:00:00Z", Provider: "first", Model: "shared", Usage: &Usage{InputTokens: &in, OutputTokens: &out}},
	} {
		if err := store.Append(record); err != nil {
			t.Fatal(err)
		}
	}
	inputRate, outputRate = 3, 4
	if err := store.SetPrice(Price{Provider: "first", Model: "shared", Currency: "CNY", InputCostPer1MTokens: &inputRate, OutputCostPer1MTokens: &outputRate}); err != nil {
		t.Fatal(err)
	}
	if err := store.Append(Record{ID: "cny", CreatedAt: "2026-12-06T11:00:00Z", Provider: "first", Model: "shared", Usage: &Usage{InputTokens: &in, OutputTokens: &out}}); err != nil {
		t.Fatal(err)
	}
	if err := store.SetPrice(Price{Provider: "second", Model: "shared", Currency: "USD", InputCostPer1MTokens: &inputRate, OutputCostPer1MTokens: &outputRate}); err != nil {
		t.Fatal(err)
	}
	if err := store.Append(Record{ID: "other-provider", CreatedAt: "2026-12-06T12:00:00Z", Provider: "second", Model: "shared", Usage: &Usage{InputTokens: &in, OutputTokens: &out}}); err != nil {
		t.Fatal(err)
	}
	rows, err := store.Summary("2026-12-06", "2026-12-06")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[0].Currency != "CNY" || rows[1].Currency != "USD" || rows[2].Provider != "second" {
		t.Fatalf("provider or currency rows were combined: %+v", rows)
	}
	if rows[0].EstimatedCost == nil || math.Abs(*rows[0].EstimatedCost-0.00034) > 1e-12 || rows[1].EstimatedCost == nil || math.Abs(*rows[1].EstimatedCost-0.00012) > 1e-12 {
		t.Fatalf("wrong per-currency estimates: %+v", rows)
	}
	filtered, err := store.FilteredSummary("2026-12-06", "2026-12-06", "second", "shared")
	if err != nil || len(filtered) != 1 || filtered[0].Provider != "second" {
		t.Fatalf("provider filter rows=%+v err=%v", filtered, err)
	}
}

func TestLoadsLegacyUSDPerThousandPricesAsPerMillion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "usage-costs.json")
	if err := os.WriteFile(path, []byte(`{"prices":[{"model":"alpha","input_usd_per_1k":0.0004,"output_usd_per_1k":0.0016}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	price, ok := store.PriceFor("", "alpha")
	if !ok || price.Currency != "USD" || price.InputCostPer1MTokens == nil || *price.InputCostPer1MTokens != 0.4 || price.OutputCostPer1MTokens == nil || *price.OutputCostPer1MTokens != 1.6 {
		t.Fatalf("legacy price migration = %+v, ok=%t", price, ok)
	}
	var persisted diskPrices
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &persisted) != nil || persisted.Prices[0].InputCostPer1MTokens == nil {
		t.Fatalf("migrated price JSON = %s, err=%v", data, err)
	}
}
