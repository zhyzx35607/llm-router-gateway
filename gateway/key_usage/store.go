// Package key_usage stores request records associated with opaque API-key IDs.
package key_usage

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const AnonymousKeyID = "anonymous"

// Request is the completed request data passed to Record. APIKey is hashed
// before the record is kept or written to disk.
type Request struct {
	ID           string
	CreatedAt    time.Time
	APIKey       string `json:"-"`
	Model        string
	Provider     string
	StatusCode   int
	InputTokens  *int64
	OutputTokens *int64
	TotalTokens  *int64
}

// Record is a stored request. It contains the opaque key ID, never the key.
type Record struct {
	ID           string `json:"id"`
	CreatedAt    string `json:"created_at"`
	KeyID        string `json:"key_id"`
	Model        string `json:"model"`
	Provider     string `json:"provider,omitempty"`
	StatusCode   int    `json:"status_code"`
	InputTokens  *int64 `json:"input_tokens,omitempty"`
	OutputTokens *int64 `json:"output_tokens,omitempty"`
	TotalTokens  *int64 `json:"total_tokens,omitempty"`
}

type KeySummary struct {
	KeyID    string `json:"key_id"`
	Requests int    `json:"requests"`
}

type ModelSummary struct {
	Model        string `json:"model"`
	Provider     string `json:"provider,omitempty"`
	Requests     int    `json:"requests"`
	InputTokens  int64  `json:"input_tokens"`
	OutputTokens int64  `json:"output_tokens"`
	TotalTokens  int64  `json:"total_tokens"`
}

type DaySummary struct {
	Date         string `json:"date"`
	Requests     int    `json:"requests"`
	InputTokens  int64  `json:"input_tokens"`
	OutputTokens int64  `json:"output_tokens"`
	TotalTokens  int64  `json:"total_tokens"`
}

type Summary struct {
	Requests     int            `json:"requests"`
	InputTokens  int64          `json:"input_tokens"`
	OutputTokens int64          `json:"output_tokens"`
	TotalTokens  int64          `json:"total_tokens"`
	Models       []ModelSummary `json:"models"`
	Days         []DaySummary   `json:"days"`
}

type Store struct {
	mu      sync.RWMutex
	log     *os.File
	records []Record
}

func NewMemory() *Store {
	return &Store{}
}

// Open loads a persistent append-only JSON-lines request log. An empty path
// creates an in-memory store.
func Open(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return NewMemory(), nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create key usage directory: %w", err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open key usage records: %w", err)
	}
	store := &Store{log: file}
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		var record Record
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			_ = file.Close()
			return nil, fmt.Errorf("decode key usage record: %w", err)
		}
		store.records = append(store.records, cloneRecord(record))
	}
	if err := scanner.Err(); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("read key usage records: %w", err)
	}
	return store, nil
}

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

func (s *Store) Record(request Request) error {
	if strings.TrimSpace(request.ID) == "" || strings.TrimSpace(request.Model) == "" {
		return errors.New("key usage record requires an id and model")
	}
	if request.CreatedAt.IsZero() {
		return errors.New("key usage record requires created_at")
	}
	keyID := keyID(request.APIKey)
	record := Record{
		ID: request.ID, CreatedAt: request.CreatedAt.UTC().Format(time.RFC3339Nano),
		KeyID: keyID, Model: strings.TrimSpace(request.Model), Provider: strings.TrimSpace(request.Provider),
		StatusCode: request.StatusCode, InputTokens: cloneInt(request.InputTokens),
		OutputTokens: cloneInt(request.OutputTokens), TotalTokens: cloneInt(request.TotalTokens),
	}
	data, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("encode key usage record: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.log != nil {
		if _, err := s.log.Write(append(data, '\n')); err != nil {
			return fmt.Errorf("write key usage record: %w", err)
		}
	}
	s.records = append(s.records, record)
	return nil
}

func (s *Store) Keys() []KeySummary {
	s.mu.RLock()
	defer s.mu.RUnlock()
	counts := make(map[string]int)
	for _, record := range s.records {
		counts[record.KeyID]++
	}
	keys := make([]KeySummary, 0, len(counts))
	for id, requests := range counts {
		keys = append(keys, KeySummary{KeyID: id, Requests: requests})
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i].KeyID < keys[j].KeyID })
	return keys
}

// Records returns a snapshot for one-time migration to the unified usage log.
func (s *Store) Records() []Record {
	return s.snapshot()
}

