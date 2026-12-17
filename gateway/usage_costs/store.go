// Package usage_costs stores gateway usage and derives daily cost estimates.
package usage_costs

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/gateway/key_usage"
	"github.com/zhyzx35607/llm-router-gateway/gateway/route_journey"
)

// Usage keeps absent upstream token fields absent. CachedInputTokens is a
// detail within InputTokens and can be unavailable even when both are known.
type Usage struct {
	InputTokens       *int64 `json:"input_tokens"`
	OutputTokens      *int64 `json:"output_tokens"`
	CachedInputTokens *int64 `json:"cached_input_tokens,omitempty"`
	TotalTokens       *int64 `json:"total_tokens,omitempty"`
}

// Record is the billing-relevant part of a completed gateway request.
type Record struct {
	ID               string `json:"id"`
	CreatedAt        string `json:"created_at"`
	Model            string `json:"model"`
	Project          string `json:"project,omitempty"`
	LatencyMS        *int64 `json:"latency_ms,omitempty"`
	FirstTokenMS     *int64 `json:"first_token_ms,omitempty"`
	OutputDurationMS *int64 `json:"output_duration_ms,omitempty"`
	Provider         string `json:"provider,omitempty"`
	Usage            *Usage `json:"usage"`
	KeyID            string `json:"key_id,omitempty"`
	Status           string `json:"status,omitempty"`
	StatusCode       int    `json:"status_code,omitempty"`

	Attempts []route_journey.Attempt `json:"attempts,omitempty"`
}

// Price rates are USD per 1,000 tokens. A missing cached rate uses the input
// rate; input and output rates must both be present before a cost is known.
type Price struct {
	Model               string   `json:"model"`
	Provider            string   `json:"provider,omitempty"`
	InputUSDPer1K       *float64 `json:"input_usd_per_1k"`
	OutputUSDPer1K      *float64 `json:"output_usd_per_1k"`
	CachedInputUSDPer1K *float64 `json:"cached_input_usd_per_1k,omitempty"`
}

// DailyModel is a daily rollup. Nil token or cost values mean unavailable,
// not zero. UnknownUsageRequests and UnpricedRequests explain missing costs.
type DailyModel struct {
	Date                  string   `json:"date"`
	Provider              string   `json:"provider,omitempty"`
	Model                 string   `json:"model"`
	Requests              int      `json:"requests"`
	InputTokens           *int64   `json:"input_tokens"`
	OutputTokens          *int64   `json:"output_tokens"`
	CachedInputTokens     *int64   `json:"cached_input_tokens"`
	EstimatedCostUSD      *float64 `json:"estimated_cost_usd"`
	KnownEstimatedCostUSD *float64 `json:"known_estimated_cost_usd"`
	UnknownUsageRequests  int      `json:"unknown_usage_requests"`
	UnpricedRequests      int      `json:"unpriced_requests"`
}

// RequestDetail pairs a request record with the current estimated cost and
// the same usage and pricing status used by daily summaries.
type RequestDetail struct {
	Record
	EstimatedCostUSD *float64 `json:"estimated_cost_usd"`
	UnknownUsage     bool     `json:"unknown_usage"`
	Unpriced         bool     `json:"unpriced"`
}

type diskPrices struct {
	Prices []Price `json:"prices"`
}

// Store persists records as append-only JSON lines and editable prices in a
// small JSON file beside the configured path.
type Store struct {
	mu         sync.RWMutex
	pricesPath string
	log        *os.File
	records    []Record
	prices     map[string]Price
}

// NewMemory creates a store that does not persist changes.
func NewMemory() *Store {
	return &Store{prices: make(map[string]Price)}
}

// Open loads a persistent store. path names the price JSON file; request
// records are kept in a sibling JSON-lines file. An empty path is in-memory.
func Open(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return NewMemory(), nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create usage-cost directory: %w", err)
	}
	store := &Store{pricesPath: path, prices: make(map[string]Price)}
	logPath := recordsPath(path)
	file, err := os.OpenFile(logPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open usage records: %w", err)
	}
	store.log = file
	store.records, err = readRecords(file)
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	if _, err := file.Seek(0, 2); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("seek usage records: %w", err)
	}
	if err := store.loadPrices(); err != nil {
		_ = file.Close()
		return nil, err
	}
	return store, nil
}

