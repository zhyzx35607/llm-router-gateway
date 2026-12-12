package gateway

import (
	"encoding/csv"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/zhyzx35607/llm-router-gateway/gateway/key_usage"
	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
)

type keyUsageBreakdownMetrics struct {
	Requests              int      `json:"requests"`
	InputTokens           *int64   `json:"input_tokens"`
	OutputTokens          *int64   `json:"output_tokens"`
	EstimatedCostUSD      *float64 `json:"estimated_cost_usd"`
	KnownEstimatedCostUSD *float64 `json:"known_estimated_cost_usd"`
	UnknownUsageRequests  int      `json:"unknown_usage_requests"`
	UnpricedRequests      int      `json:"unpriced_requests"`
}

type keyUsageBreakdownModel struct {
	Model string `json:"model"`
	keyUsageBreakdownMetrics
}

type keyUsageBreakdownDay struct {
	Date string `json:"date"`
	keyUsageBreakdownMetrics
}

type keyUsageBreakdownResponse struct {
	Requests int                      `json:"requests"`
	Models   []keyUsageBreakdownModel `json:"models"`
	Daily    []keyUsageBreakdownDay   `json:"daily"`
	Records  []struct {
		ID               string   `json:"id"`
		EstimatedCostUSD *float64 `json:"estimated_cost_usd"`
		UnknownUsage     bool     `json:"unknown_usage"`
		Unpriced         bool     `json:"unpriced"`
		Tokens           *struct {
			Input  *int64 `json:"input"`
			Output *int64 `json:"output"`
		} `json:"tokens"`
	} `json:"records"`
}

type keyUsageKeySummary struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	LastSeen string `json:"last_seen"`
	keyUsageBreakdownMetrics
}

