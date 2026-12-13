package usage_costs

import (
	"bytes"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zhyzx35607/llm-router-gateway/gateway/key_usage"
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
	if len(rows) != 2 || rows[0].Model != "alpha" || rows[0].Requests != 2 || rows[0].UnknownUsageRequests != 1 || rows[0].EstimatedCostUSD != nil || rows[0].KnownEstimatedCostUSD == nil || math.Abs(*rows[0].KnownEstimatedCostUSD-0.00084) > 1e-12 {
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
	detail, found := store.RequestByID("known")
	if !found || detail.EstimatedCostUSD == nil || math.Abs(*detail.EstimatedCostUSD-0.00144) > 1e-12 {
		t.Fatalf("request history was not recalculated with current prices: %+v", detail)
	}
	rows, err = store.Summary("2026-12-06", "2026-12-06")
	if err != nil || rows[0].EstimatedCostUSD != nil || rows[0].KnownEstimatedCostUSD == nil || math.Abs(*rows[0].KnownEstimatedCostUSD-0.00144) > 1e-12 {
		t.Fatalf("daily total must stay unknown while its subtotal uses current prices: %+v, error=%v", rows, err)
	}
	var csv bytes.Buffer
	if err := WriteCSV(&csv, rows); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(csv.String(), "已知费用小计（USD）") || !strings.Contains(csv.String(), "2026-12-06,,beta,1,,,,,,1,0") {
		t.Fatalf("CSV should leave an unknown cost blank: %q", csv.String())
	}
}

func TestSnapshotKeepsPersistedLatencyAndCopiesTrendMetrics(t *testing.T) {
	path := filepath.Join(t.TempDir(), "usage-costs.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	latency, firstToken, outputDuration, input, output, total := int64(32), int64(11), int64(21), int64(5), int64(7), int64(12)
	if err := store.Append(Record{
		ID: "request-1", CreatedAt: "2026-12-10T08:00:00Z", Model: "alpha", Project: "平台A", LatencyMS: &latency, FirstTokenMS: &firstToken, OutputDurationMS: &outputDuration,
		Usage: &Usage{InputTokens: &input, OutputTokens: &output, TotalTokens: &total},
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Append(Record{ID: "request-1", CreatedAt: "2026-12-10T08:00:00Z", Model: "alpha"}); err != nil {
		t.Fatal(err)
	}
	if err := store.Append(Record{ID: "request-unknown", CreatedAt: "2026-12-10T08:01:00Z", Model: "alpha"}); err != nil {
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
	first := store.Snapshot()
	if len(first) != 2 || first[0].Project != "平台A" || first[0].LatencyMS == nil || *first[0].LatencyMS != 32 || first[0].FirstTokenMS == nil || *first[0].FirstTokenMS != 11 || first[0].OutputDurationMS == nil || *first[0].OutputDurationMS != 21 || first[0].Usage == nil || first[0].Usage.TotalTokens == nil || *first[0].Usage.TotalTokens != 12 {
		t.Fatalf("restored record = %#v", first)
	}
	if first[1].ID != "request-unknown" || first[1].OutputDurationMS != nil {
		t.Fatalf("unknown output duration should remain nil, got %#v", first[1])
	}
	*first[0].LatencyMS = 999
	*first[0].FirstTokenMS = 999
	*first[0].OutputDurationMS = 999
	*first[0].Usage.InputTokens = 999
	second := store.Snapshot()
	if *second[0].LatencyMS != 32 || *second[0].FirstTokenMS != 11 || *second[0].OutputDurationMS != 21 || *second[0].Usage.InputTokens != 5 {
		t.Fatalf("snapshot shares mutable data with store: %#v", second[0])
	}
}

func TestSummarySeparatesProvidersWithTheSameModelAlias(t *testing.T) {
	store := NewMemory()
	in1, out1 := int64(100), int64(10)
	in2, out2 := int64(100), int64(10)
	for _, record := range []Record{
		{ID: "first-provider", CreatedAt: "2026-12-06T10:00:00Z", Provider: "first", Model: "shared", Usage: &Usage{InputTokens: &in1, OutputTokens: &out1}},
		{ID: "second-provider", CreatedAt: "2026-12-06T11:00:00Z", Provider: "second", Model: "shared", Usage: &Usage{InputTokens: &in2, OutputTokens: &out2}},
	} {
		if err := store.Append(record); err != nil {
			t.Fatal(err)
		}
	}
	firstInput, firstOutput := 1.0, 2.0
	secondInput, secondOutput := 3.0, 4.0
	for _, price := range []Price{
		{Provider: "first", Model: "shared", InputUSDPer1K: &firstInput, OutputUSDPer1K: &firstOutput},
		{Provider: "second", Model: "shared", InputUSDPer1K: &secondInput, OutputUSDPer1K: &secondOutput},
	} {
		if err := store.SetPrice(price); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := store.Summary("2026-12-06", "2026-12-06")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Provider != "first" || rows[1].Provider != "second" {
		t.Fatalf("same-alias requests should remain distinguishable by provider: %+v", rows)
	}
	if rows[0].EstimatedCostUSD == nil || math.Abs(*rows[0].EstimatedCostUSD-0.12) > 1e-12 || rows[1].EstimatedCostUSD == nil || math.Abs(*rows[1].EstimatedCostUSD-0.34) > 1e-12 {
		t.Fatalf("provider-specific prices were not applied: %+v", rows)
	}
}

func TestRequestsFiltersAndReturnsPricedDetailsInStableNewestOrder(t *testing.T) {
	store := NewMemory()
	input, output, cached := int64(100), int64(10), int64(40)
	for _, record := range []Record{
		{ID: "crossed-utc-day", CreatedAt: "2026-12-07T23:30:00-02:00", Model: "alpha", Usage: &Usage{InputTokens: &input, OutputTokens: &output, CachedInputTokens: &cached}},
		{ID: "tie-first", CreatedAt: "2026-12-08T10:00:00Z", Model: "alpha", Usage: &Usage{InputTokens: &input, OutputTokens: &output, CachedInputTokens: &cached}},
		{ID: "tie-second", CreatedAt: "2026-12-08T10:00:00Z", Model: "alpha", Usage: &Usage{InputTokens: &input, OutputTokens: &output, CachedInputTokens: &cached}},
		{ID: "unknown", CreatedAt: "2026-12-08T11:00:00Z", Model: "alpha", Usage: &Usage{InputTokens: &input}},
		{ID: "unpriced", CreatedAt: "2026-12-08T09:00:00Z", Model: "beta", Usage: &Usage{InputTokens: &input, OutputTokens: &output}},
		{ID: "outside-range", CreatedAt: "2026-12-07T23:59:00Z", Model: "alpha", Usage: &Usage{InputTokens: &input, OutputTokens: &output}},
	} {
		if err := store.Append(record); err != nil {
			t.Fatal(err)
		}
	}
	inRate, outRate, cachedRate := 0.01, 0.02, 0.001
	if err := store.SetPrice(Price{Model: "alpha", InputUSDPer1K: &inRate, OutputUSDPer1K: &outRate, CachedInputUSDPer1K: &cachedRate}); err != nil {
		t.Fatal(err)
	}

	rows, err := store.Requests("2026-12-08", "2026-12-08", "")
	if err != nil {
		t.Fatal(err)
	}
	wantIDs := []string{"unknown", "tie-first", "tie-second", "unpriced", "crossed-utc-day"}
	if len(rows) != len(wantIDs) {
		t.Fatalf("expected %d filtered requests, got %+v", len(wantIDs), rows)
	}
	for i, id := range wantIDs {
		if rows[i].ID != id {
			t.Fatalf("request order at %d = %q, want %q", i, rows[i].ID, id)
		}
	}
	if rows[0].EstimatedCostUSD != nil || !rows[0].UnknownUsage || rows[0].Unpriced {
		t.Fatalf("incomplete usage should be marked unknown: %+v", rows[0])
	}
	if rows[1].EstimatedCostUSD == nil || math.Abs(*rows[1].EstimatedCostUSD-0.00084) > 1e-12 || rows[1].UnknownUsage || rows[1].Unpriced {
		t.Fatalf("priced request has incorrect estimate or status: %+v", rows[1])
	}
	if rows[3].EstimatedCostUSD != nil || rows[3].UnknownUsage || !rows[3].Unpriced {
		t.Fatalf("request without a configured price should be marked unpriced: %+v", rows[3])
	}

	alphaRows, err := store.Requests("2026-12-08", "2026-12-08", "alpha")
	if err != nil {
		t.Fatal(err)
	}
	if len(alphaRows) != 4 {
		t.Fatalf("model filter should return only four alpha requests, got %+v", alphaRows)
	}
	for _, row := range alphaRows {
		if row.Model != "alpha" {
			t.Fatalf("model filter returned %q", row.Model)
		}
	}
}

func TestLegacyKeyUsageMigrationRepairsKeyIDWithoutDoubleCounting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "usage-costs.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Append(Record{ID: "shared-request", CreatedAt: "2026-12-08T10:00:00Z", Model: "alpha"}); err != nil {
		t.Fatal(err)
	}
	input := int64(7)
	legacy := []key_usage.Record{
		{ID: "shared-request", CreatedAt: "2026-12-08T10:00:00Z", KeyID: key_usage.IDFromKey("alpha-test-key"), Model: "alpha"},
		{ID: "legacy-only", CreatedAt: "2026-12-08T11:00:00Z", KeyID: key_usage.AnonymousKeyID, Model: "beta", InputTokens: &input},
	}
	if err := store.ImportLegacyKeyUsage(legacy); err != nil {
		t.Fatal(err)
	}
	if err := store.ImportLegacyKeyUsage(legacy); err != nil {
		t.Fatal(err)
	}
	if len(store.records) != 2 {
		t.Fatalf("migration should keep one row per request ID, got %d", len(store.records))
	}
	keyID := key_usage.IDFromKey("alpha-test-key")
	alpha, err := store.KeyUsage(keyID, "2026-12-08", "2026-12-08")
	if err != nil || alpha.Requests != 1 || len(alpha.Records) != 1 || alpha.Records[0].ID != "shared-request" {
		t.Fatalf("matching legacy request should fill the old key ID once: result=%+v err=%v", alpha, err)
	}
	unkeyed, err := store.KeyUsage(key_usage.UnkeyedID, "2026-12-08", "2026-12-08")
	if err != nil || unkeyed.Requests != 1 || len(unkeyed.Records) != 1 || unkeyed.Records[0].ID != "legacy-only" {
		t.Fatalf("legacy-only anonymous request should be imported once: result=%+v err=%v", unkeyed, err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	store, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.ImportLegacyKeyUsage(legacy); err != nil {
		t.Fatal(err)
	}
	alpha, err = store.KeyUsage(keyID, "2026-12-08", "2026-12-08")
	if err != nil || alpha.Requests != 1 || len(alpha.Records) != 1 {
		t.Fatalf("restart should preserve key ID repair without duplicate counts: result=%+v err=%v", alpha, err)
	}
	all, err := store.KeyUsage("", "2026-12-08", "2026-12-08")
	if err != nil || all.Requests != 2 || len(all.Records) != 2 {
		t.Fatalf("restart should retain exactly two unique requests: result=%+v err=%v", all, err)
	}
}