// ReadRecords reads the request JSON-lines file beside the configured prices
// path without creating files or loading the price table. Missing records are
// treated as an empty log.
func ReadRecords(pricesPath string) ([]Record, error) {
	if strings.TrimSpace(pricesPath) == "" {
		return []Record{}, nil
	}
	file, err := os.Open(recordsPath(pricesPath))
	if errors.Is(err, os.ErrNotExist) {
		return []Record{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open usage records: %w", err)
	}
	defer file.Close()
	return readRecords(file)
}

func readRecords(reader io.Reader) ([]Record, error) {
	var records []Record
	indices := make(map[string]int)
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		var record Record
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			return nil, fmt.Errorf("decode usage record: %w", err)
		}
		if index, exists := indices[record.ID]; exists {
			records[index] = mergeRecord(records[index], record)
		} else {
			indices[record.ID] = len(records)
			records = append(records, record)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read usage records: %w", err)
	}
	return records, nil
}

// Close releases the persistent append log. It is safe to call on memory stores.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.log == nil {
		return nil
	}
	err := s.log.Close()
	s.log = nil
	return err
}

// Append stores one request record. Requests are retained across restarts.
func (s *Store) Append(record Record) error {
	if strings.TrimSpace(record.ID) == "" || strings.TrimSpace(record.Model) == "" {
		return errors.New("usage record requires an id and model")
	}
	if record.KeyID != "" && record.KeyID != key_usage.UnkeyedID && record.KeyID != key_usage.LegacyUnknownID && !key_usage.ValidID(record.KeyID) {
		return errors.New("usage record has invalid key_id")
	}
	if _, err := time.Parse(time.RFC3339Nano, record.CreatedAt); err != nil {
		return fmt.Errorf("usage record has invalid created_at: %w", err)
	}
	record = cloneRecord(record)
	data, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("encode usage record: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.log != nil {
		if _, err := s.log.Write(append(data, '\n')); err != nil {
			return fmt.Errorf("write usage record: %w", err)
		}
	}
	s.records = append(s.records, record)
	return nil
}

// ImportLegacyKeyUsage copies records from the former key-usage log. Matching
// request IDs are counted once; a legacy key ID fills a missing ID in the
// unified log, which older versions wrote before key tracking was added.
func (s *Store) ImportLegacyKeyUsage(records []key_usage.Record) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	indices := make(map[string]int, len(s.records)+len(records))
	for i, record := range s.records {
		indices[record.ID] = i
	}
	for _, legacy := range records {
		keyID := legacyKeyID(legacy.KeyID)
		if index, exists := indices[legacy.ID]; exists {
			current := s.records[index]
			if current.KeyID == "" && keyID != "" {
				current.KeyID = keyID
				if err := s.writeRecord(current); err != nil {
					return err
				}
				s.records[index] = current
			}
			continue
		}
		var usage *Usage
		if legacy.InputTokens != nil || legacy.OutputTokens != nil {
			usage = &Usage{InputTokens: cloneInt64(legacy.InputTokens), OutputTokens: cloneInt64(legacy.OutputTokens)}
		}
		record := Record{
			ID: legacy.ID, CreatedAt: legacy.CreatedAt, Model: legacy.Model,
			Provider: legacy.Provider, Usage: usage, KeyID: keyID, StatusCode: legacy.StatusCode,
		}
		if strings.TrimSpace(record.ID) == "" || strings.TrimSpace(record.Model) == "" {
			return errors.New("legacy key usage record requires an id and model")
		}
		if _, err := time.Parse(time.RFC3339Nano, record.CreatedAt); err != nil {
			return fmt.Errorf("legacy key usage record has invalid created_at: %w", err)
		}
		if err := s.writeRecord(record); err != nil {
			return err
		}
		s.records = append(s.records, record)
		indices[record.ID] = len(s.records) - 1
	}
	return nil
}

func (s *Store) writeRecord(record Record) error {
	data, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("encode migrated usage record: %w", err)
	}
	if s.log != nil {
		if _, err := s.log.Write(append(data, '\n')); err != nil {
			return fmt.Errorf("write migrated usage record: %w", err)
		}
	}
	return nil
}

