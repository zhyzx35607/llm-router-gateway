package usage_costs

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/gateway/key_usage"
)

type KeySummary struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Requests int    `json:"requests"`
	LastSeen string `json:"last_seen"`
	KeyUsageTotals
}

type KeyUsageTotals struct {
	InputTokens           *int64   `json:"input_tokens"`
	OutputTokens          *int64   `json:"output_tokens"`
	CachedInputTokens     *int64   `json:"cached_input_tokens"`
	EstimatedCostUSD      *float64 `json:"estimated_cost_usd"`
	KnownEstimatedCostUSD *float64 `json:"known_estimated_cost_usd"`
	UnknownUsageRequests  int      `json:"unknown_usage_requests"`
	UnpricedRequests      int      `json:"unpriced_requests"`
}

type KeyModelUsage struct {
	Model    string `json:"model"`
	Provider string `json:"provider,omitempty"`
	Requests int    `json:"requests"`
	KeyUsageTotals
}

type KeyDailyUsage struct {
	Date     string `json:"date"`
	Requests int    `json:"requests"`
	KeyUsageTotals
}

type KeyRecordTokens struct {
	Input       *int64 `json:"input"`
	Output      *int64 `json:"output"`
	CachedInput *int64 `json:"cached_input"`
}

type KeyUsageRecord struct {
	ID               string           `json:"id"`
	Time             string           `json:"time"`
	KeyLabel         string           `json:"key_label"`
	Model            string           `json:"model"`
	Provider         string           `json:"provider,omitempty"`
	Status           string           `json:"status,omitempty"`
	StatusCode       int              `json:"status_code,omitempty"`
	Tokens           *KeyRecordTokens `json:"tokens"`
	EstimatedCostUSD *float64         `json:"estimated_cost_usd"`
	UnknownUsage     bool             `json:"unknown_usage"`
	Unpriced         bool             `json:"unpriced"`
}

type KeyUsageResult struct {
	KeyID    string           `json:"key_id"`
	From     string           `json:"from"`
	To       string           `json:"to"`
	Requests int              `json:"requests"`
	Models   []KeyModelUsage  `json:"models"`
	Daily    []KeyDailyUsage  `json:"daily"`
	Records  []KeyUsageRecord `json:"records"`
}

// KeyUsageKeys returns pseudonymous caller identities and their latest request.
func (s *Store) KeyUsageKeys() []KeySummary {
	keys, _ := s.KeyUsageKeysInRange("", "")
	return keys
}

// KeyUsageKeysInRange returns caller summaries filtered by inclusive UTC dates.
func (s *Store) KeyUsageKeysInRange(from, to string) ([]KeySummary, error) {
	start, err := parseDate(from)
	if err != nil {
		return nil, fmt.Errorf("invalid from date: %w", err)
	}
	end, err := parseDate(to)
	if err != nil {
		return nil, fmt.Errorf("invalid to date: %w", err)
	}
	if !start.IsZero() && !end.IsZero() && start.After(end) {
		return nil, errors.New("from date must not be after to date")
	}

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

	byID := make(map[string]*KeySummary)
	lastSeenAt := make(map[string]time.Time)
	for _, record := range records {
		createdAt, err := time.Parse(time.RFC3339Nano, record.CreatedAt)
		if err != nil {
			continue
		}
		day := createdAt.UTC().Format("2006-01-02")
		date, _ := time.Parse("2006-01-02", day)
		if (!start.IsZero() && date.Before(start)) || (!end.IsZero() && date.After(end)) {
			continue
		}
		id := effectiveKeyID(record.KeyID)
		row := byID[id]
		if row == nil {
			row = &KeySummary{ID: id, Label: key_usage.Label(id)}
			byID[id] = row
		}
		row.Requests++
		addRecordTotals(&row.KeyUsageTotals, record.Usage)
		cost, unknownUsage, unpriced := estimateCost(record, prices)
		addRecordCost(&row.KeyUsageTotals, cost, unknownUsage, unpriced)
		if createdAt.After(lastSeenAt[id]) {
			lastSeenAt[id] = createdAt
			row.LastSeen = createdAt.UTC().Format(time.RFC3339Nano)
		}
	}

	result := make([]KeySummary, 0, len(byID))
	for _, row := range byID {
		finalizeKeyUsageTotals(&row.KeyUsageTotals)
		result = append(result, *row)
	}
	sort.Slice(result, func(i, j int) bool {
		firstSeen := lastSeenAt[result[i].ID]
		secondSeen := lastSeenAt[result[j].ID]
		if firstSeen.Equal(secondSeen) {
			return result[i].ID < result[j].ID
		}
		return firstSeen.After(secondSeen)
	})
	return result, nil
}

