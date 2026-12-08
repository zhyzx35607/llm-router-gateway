// Package usage_costs stores gateway usage and derives daily cost estimates.
package usage_costs

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Usage keeps absent upstream token fields absent. CachedInputTokens is a
// detail within InputTokens and can be unavailable even when both are known.
type Usage struct {
	InputTokens       *int64 `json:"input_tokens"`
	OutputTokens      *int64 `json:"output_tokens"`
	CachedInputTokens *int64 `json:"cached_input_tokens,omitempty"`
}

// Record is the billing-relevant part of a completed gateway request.
type Record struct {
	ID            string `json:"id"`
	CreatedAt     string `json:"created_at"`
	Model         string `json:"model"`
	Provider      string `json:"provider,omitempty"`
	Usage         *Usage `json:"usage"`
	PriceSnapshot *Price `json:"price_snapshot,omitempty"`
	// CapturePriceSnapshot lets live gateway requests persist an explicit
	// unpriced state when no price existed at completion time.
	CapturePriceSnapshot bool `json:"-"`
}

// Price rates use the named currency per 1,000,000 tokens. A missing cached
// rate uses the input rate; input and output rates must both be present before
// a cost is known.
type Price struct {
	Model                      string   `json:"model"`
	Provider                   string   `json:"provider,omitempty"`
	Currency                   string   `json:"currency"`
	InputCostPer1MTokens       *float64 `json:"input_cost_per_1m_tokens"`
	OutputCostPer1MTokens      *float64 `json:"output_cost_per_1m_tokens"`
	CachedInputCostPer1MTokens *float64 `json:"cached_input_cost_per_1m_tokens,omitempty"`
}