func legacyKeyID(id string) string {
	switch {
	case id == key_usage.AnonymousKeyID:
		return key_usage.UnkeyedID
	case id == "":
		return key_usage.LegacyUnknownID
	case key_usage.ValidID(id):
		return id
	default:
		return key_usage.LegacyUnknownID
	}
}

func mergeRecord(current, update Record) Record {
	if len(update.Attempts) == 0 {
		update.Attempts = slices.Clone(current.Attempts)
	}
	if strings.TrimSpace(update.Project) == "" {
		update.Project = current.Project
	}
	if update.KeyID == "" {
		update.KeyID = current.KeyID
	}
	if update.Provider == "" {
		update.Provider = current.Provider
	}
	if update.Status == "" {
		update.Status = current.Status
	}
	if update.StatusCode == 0 {
		update.StatusCode = current.StatusCode
	}
	if update.LatencyMS == nil {
		update.LatencyMS = cloneInt64(current.LatencyMS)
	}
	if update.FirstTokenMS == nil {
		update.FirstTokenMS = cloneInt64(current.FirstTokenMS)
	}
	if update.OutputDurationMS == nil {
		update.OutputDurationMS = cloneInt64(current.OutputDurationMS)
	}
	if update.Usage == nil {
		update.Usage = current.Usage
	} else if current.Usage != nil {
		if update.Usage.InputTokens == nil {
			update.Usage.InputTokens = cloneInt64(current.Usage.InputTokens)
		}
		if update.Usage.OutputTokens == nil {
			update.Usage.OutputTokens = cloneInt64(current.Usage.OutputTokens)
		}
		if update.Usage.CachedInputTokens == nil {
			update.Usage.CachedInputTokens = cloneInt64(current.Usage.CachedInputTokens)
		}
		if update.Usage.TotalTokens == nil {
			update.Usage.TotalTokens = cloneInt64(current.Usage.TotalTokens)
		}
	}
	return update
}

// Prices returns the saved model rates in model-name order.
func (s *Store) Prices() []Price {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]Price, 0, len(s.prices))
	for _, price := range s.prices {
		result = append(result, clonePrice(price))
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Model == result[j].Model {
			return result[i].Provider < result[j].Provider
		}
		return result[i].Model < result[j].Model
	})
	return result
}

// SetPrice creates or replaces rates for a model. Passing no rates deletes its
// price, allowing callers to clear an earlier entry without another endpoint.
func (s *Store) SetPrice(price Price) error {
	price.Model = strings.TrimSpace(price.Model)
	price.Provider = strings.TrimSpace(price.Provider)
	if price.Model == "" {
		return errors.New("price requires a model")
	}
	for _, rate := range []*float64{price.InputUSDPer1K, price.OutputUSDPer1K, price.CachedInputUSDPer1K} {
		if rate != nil && (math.IsNaN(*rate) || math.IsInf(*rate, 0) || *rate < 0) {
			return errors.New("token prices must be finite and non-negative")
		}
	}
	price = clonePrice(price)
	s.mu.Lock()
	defer s.mu.Unlock()
	updated := make(map[string]Price, len(s.prices)+1)
	for key, current := range s.prices {
		updated[key] = current
	}
	key := priceKey(price.Provider, price.Model)
	if price.InputUSDPer1K == nil && price.OutputUSDPer1K == nil && price.CachedInputUSDPer1K == nil {
		delete(updated, key)
	} else {
		updated[key] = price
	}
	if err := s.persistPrices(updated); err != nil {
		return err
	}
	s.prices = updated
	return nil
}