func TestDashboardKeyUsageBreakdownEstimatesCostsAndPreservesUnknownValues(t *testing.T) {
	store := usage_costs.NewMemory()
	firstKeyID := key_usage.IDFromKey("key-usage-breakdown-first-secret")
	secondKeyID := key_usage.IDFromKey("key-usage-breakdown-second-secret")
	inputRate, outputRate := 0.01, 0.02
	for _, price := range []usage_costs.Price{
		{Provider: "local", Model: "alpha", InputUSDPer1K: &inputRate, OutputUSDPer1K: &outputRate},
		{Provider: "local", Model: "gamma", InputUSDPer1K: &inputRate, OutputUSDPer1K: &outputRate},
	} {
		if err := store.SetPrice(price); err != nil {
			t.Fatal(err)
		}
	}

	input100, output20 := int64(100), int64(20)
	input50, output10 := int64(50), int64(10)
	input200, output25 := int64(200), int64(25)
	input40, output10Gamma := int64(40), int64(10)
	input10, output5 := int64(10), int64(5)
	input300, output30 := int64(300), int64(30)
	for _, record := range []usage_costs.Record{
		{ID: "alpha-first", CreatedAt: "2026-12-10T09:00:00Z", KeyID: firstKeyID, Provider: "local", Model: "alpha", Usage: &usage_costs.Usage{InputTokens: &input100, OutputTokens: &output20}},
		{ID: "alpha-second", CreatedAt: "2026-12-10T10:00:00Z", KeyID: firstKeyID, Provider: "local", Model: "alpha", Usage: &usage_costs.Usage{InputTokens: &input50, OutputTokens: &output10}},
		{ID: "alpha-unknown", CreatedAt: "2026-12-10T11:00:00Z", KeyID: firstKeyID, Provider: "local", Model: "alpha"},
		{ID: "beta-unpriced", CreatedAt: "2026-12-10T12:00:00Z", KeyID: firstKeyID, Provider: "local", Model: "beta", Usage: &usage_costs.Usage{InputTokens: &input200, OutputTokens: &output25}},
		{ID: "gamma-known", CreatedAt: "2026-12-10T13:00:00Z", KeyID: firstKeyID, Provider: "local", Model: "gamma", Usage: &usage_costs.Usage{InputTokens: &input40, OutputTokens: &output10Gamma}},
		{ID: "other-key", CreatedAt: "2026-12-10T14:00:00Z", KeyID: secondKeyID, Provider: "local", Model: "alpha", Usage: &usage_costs.Usage{InputTokens: &input300, OutputTokens: &output30}},
		{ID: "next-day", CreatedAt: "2026-12-11T08:00:00Z", KeyID: firstKeyID, Provider: "local", Model: "alpha", Usage: &usage_costs.Usage{InputTokens: &input10, OutputTokens: &output5}},
		{ID: "before-range", CreatedAt: "2026-12-09T08:00:00Z", KeyID: firstKeyID, Provider: "local", Model: "alpha", Usage: &usage_costs.Usage{InputTokens: &input10, OutputTokens: &output5}},
		{ID: "after-range", CreatedAt: "2026-12-12T08:00:00Z", KeyID: firstKeyID, Provider: "local", Model: "alpha", Usage: &usage_costs.Usage{InputTokens: &input10, OutputTokens: &output5}},
	} {
		if err := store.Append(record); err != nil {
			t.Fatal(err)
		}
	}

	server := httptest.NewServer(New(Config{UsageCostsStore: store}))
	defer server.Close()
	query := url.Values{
		"key_id": {firstKeyID},
		"from":   {"2026-12-10"},
		"to":     {"2026-12-11"},
	}
	response, err := http.Get(server.URL + "/dashboard/api/key-usage?" + query.Encode())
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("key usage status = %d, body = %s", response.StatusCode, body)
	}
	if strings.Contains(string(body), "key-usage-breakdown-first-secret") || strings.Contains(string(body), "key-usage-breakdown-second-secret") {
		t.Fatalf("key usage response exposed a raw API key: %s", body)
	}
	var result keyUsageBreakdownResponse
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatal(err)
	}
	if result.Requests != 6 || len(result.Records) != 6 || len(result.Daily) != 2 {
		t.Fatalf("key/date filters returned unexpected counts: requests=%d daily=%+v records=%d", result.Requests, result.Daily, len(result.Records))
	}
	models := make(map[string]keyUsageBreakdownModel, len(result.Models))
	for _, model := range result.Models {
		models[model.Model] = model
	}
	alpha := models["alpha"]
	if alpha.Requests != 4 || alpha.InputTokens == nil || *alpha.InputTokens != 160 || alpha.OutputTokens == nil || *alpha.OutputTokens != 35 || alpha.UnknownUsageRequests != 1 || alpha.UnpricedRequests != 0 {
		t.Fatalf("alpha model totals are incorrect: %+v", alpha)
	}
	assertUnavailableCost(t, "alpha model", alpha.EstimatedCostUSD)
	assertCost(t, "alpha model known subtotal", alpha.KnownEstimatedCostUSD, 0.0023)
	beta := models["beta"]
	if beta.Requests != 1 || beta.UnpricedRequests != 1 || beta.UnknownUsageRequests != 0 || beta.EstimatedCostUSD != nil || beta.KnownEstimatedCostUSD != nil {
		t.Fatalf("unpriced model must retain its missing cost status: %+v", beta)
	}
	gamma := models["gamma"]
	if gamma.Requests != 1 || gamma.EstimatedCostUSD == nil || math.Abs(*gamma.EstimatedCostUSD-0.0006) > 1e-12 {
		t.Fatalf("priced model cost is incorrect: %+v", gamma)
	}
	assertCost(t, "gamma model known subtotal", gamma.KnownEstimatedCostUSD, 0.0006)
	daily := make(map[string]keyUsageBreakdownDay, len(result.Daily))
	for _, day := range result.Daily {
		daily[day.Date] = day
	}
	firstDay, nextDay := daily["2026-12-10"], daily["2026-12-11"]
	if firstDay.Requests != 5 || firstDay.InputTokens == nil || *firstDay.InputTokens != 390 || firstDay.OutputTokens == nil || *firstDay.OutputTokens != 65 || firstDay.UnknownUsageRequests != 1 || firstDay.UnpricedRequests != 1 {
		t.Fatalf("first daily totals are incorrect: %+v", firstDay)
	}
	assertUnavailableCost(t, "mixed first day", firstDay.EstimatedCostUSD)
	assertCost(t, "mixed first day known subtotal", firstDay.KnownEstimatedCostUSD, 0.0027)
	if nextDay.Requests != 1 || nextDay.EstimatedCostUSD == nil || math.Abs(*nextDay.EstimatedCostUSD-0.0002) > 1e-12 {
		t.Fatalf("next-day totals are incorrect: %+v", nextDay)
	}
	assertCost(t, "next day known subtotal", nextDay.KnownEstimatedCostUSD, 0.0002)
	requests := make(map[string]struct {
		cost     *float64
		unknown  bool
		unpriced bool
	}, len(result.Records))
	for _, record := range result.Records {
		requests[record.ID] = struct {
			cost     *float64
			unknown  bool
			unpriced bool
		}{record.EstimatedCostUSD, record.UnknownUsage, record.Unpriced}
	}
	for _, omitted := range []string{"other-key", "before-range", "after-range"} {
		if _, found := requests[omitted]; found {
			t.Errorf("filtered usage unexpectedly includes %q", omitted)
		}
	}
	if requests["alpha-first"].cost == nil || math.Abs(*requests["alpha-first"].cost-0.0014) > 1e-12 || requests["alpha-first"].unknown || requests["alpha-first"].unpriced {
		t.Errorf("priced request estimate/status is incorrect: %+v", requests["alpha-first"])
	}
	if requests["alpha-unknown"].cost != nil || !requests["alpha-unknown"].unknown || requests["alpha-unknown"].unpriced {
		t.Errorf("missing usage must not appear as a zero-cost request: %+v", requests["alpha-unknown"])
	}
	if requests["beta-unpriced"].cost != nil || requests["beta-unpriced"].unknown || !requests["beta-unpriced"].unpriced {
		t.Errorf("missing price must not appear as a zero-cost request: %+v", requests["beta-unpriced"])
	}

	csvResponse, err := http.Get(server.URL + "/dashboard/api/key-usage/export.csv?" + query.Encode())
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(csvResponse.Body).ReadAll()
	csvResponse.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if csvResponse.StatusCode != http.StatusOK || len(rows) != 7 {
		t.Fatalf("filtered CSV status/count = %d/%d, rows = %q", csvResponse.StatusCode, len(rows), rows)
	}
	columns := make(map[string]int, len(rows[0]))
	for index, column := range rows[0] {
		columns[column] = index
	}
	for _, header := range []string{"请求 ID", "密钥标签", "估算费用（USD）", "用量未知", "价格未配置"} {
		if _, found := columns[header]; !found {
			t.Fatalf("key usage CSV is missing %q column: %q", header, rows[0])
		}
	}
	csvByID := make(map[string][]string, len(rows)-1)
	for _, row := range rows[1:] {
		csvByID[row[columns["请求 ID"]]] = row
		if strings.Contains(strings.Join(row, ","), "key-usage-breakdown-first-secret") || strings.Contains(strings.Join(row, ","), "key-usage-breakdown-second-secret") {
			t.Errorf("key usage CSV exposed a raw API key: %q", row)
		}
		if row[columns["密钥标签"]] != key_usage.Label(firstKeyID) {
			t.Errorf("key usage CSV label is not pseudonymous: %q", row[columns["密钥标签"]])
		}
	}
	for _, omitted := range []string{"other-key", "before-range", "after-range"} {
		if _, found := csvByID[omitted]; found {
			t.Errorf("filtered CSV unexpectedly includes %q", omitted)
		}
	}
	for _, id := range []string{"alpha-unknown", "beta-unpriced"} {
		row, found := csvByID[id]
		if !found {
			t.Errorf("filtered CSV omitted %q", id)
			continue
		}
		if row[columns["估算费用（USD）"]] != "" {
			t.Errorf("CSV should leave unknown cost blank for %q: %q", id, row[columns["估算费用（USD）"]])
		}
	}
	if csvByID["alpha-unknown"][columns["用量未知"]] != "是" || csvByID["alpha-unknown"][columns["价格未配置"]] != "否" {
		t.Errorf("CSV did not identify unknown usage: %q", csvByID["alpha-unknown"])
	}
	if csvByID["beta-unpriced"][columns["用量未知"]] != "否" || csvByID["beta-unpriced"][columns["价格未配置"]] != "是" {
		t.Errorf("CSV did not identify missing price: %q", csvByID["beta-unpriced"])
	}
	knownCost, err := strconv.ParseFloat(csvByID["alpha-first"][columns["估算费用（USD）"]], 64)
	if err != nil || math.Abs(knownCost-0.0014) > 1e-12 {
		t.Errorf("CSV priced request estimate = %q, error = %v", csvByID["alpha-first"][columns["估算费用（USD）"]], err)
	}
}