// UnmarshalJSON reads the old USD-per-1K fields so existing installations can
// migrate their saved prices without changing their effective rate.
func (p *Price) UnmarshalJSON(data []byte) error {
	var raw struct {
		Model                      string   `json:"model"`
		Provider                   string   `json:"provider"`
		Currency                   string   `json:"currency"`
		InputCostPer1MTokens       *float64 `json:"input_cost_per_1m_tokens"`
		OutputCostPer1MTokens      *float64 `json:"output_cost_per_1m_tokens"`
		CachedInputCostPer1MTokens *float64 `json:"cached_input_cost_per_1m_tokens"`
		InputUSDPer1K              *float64 `json:"input_usd_per_1k"`
		OutputUSDPer1K             *float64 `json:"output_usd_per_1k"`
		CachedInputUSDPer1K        *float64 `json:"cached_input_usd_per_1k"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	p.Model, p.Provider, p.Currency = raw.Model, raw.Provider, normalizeCurrency(raw.Currency)
	p.InputCostPer1MTokens = raw.InputCostPer1MTokens
	p.OutputCostPer1MTokens = raw.OutputCostPer1MTokens
	p.CachedInputCostPer1MTokens = raw.CachedInputCostPer1MTokens
	if p.Currency == "" {
		p.Currency = "USD"
	}
	if p.InputCostPer1MTokens == nil && raw.InputUSDPer1K != nil {
		converted := *raw.InputUSDPer1K * 1000
		p.InputCostPer1MTokens = &converted
	}
	if p.OutputCostPer1MTokens == nil && raw.OutputUSDPer1K != nil {
		converted := *raw.OutputUSDPer1K * 1000
		p.OutputCostPer1MTokens = &converted
	}
	if p.CachedInputCostPer1MTokens == nil && raw.CachedInputUSDPer1K != nil {
		converted := *raw.CachedInputUSDPer1K * 1000
		p.CachedInputCostPer1MTokens = &converted
	}
	return nil
}

// DailyModel is a daily rollup. Nil token or cost values mean unavailable,
// not zero. UnknownUsageRequests and UnpricedRequests explain missing costs.
type DailyModel struct {
	Date                 string   `json:"date"`
	Provider             string   `json:"provider,omitempty"`
	Model                string   `json:"model"`
	Currency             string   `json:"currency"`
	Requests             int      `json:"requests"`
	InputTokens          *int64   `json:"input_tokens"`
	OutputTokens         *int64   `json:"output_tokens"`
	CachedInputTokens    *int64   `json:"cached_input_tokens"`
	EstimatedCost        *float64 `json:"estimated_cost"`
	EstimatedCostUSD     *float64 `json:"estimated_cost_usd,omitempty"`
	UnknownUsageRequests int      `json:"unknown_usage_requests"`
	UnpricedRequests     int      `json:"unpriced_requests"`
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
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		var record Record
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			_ = file.Close()
			return nil, fmt.Errorf("decode usage record: %w", err)
		}
		store.records = append(store.records, record)
	}
	if err := scanner.Err(); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("read usage records: %w", err)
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
	if _, err := time.Parse(time.RFC3339Nano, record.CreatedAt); err != nil {
		return fmt.Errorf("usage record has invalid created_at: %w", err)
	}
	record = cloneRecord(record)
	s.mu.Lock()
	defer s.mu.Unlock()
	if record.PriceSnapshot == nil && !record.CapturePriceSnapshot {
		price, ok := s.prices[priceKey(record.Provider, record.Model)]
		if !ok && record.Provider != "" {
			price, ok = s.prices[priceKey("", record.Model)]
		}
		if ok {
			price = clonePrice(price)
			record.PriceSnapshot = &price
		}
	}
	data, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("encode usage record: %w", err)
	}
	if s.log != nil {
		if _, err := s.log.Write(append(data, '\n')); err != nil {
			return fmt.Errorf("write usage record: %w", err)
		}
	}
	s.records = append(s.records, record)
	return nil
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
	price.Currency = normalizeCurrency(price.Currency)
	if price.Model == "" {
		return errors.New("price requires a model")
	}
	if price.Currency == "" {
		price.Currency = "USD"
	}
	if !validCurrency(price.Currency) {
		return errors.New("currency must be a three-letter code such as USD or CNY")
	}
	for _, rate := range []*float64{price.InputCostPer1MTokens, price.OutputCostPer1MTokens, price.CachedInputCostPer1MTokens} {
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
	if price.InputCostPer1MTokens == nil && price.OutputCostPer1MTokens == nil && price.CachedInputCostPer1MTokens == nil {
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

// PriceFor returns the provider-specific price, falling back to a model-wide
// price when one is configured.
func (s *Store) PriceFor(provider, model string) (Price, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	price, ok := s.prices[priceKey(provider, model)]
	if !ok && provider != "" {
		price, ok = s.prices[priceKey("", model)]
	}
	return clonePrice(price), ok
}

// EstimateCost returns a cost only when usage and both required rates are
// known. Rates are expressed per million tokens.
func EstimateCost(usage *Usage, price *Price) *float64 {
	if usage == nil || price == nil || usage.InputTokens == nil || usage.OutputTokens == nil ||
		price.InputCostPer1MTokens == nil || price.OutputCostPer1MTokens == nil ||
		*usage.InputTokens < 0 || *usage.OutputTokens < 0 {
		return nil
	}
	cached := int64(0)
	if usage.CachedInputTokens != nil {
		cached = *usage.CachedInputTokens
	}
	if cached < 0 || cached > *usage.InputTokens {
		return nil
	}
	inputCost := float64(*usage.InputTokens-cached) * *price.InputCostPer1MTokens
	if price.CachedInputCostPer1MTokens != nil {
		inputCost += float64(cached) * *price.CachedInputCostPer1MTokens
	} else {
		inputCost += float64(cached) * *price.InputCostPer1MTokens
	}
	cost := (inputCost + float64(*usage.OutputTokens)**price.OutputCostPer1MTokens) / 1_000_000
	return &cost
}

// Summary returns daily model totals for inclusive UTC dates. Empty bounds are
// unbounded; invalid dates or a reversed range return an error.
func (s *Store) Summary(from, to string) ([]DailyModel, error) {
	return s.FilteredSummary(from, to, "", "")
}

// FilteredSummary returns daily totals restricted to the selected provider
// and/or model. Currency is part of each row key so unlike currencies never
// share a total.
func (s *Store) FilteredSummary(from, to, provider, model string) ([]DailyModel, error) {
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
	s.mu.RUnlock()

	byKey := make(map[string]*DailyModel)
	costByKey := make(map[string]float64)
	costCount := make(map[string]int)
	for _, record := range records {
		if provider != "" && record.Provider != provider || model != "" && record.Model != model {
			continue
		}
		createdAt, parseErr := time.Parse(time.RFC3339Nano, record.CreatedAt)
		if parseErr != nil {
			continue
		}
		day := createdAt.UTC().Format("2006-01-02")
		date, _ := time.Parse("2006-01-02", day)
		if (!start.IsZero() && date.Before(start)) || (!end.IsZero() && date.After(end)) {
			continue
		}
		currency := ""
		if record.PriceSnapshot != nil {
			currency = normalizeCurrency(record.PriceSnapshot.Currency)
			if currency == "" {
				currency = "USD"
			}
		}
		key := day + "\x00" + record.Provider + "\x00" + record.Model + "\x00" + currency
		row := byKey[key]
		if row == nil {
			row = &DailyModel{Date: day, Provider: record.Provider, Model: record.Model, Currency: currency}
			byKey[key] = row
		}
		row.Requests++
		usage := record.Usage
		if usage == nil {
			row.UnknownUsageRequests++
			continue
		}
		addKnown(&row.InputTokens, usage.InputTokens)
		addKnown(&row.OutputTokens, usage.OutputTokens)
		addKnown(&row.CachedInputTokens, usage.CachedInputTokens)
		if usage.InputTokens == nil || usage.OutputTokens == nil || *usage.InputTokens < 0 || *usage.OutputTokens < 0 {
			row.UnknownUsageRequests++
			continue
		}
		if usage.CachedInputTokens != nil && (*usage.CachedInputTokens < 0 || *usage.CachedInputTokens > *usage.InputTokens) {
			row.UnknownUsageRequests++
			continue
		}
		price := record.PriceSnapshot
		cost := EstimateCost(usage, price)
		if cost == nil {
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
			row.EstimatedCost = &cost
			if row.Currency == "USD" {
				row.EstimatedCostUSD = &cost
			}
		}
		result = append(result, *row)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Date == result[j].Date {
			if result[i].Provider == result[j].Provider {
				if result[i].Model == result[j].Model {
					return result[i].Currency < result[j].Currency
				}
				return result[i].Model < result[j].Model
			}
			return result[i].Provider < result[j].Provider
		}
		return result[i].Date < result[j].Date
	})
	return result, nil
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
		price.Currency = normalizeCurrency(price.Currency)
		if price.Currency == "" {
			price.Currency = "USD"
		}
		if !validCurrency(price.Currency) {
			return fmt.Errorf("decode usage prices: invalid currency for model %q", price.Model)
		}
		for _, rate := range []*float64{price.InputCostPer1MTokens, price.OutputCostPer1MTokens, price.CachedInputCostPer1MTokens} {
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
	if record.Usage != nil {
		usage := *record.Usage
		usage.InputTokens = cloneInt64(usage.InputTokens)
		usage.OutputTokens = cloneInt64(usage.OutputTokens)
		usage.CachedInputTokens = cloneInt64(usage.CachedInputTokens)
		record.Usage = &usage
	}
	if record.PriceSnapshot != nil {
		price := clonePrice(*record.PriceSnapshot)
		record.PriceSnapshot = &price
	}
	return record
}

func clonePrice(price Price) Price {
	price.InputCostPer1MTokens = cloneFloat64(price.InputCostPer1MTokens)
	price.OutputCostPer1MTokens = cloneFloat64(price.OutputCostPer1MTokens)
	price.CachedInputCostPer1MTokens = cloneFloat64(price.CachedInputCostPer1MTokens)
	return price
}

func normalizeCurrency(currency string) string { return strings.ToUpper(strings.TrimSpace(currency)) }

func validCurrency(currency string) bool {
	if len(currency) != 3 {
		return false
	}
	for _, char := range currency {
		if char < 'A' || char > 'Z' {
			return false
		}
	}
	return true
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