// Summary returns daily model totals for inclusive UTC dates. Empty bounds are
// unbounded; invalid dates or a reversed range return an error.
func (s *Store) Summary(from, to string) ([]DailyModel, error) {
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
	for model, price := range s.prices {
		prices[model] = clonePrice(price)
	}
	s.mu.RUnlock()

	byKey := make(map[string]*DailyModel)
	costByKey := make(map[string]float64)
	costCount := make(map[string]int)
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
		key := day + "\x00" + record.Provider + "\x00" + record.Model
		row := byKey[key]
		if row == nil {
			row = &DailyModel{Date: day, Provider: record.Provider, Model: record.Model}
			byKey[key] = row
		}
		row.Requests++
		if record.Usage != nil {
			addKnown(&row.InputTokens, record.Usage.InputTokens)
			addKnown(&row.OutputTokens, record.Usage.OutputTokens)
			addKnown(&row.CachedInputTokens, record.Usage.CachedInputTokens)
		}
		cost, unknownUsage, unpriced := estimateCost(record, prices)
		if unknownUsage {
			row.UnknownUsageRequests++
			continue
		}
		if unpriced {
			row.UnpricedRequests++
			continue
		}
		costByKey[key] += *cost
		costCount[key]++
	}

	result := make([]DailyModel, 0, len(byKey))
	for key, row := range byKey {
		if costCount[key] > 0 {
			cost := costByKey[key]
			row.KnownEstimatedCostUSD = &cost
			if row.UnknownUsageRequests == 0 && row.UnpricedRequests == 0 {
				row.EstimatedCostUSD = &cost
			}
		}
		result = append(result, *row)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Date == result[j].Date {
			if result[i].Model == result[j].Model {
				return result[i].Provider < result[j].Provider
			}
			return result[i].Model < result[j].Model
		}
		return result[i].Date < result[j].Date
	})
	return result, nil
}

// Requests returns billing records without route attempts in an inclusive UTC
// date range. Empty bounds and model select all values. Ties retain append order.
func (s *Store) Requests(from, to, model string) ([]RequestDetail, error) {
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
	for index, record := range s.records {
		record.Attempts = nil
		records[index] = cloneRecord(record)
	}
	prices := make(map[string]Price, len(s.prices))
	for key, price := range s.prices {
		prices[key] = clonePrice(price)
	}
	s.mu.RUnlock()

	type datedDetail struct {
		request RequestDetail
		created time.Time
	}
	model = strings.TrimSpace(model)
	matched := make([]datedDetail, 0)
	for _, record := range records {
		if model != "" && record.Model != model {
			continue
		}
		created, parseErr := time.Parse(time.RFC3339Nano, record.CreatedAt)
		if parseErr != nil {
			continue
		}
		date := created.UTC().Truncate(24 * time.Hour)
		if (!start.IsZero() && date.Before(start)) || (!end.IsZero() && date.After(end)) {
			continue
		}
		cost, unknownUsage, unpriced := estimateCost(record, prices)
		matched = append(matched, datedDetail{
			request: RequestDetail{
				Record:           record,
				EstimatedCostUSD: cost,
				UnknownUsage:     unknownUsage,
				Unpriced:         unpriced,
			},
			created: created,
		})
	}
	sort.SliceStable(matched, func(i, j int) bool {
		return matched[i].created.After(matched[j].created)
	})
	result := make([]RequestDetail, len(matched))
	for i := range matched {
		result[i] = matched[i].request
	}
	return result, nil
}

// Snapshot returns a deep copy of all persisted usage records.
func (s *Store) Snapshot() []Record {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]Record, len(s.records))
	for i := range s.records {
		result[i] = cloneRecord(s.records[i])
	}
	return result
}

// RequestByID returns one persisted request with its current estimated cost.
func (s *Store) RequestByID(id string) (RequestDetail, bool) {
	s.mu.RLock()
	var record Record
	found := false
	for i := len(s.records) - 1; i >= 0; i-- {
		if s.records[i].ID == id {
			record = cloneRecord(s.records[i])
			found = true
			break
		}
	}
	prices := make(map[string]Price, len(s.prices))
	for key, price := range s.prices {
		prices[key] = clonePrice(price)
	}
	s.mu.RUnlock()
	if !found {
		return RequestDetail{}, false
	}
	cost, unknownUsage, unpriced := estimateCost(record, prices)
	return RequestDetail{
		Record: record, EstimatedCostUSD: cost,
		UnknownUsage: unknownUsage, Unpriced: unpriced,
	}, true
}