func TestDashboardKeyUsageKeysSupportsInclusiveUTCDateRange(t *testing.T) {
	store := usage_costs.NewMemory()
	firstKeyID := key_usage.IDFromKey("key-usage-summary-first-secret")
	secondKeyID := key_usage.IDFromKey("key-usage-summary-second-secret")
	inputRate, outputRate := 0.01, 0.02
	if err := store.SetPrice(usage_costs.Price{Provider: "local", Model: "priced", InputUSDPer1K: &inputRate, OutputUSDPer1K: &outputRate}); err != nil {
		t.Fatal(err)
	}
	input100, output20 := int64(100), int64(20)
	input200, output25 := int64(200), int64(25)
	for _, record := range []usage_costs.Record{
		{ID: "start-boundary", CreatedAt: "2026-12-09T19:00:00-05:00", KeyID: firstKeyID, Provider: "local", Model: "priced", Usage: &usage_costs.Usage{InputTokens: &input100, OutputTokens: &output20}},
		{ID: "end-boundary-unpriced", CreatedAt: "2026-12-12T00:59:59+01:00", KeyID: firstKeyID, Provider: "local", Model: "unpriced", Usage: &usage_costs.Usage{InputTokens: &input200, OutputTokens: &output25}},
		{ID: "unknown-usage", CreatedAt: "2026-12-10T12:00:00Z", KeyID: secondKeyID, Provider: "local", Model: "priced"},
		{ID: "before-range", CreatedAt: "2026-12-09T23:59:59Z", KeyID: firstKeyID, Provider: "local", Model: "priced", Usage: &usage_costs.Usage{InputTokens: &input100, OutputTokens: &output20}},
		{ID: "after-range", CreatedAt: "2026-12-12T00:00:00Z", KeyID: firstKeyID, Provider: "local", Model: "priced", Usage: &usage_costs.Usage{InputTokens: &input100, OutputTokens: &output20}},
	} {
		if err := store.Append(record); err != nil {
			t.Fatal(err)
		}
	}

	server := httptest.NewServer(New(Config{UsageCostsStore: store}))
	defer server.Close()
	query := url.Values{"from": {"2026-12-10"}, "to": {"2026-12-11"}}
	response, err := http.Get(server.URL + "/dashboard/api/key-usage/keys?" + query.Encode())
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("key summary status = %d, body = %s", response.StatusCode, body)
	}
	if strings.Contains(string(body), "key-usage-summary-first-secret") || strings.Contains(string(body), "key-usage-summary-second-secret") {
		t.Fatalf("key summary response exposed a raw API key: %s", body)
	}
	var result struct {
		Keys []keyUsageKeySummary `json:"keys"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Keys) != 2 {
		t.Fatalf("key summary returned %d keys, want 2: %+v", len(result.Keys), result.Keys)
	}
	keys := make(map[string]keyUsageKeySummary, len(result.Keys))
	for _, key := range result.Keys {
		keys[key.ID] = key
		if key.Label == "" || key.Label == "key-usage-summary-first-secret" || key.Label == "key-usage-summary-second-secret" {
			t.Errorf("key summary label is not pseudonymous: %+v", key)
		}
	}
	first := keys[firstKeyID]
	if first.Requests != 2 || first.InputTokens == nil || *first.InputTokens != 300 || first.OutputTokens == nil || *first.OutputTokens != 45 {
		t.Fatalf("first key range totals are incorrect: %+v", first)
	}
	if first.LastSeen != "2026-12-11T23:59:59Z" {
		t.Errorf("last_seen = %q, want UTC end boundary", first.LastSeen)
	}
	if first.UnknownUsageRequests != 0 || first.UnpricedRequests != 1 {
		t.Errorf("first key missing-cost statuses are incorrect: %+v", first)
	}
	assertUnavailableCost(t, "first key mixed estimated cost", first.EstimatedCostUSD)
	assertCost(t, "first key known estimated cost", first.KnownEstimatedCostUSD, 0.0014)
	second := keys[secondKeyID]
	if second.Requests != 1 || second.UnknownUsageRequests != 1 || second.UnpricedRequests != 0 {
		t.Errorf("second key unknown usage totals are incorrect: %+v", second)
	}
	assertUnavailableCost(t, "second key estimated cost", second.EstimatedCostUSD)
	if second.KnownEstimatedCostUSD != nil {
		t.Errorf("second key known estimated cost = %v, want nil", *second.KnownEstimatedCostUSD)
	}

	for _, invalidRange := range []string{"from=not-a-date", "from=2026-12-12&to=2026-12-11"} {
		response, err := http.Get(server.URL + "/dashboard/api/key-usage/keys?" + invalidRange)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusBadRequest {
			t.Errorf("invalid date range %q status = %d, want %d", invalidRange, response.StatusCode, http.StatusBadRequest)
		}
	}
}

func assertCost(t *testing.T, label string, cost *float64, knownCost float64) {
	t.Helper()
	if cost == nil || math.Abs(*cost-knownCost) > 1e-12 {
		t.Errorf("%s = %v, want %v", label, cost, knownCost)
	}
}

func assertUnavailableCost(t *testing.T, label string, cost *float64) {
	t.Helper()
	if cost != nil {
		t.Errorf("%s = %v, want nil", label, *cost)
	}
}