// KeyUsage returns detail and rollups for a caller key and inclusive UTC dates.
// An empty keyID includes all records. Records from logs written before key
// tracking are grouped under the legacy-unknown identity.
func (s *Store) KeyUsage(keyID, from, to string) (KeyUsageResult, error) {
	start, err := parseDate(from)
	if err != nil {
		return KeyUsageResult{}, fmt.Errorf("invalid from date: %w", err)
	}
	end, err := parseDate(to)
	if err != nil {
		return KeyUsageResult{}, fmt.Errorf("invalid to date: %w", err)
	}
	if !start.IsZero() && !end.IsZero() && start.After(end) {
		return KeyUsageResult{}, errors.New("from date must not be after to date")
	}
	if keyID != "" && keyID != key_usage.UnkeyedID && keyID != key_usage.LegacyUnknownID && !key_usage.ValidID(keyID) {
		return KeyUsageResult{}, errors.New("invalid key_id")
	}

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

	result := KeyUsageResult{
		KeyID:   keyID,
		From:    from,
		To:      to,
		Models:  make([]KeyModelUsage, 0),
		Daily:   make([]KeyDailyUsage, 0),
		Records: make([]KeyUsageRecord, 0),
	}
	models := make(map[string]*KeyModelUsage)
	days := make(map[string]*KeyDailyUsage)
	type recordSort struct {
		row KeyUsageRecord
		at  time.Time
	}
	detailRecords := make([]recordSort, 0)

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
		recordKeyID := effectiveKeyID(record.KeyID)
		if keyID != "" && recordKeyID != keyID {
			continue
		}
		result.Requests++
		modelKey := record.Provider + "\x00" + record.Model
		if models[modelKey] == nil {
			models[modelKey] = &KeyModelUsage{Model: record.Model, Provider: record.Provider}
		}
		models[modelKey].Requests++
		dayRow := days[day]
		if dayRow == nil {
			dayRow = &KeyDailyUsage{Date: day}
			days[day] = dayRow
		}
		dayRow.Requests++
		addRecordTotals(&models[modelKey].KeyUsageTotals, record.Usage)
		addRecordTotals(&days[day].KeyUsageTotals, record.Usage)
		cost, unknownUsage, unpriced := estimateCost(record, prices)
		addRecordCost(&models[modelKey].KeyUsageTotals, cost, unknownUsage, unpriced)
		addRecordCost(&days[day].KeyUsageTotals, cost, unknownUsage, unpriced)

		var tokens *KeyRecordTokens
		if record.Usage != nil {
			tokens = &KeyRecordTokens{
				Input:       cloneInt64(record.Usage.InputTokens),
				Output:      cloneInt64(record.Usage.OutputTokens),
				CachedInput: cloneInt64(record.Usage.CachedInputTokens),
			}
		}
		detailRecords = append(detailRecords, recordSort{
			row: KeyUsageRecord{
				ID: record.ID, Time: record.CreatedAt, KeyLabel: key_usage.Label(recordKeyID),
				Model: record.Model, Provider: record.Provider, Status: record.Status,
				StatusCode: record.StatusCode, Tokens: tokens, EstimatedCostUSD: cost,
				UnknownUsage: unknownUsage, Unpriced: unpriced,
			},
			at: createdAt,
		})
	}

	for _, row := range models {
		finalizeKeyUsageTotals(&row.KeyUsageTotals)
		result.Models = append(result.Models, *row)
	}
	for _, row := range days {
		finalizeKeyUsageTotals(&row.KeyUsageTotals)
		result.Daily = append(result.Daily, *row)
	}
	sort.Slice(result.Models, func(i, j int) bool {
		if result.Models[i].Requests != result.Models[j].Requests {
			return result.Models[i].Requests > result.Models[j].Requests
		}
		if result.Models[i].Model == result.Models[j].Model {
			return result.Models[i].Provider < result.Models[j].Provider
		}
		return result.Models[i].Model < result.Models[j].Model
	})
	sort.Slice(result.Daily, func(i, j int) bool { return result.Daily[i].Date < result.Daily[j].Date })
	sort.Slice(detailRecords, func(i, j int) bool {
		if detailRecords[i].at.Equal(detailRecords[j].at) {
			return detailRecords[i].row.ID > detailRecords[j].row.ID
		}
		return detailRecords[i].at.After(detailRecords[j].at)
	})
	for _, record := range detailRecords {
		result.Records = append(result.Records, record.row)
	}
	return result, nil
}

func effectiveKeyID(id string) string {
	if id == "" {
		return key_usage.LegacyUnknownID
	}
	return id
}

func addRecordTotals(totals *KeyUsageTotals, usage *Usage) {
	if usage == nil {
		return
	}
	addKnown(&totals.InputTokens, usage.InputTokens)
	addKnown(&totals.OutputTokens, usage.OutputTokens)
	addKnown(&totals.CachedInputTokens, usage.CachedInputTokens)
}

func addRecordCost(totals *KeyUsageTotals, cost *float64, unknownUsage, unpriced bool) {
	if unknownUsage {
		totals.UnknownUsageRequests++
		return
	}
	if unpriced {
		totals.UnpricedRequests++
		return
	}
	if cost == nil {
		return
	}
	if totals.KnownEstimatedCostUSD == nil {
		knownCost := *cost
		totals.KnownEstimatedCostUSD = &knownCost
		return
	}
	*totals.KnownEstimatedCostUSD += *cost
}

func finalizeKeyUsageTotals(totals *KeyUsageTotals) {
	if totals.KnownEstimatedCostUSD == nil || totals.UnknownUsageRequests > 0 || totals.UnpricedRequests > 0 {
		return
	}
	cost := *totals.KnownEstimatedCostUSD
	totals.EstimatedCostUSD = &cost
}