func estimateCost(record Record, prices map[string]Price) (cost *float64, unknownUsage, unpriced bool) {
	usage := record.Usage
	if usage == nil || usage.InputTokens == nil || usage.OutputTokens == nil || *usage.InputTokens < 0 || *usage.OutputTokens < 0 {
		return nil, true, false
	}
	cached := int64(0)
	if usage.CachedInputTokens != nil {
		cached = *usage.CachedInputTokens
	}
	if cached < 0 || cached > *usage.InputTokens {
		return nil, true, false
	}
	price, priced := prices[priceKey(record.Provider, record.Model)]
	if !priced && record.Provider != "" {
		price, priced = prices[priceKey("", record.Model)]
	}
	if !priced || price.InputUSDPer1K == nil || price.OutputUSDPer1K == nil {
		return nil, false, true
	}
	inputCost := float64(*usage.InputTokens-cached) * *price.InputUSDPer1K
	if price.CachedInputUSDPer1K != nil {
		inputCost += float64(cached) * *price.CachedInputUSDPer1K
	} else {
		inputCost += float64(cached) * *price.InputUSDPer1K
	}
	estimated := (inputCost + float64(*usage.OutputTokens)**price.OutputUSDPer1K) / 1000
	return &estimated, false, false
}

func (s *Store) loadPrices() error {
	data, err := os.ReadFile(s.pricesPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read usage prices: %w", err)
	}
	var file diskPrices
	if err := json.Unmarshal(data, &file); err != nil {
		return fmt.Errorf("decode usage prices: %w", err)
	}
	for _, price := range file.Prices {
		if strings.TrimSpace(price.Model) == "" {
			return errors.New("decode usage prices: model is required")
		}
		for _, rate := range []*float64{price.InputUSDPer1K, price.OutputUSDPer1K, price.CachedInputUSDPer1K} {
			if rate != nil && (math.IsNaN(*rate) || math.IsInf(*rate, 0) || *rate < 0) {
				return fmt.Errorf("decode usage prices: invalid rate for model %q", price.Model)
			}
		}
		s.prices[priceKey(price.Provider, price.Model)] = clonePrice(price)
	}
	return nil
}

func (s *Store) persistPrices(prices map[string]Price) error {
	if s.pricesPath == "" {
		return nil
	}
	file := diskPrices{Prices: make([]Price, 0, len(prices))}
	for _, price := range prices {
		file.Prices = append(file.Prices, clonePrice(price))
	}
	sort.Slice(file.Prices, func(i, j int) bool {
		if file.Prices[i].Model == file.Prices[j].Model {
			return file.Prices[i].Provider < file.Prices[j].Provider
		}
		return file.Prices[i].Model < file.Prices[j].Model
	})
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return fmt.Errorf("encode usage prices: %w", err)
	}
	path := s.pricesPath
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, data, 0o600); err != nil {
		return fmt.Errorf("write usage prices: %w", err)
	}
	if err := os.Rename(temporary, path); err != nil {
		_ = os.Remove(temporary)
		return fmt.Errorf("save usage prices: %w", err)
	}
	return nil
}

func recordsPath(pricesPath string) string {
	extension := filepath.Ext(pricesPath)
	if extension != "" {
		return strings.TrimSuffix(pricesPath, extension) + ".jsonl"
	}
	return pricesPath + ".jsonl"
}

func priceKey(provider, model string) string {
	return provider + "\x00" + model
}

func parseDate(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return time.Time{}, err
	}
	return parsed.UTC(), nil
}

func addKnown(total **int64, value *int64) {
	if value == nil {
		return
	}
	if *total == nil {
		initial := int64(0)
		*total = &initial
	}
	**total += *value
}

func cloneRecord(record Record) Record {
	record.LatencyMS = cloneInt64(record.LatencyMS)
	record.FirstTokenMS = cloneInt64(record.FirstTokenMS)
	record.OutputDurationMS = cloneInt64(record.OutputDurationMS)
	record.Attempts = slices.Clone(record.Attempts)
	if record.Usage != nil {
		usage := *record.Usage
		usage.InputTokens = cloneInt64(usage.InputTokens)
		usage.OutputTokens = cloneInt64(usage.OutputTokens)
		usage.CachedInputTokens = cloneInt64(usage.CachedInputTokens)
		usage.TotalTokens = cloneInt64(usage.TotalTokens)
		record.Usage = &usage
	}
	return record
}

func clonePrice(price Price) Price {
	price.InputUSDPer1K = cloneFloat64(price.InputUSDPer1K)
	price.OutputUSDPer1K = cloneFloat64(price.OutputUSDPer1K)
	price.CachedInputUSDPer1K = cloneFloat64(price.CachedInputUSDPer1K)
	return price
}

func cloneInt64(value *int64) *int64 {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func cloneFloat64(value *float64) *float64 {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}