// Summary returns totals and model/day distributions for inclusive UTC dates.
// Empty bounds are unbounded. keyID may be empty to include all keys.
func (s *Store) Summary(from, to, keyID string) (Summary, error) {
	start, err := parseDate(from)
	if err != nil {
		return Summary{}, fmt.Errorf("invalid from date: %w", err)
	}
	end, err := parseDate(to)
	if err != nil {
		return Summary{}, fmt.Errorf("invalid to date: %w", err)
	}
	if !start.IsZero() && !end.IsZero() && start.After(end) {
		return Summary{}, errors.New("from date must not be after to date")
	}
	records := s.snapshot()
	byModel := make(map[string]*ModelSummary)
	byDay := make(map[string]*DaySummary)
	result := Summary{Models: []ModelSummary{}, Days: []DaySummary{}}
	for _, record := range records {
		createdAt, parseErr := time.Parse(time.RFC3339Nano, record.CreatedAt)
		if parseErr != nil || (keyID != "" && record.KeyID != keyID) || !within(createdAt, start, end) {
			continue
		}
		result.Requests++
		addTokens(&result.InputTokens, record.InputTokens)
		addTokens(&result.OutputTokens, record.OutputTokens)
		addTokens(&result.TotalTokens, record.TotalTokens)
		modelKey := record.Provider + "\x00" + record.Model
		model := byModel[modelKey]
		if model == nil {
			model = &ModelSummary{Model: record.Model, Provider: record.Provider}
			byModel[modelKey] = model
		}
		model.Requests++
		addTokens(&model.InputTokens, record.InputTokens)
		addTokens(&model.OutputTokens, record.OutputTokens)
		addTokens(&model.TotalTokens, record.TotalTokens)
		dayKey := createdAt.UTC().Format("2006-01-02")
		day := byDay[dayKey]
		if day == nil {
			day = &DaySummary{Date: dayKey}
			byDay[dayKey] = day
		}
		day.Requests++
		addTokens(&day.InputTokens, record.InputTokens)
		addTokens(&day.OutputTokens, record.OutputTokens)
		addTokens(&day.TotalTokens, record.TotalTokens)
	}
	for _, model := range byModel {
		result.Models = append(result.Models, *model)
	}
	sort.Slice(result.Models, func(i, j int) bool {
		if result.Models[i].Provider == result.Models[j].Provider {
			return result.Models[i].Model < result.Models[j].Model
		}
		return result.Models[i].Provider < result.Models[j].Provider
	})
	for _, day := range byDay {
		result.Days = append(result.Days, *day)
	}
	sort.Slice(result.Days, func(i, j int) bool { return result.Days[i].Date < result.Days[j].Date })
	return result, nil
}

func (s *Store) Detail(keyID, from, to string) ([]Record, error) {
	if strings.TrimSpace(keyID) == "" {
		return nil, errors.New("key id is required")
	}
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
	result := make([]Record, 0)
	for _, record := range s.snapshot() {
		createdAt, parseErr := time.Parse(time.RFC3339Nano, record.CreatedAt)
		if parseErr != nil || record.KeyID != keyID || !within(createdAt, start, end) {
			continue
		}
		result = append(result, cloneRecord(record))
	}
	sort.Slice(result, func(i, j int) bool { return result[i].CreatedAt > result[j].CreatedAt })
	return result, nil
}

func (s *Store) snapshot() []Record {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]Record, len(s.records))
	for i := range s.records {
		result[i] = cloneRecord(s.records[i])
	}
	return result
}

func keyID(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return AnonymousKeyID
	}
	digest := sha256.Sum256([]byte(raw))
	return "key_" + hex.EncodeToString(digest[:])
}

func parseDate(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}
	date, err := time.Parse("2006-01-02", value)
	if err != nil {
		return time.Time{}, err
	}
	return date.UTC(), nil
}

func within(value, start, end time.Time) bool {
	date := time.Date(value.UTC().Year(), value.UTC().Month(), value.UTC().Day(), 0, 0, 0, 0, time.UTC)
	if !start.IsZero() && date.Before(start) {
		return false
	}
	return end.IsZero() || !date.After(end)
}

func addTokens(total *int64, value *int64) {
	if value != nil {
		*total += *value
	}
}

func cloneInt(value *int64) *int64 {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func cloneRecord(record Record) Record {
	record.InputTokens = cloneInt(record.InputTokens)
	record.OutputTokens = cloneInt(record.OutputTokens)
	record.TotalTokens = cloneInt(record.TotalTokens)
	return record
}
