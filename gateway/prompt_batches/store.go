package prompt_batches

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

var ErrNotFound = errors.New("prompt batch not found")

const (
	StatusPending   = "pending"
	StatusRunning   = "running"
	StatusSucceeded = "succeeded"
	StatusFailed    = "failed"
)

type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type Row struct {
	RowNumber        int      `json:"row_number"`
	ID               string   `json:"id"`
	Values           []string `json:"values"`
	Prompt           string   `json:"prompt"`
	Status           string   `json:"status"`
	Response         string   `json:"response,omitempty"`
	Error            string   `json:"error,omitempty"`
	ElapsedMS        int64    `json:"elapsed_ms"`
	Usage            *Usage   `json:"usage,omitempty"`
	EstimatedCostUSD *float64 `json:"estimated_cost_usd,omitempty"`
}

type Batch struct {
	ID           string   `json:"id"`
	Name         string   `json:"name,omitempty"`
	Model        string   `json:"model"`
	PromptColumn string   `json:"prompt_column"`
	IDColumn     string   `json:"id_column,omitempty"`
	Headers      []string `json:"headers"`
	Rows         []Row    `json:"rows"`
	CreatedAt    string   `json:"created_at"`
	UpdatedAt    string   `json:"updated_at"`
}

type fileData struct {
	Batches []Batch `json:"batches"`
}

// Store keeps saved batches in memory and optionally persists each change.
type Store struct {
	mu      sync.RWMutex
	path    string
	batches map[string]Batch
}

func NewMemory() *Store { return &Store{batches: make(map[string]Batch)} }

// Open loads a JSON-backed store. An empty path creates an in-memory store.
func Open(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return NewMemory(), nil
	}
	store := &Store{path: path, batches: make(map[string]Batch)}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read prompt batches: %w", err)
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	var file fileData
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("decode prompt batches: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, errors.New("decode prompt batches: multiple JSON values")
		}
		return nil, fmt.Errorf("decode prompt batches: %w", err)
	}
	for _, batch := range file.Batches {
		if batch.ID == "" || batch.Model == "" || len(batch.Headers) == 0 || len(batch.Rows) == 0 {
			return nil, errors.New("decode prompt batches: saved batch is missing required fields")
		}
		if _, exists := store.batches[batch.ID]; exists {
			return nil, fmt.Errorf("decode prompt batches: duplicate batch id %q", batch.ID)
		}
		store.batches[batch.ID] = cloneBatch(batch)
	}
	return store, nil
}

func (s *Store) List() []Batch {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]Batch, 0, len(s.batches))
	for _, batch := range s.batches {
		result = append(result, cloneBatch(batch))
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].UpdatedAt == result[j].UpdatedAt {
			return result[i].ID < result[j].ID
		}
		return result[i].UpdatedAt > result[j].UpdatedAt
	})
	return result
}

func (s *Store) Get(id string) (Batch, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	batch, exists := s.batches[id]
	return cloneBatch(batch), exists
}

// Create saves a new batch and assigns its ID and timestamps.
func (s *Store) Create(batch Batch) (Batch, error) {
	if strings.TrimSpace(batch.Model) == "" || len(batch.Headers) == 0 || len(batch.Rows) == 0 {
		return Batch{}, errors.New("prompt batch requires a model, headers, and at least one row")
	}
	id, err := newID()
	if err != nil {
		return Batch{}, fmt.Errorf("create prompt batch id: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	batch.ID, batch.CreatedAt, batch.UpdatedAt = id, now, now
	for i := range batch.Rows {
		row := &batch.Rows[i]
		if len(row.Values) != len(batch.Headers) {
			return Batch{}, fmt.Errorf("prompt batch row %d has %d values; expected %d", i+1, len(row.Values), len(batch.Headers))
		}
		if row.RowNumber == 0 {
			row.RowNumber = i + 2
		}
		if row.ID == "" {
			row.ID = fmt.Sprintf("%d", row.RowNumber)
		}
		if row.Status == "" {
			row.Status = StatusPending
		}
	}
	batch = cloneBatch(batch)
	s.mu.Lock()
	defer s.mu.Unlock()
	updated := cloneMap(s.batches)
	updated[batch.ID] = batch
	if err := s.persist(updated); err != nil {
		return Batch{}, err
	}
	s.batches = updated
	return cloneBatch(batch), nil
}

// Update applies a change to a private copy and persists it atomically.
func (s *Store) Update(id string, change func(*Batch) error) (Batch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, exists := s.batches[id]
	if !exists {
		return Batch{}, ErrNotFound
	}
	batch := cloneBatch(current)
	if err := change(&batch); err != nil {
		return Batch{}, err
	}
	batch.ID = id
	batch.CreatedAt = current.CreatedAt
	batch.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	if len(batch.Rows) == 0 {
		return Batch{}, errors.New("prompt batch cannot be empty")
	}
	for i, row := range batch.Rows {
		if len(row.Values) != len(batch.Headers) {
			return Batch{}, fmt.Errorf("prompt batch row %d has %d values; expected %d", i+1, len(row.Values), len(batch.Headers))
		}
	}
	updated := cloneMap(s.batches)
	updated[id] = cloneBatch(batch)
	if err := s.persist(updated); err != nil {
		return Batch{}, err
	}
	s.batches = updated
	return cloneBatch(batch), nil
}

func newID() (string, error) {
	data := make([]byte, 16)
	if _, err := rand.Read(data); err != nil {
		return "", err
	}
	return hex.EncodeToString(data), nil
}

func cloneBatch(batch Batch) Batch {
	batch.Headers = append([]string(nil), batch.Headers...)
	batch.Rows = append([]Row(nil), batch.Rows...)
	for i := range batch.Rows {
		batch.Rows[i].Values = append([]string(nil), batch.Rows[i].Values...)
		if batch.Rows[i].Usage != nil {
			usage := *batch.Rows[i].Usage
			batch.Rows[i].Usage = &usage
		}
		if batch.Rows[i].EstimatedCostUSD != nil {
			cost := *batch.Rows[i].EstimatedCostUSD
			batch.Rows[i].EstimatedCostUSD = &cost
		}
	}
	return batch
}

func cloneMap(source map[string]Batch) map[string]Batch {
	result := make(map[string]Batch, len(source)+1)
	for id, batch := range source {
		result[id] = cloneBatch(batch)
	}
	return result
}

func (s *Store) persist(batches map[string]Batch) error {
	if s.path == "" {
		return nil
	}
	file := fileData{Batches: make([]Batch, 0, len(batches))}
	for _, batch := range batches {
		file.Batches = append(file.Batches, batch)
	}
	sort.Slice(file.Batches, func(i, j int) bool { return file.Batches[i].ID < file.Batches[j].ID })
	encoded, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return fmt.Errorf("encode prompt batches: %w", err)
	}
	directory := filepath.Dir(s.path)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return fmt.Errorf("create prompt batch directory: %w", err)
	}
	temporary, err := os.CreateTemp(directory, ".prompt-batches-*.tmp")
	if err != nil {
		return fmt.Errorf("create prompt batch file: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0600); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("secure prompt batch file: %w", err)
	}
	if _, err := temporary.Write(encoded); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("write prompt batches: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close prompt batch file: %w", err)
	}
	if err := os.Rename(temporaryPath, s.path); err != nil {
		return fmt.Errorf("replace prompt batch file: %w", err)
	}
	return nil
}
