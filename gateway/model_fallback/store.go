// Package modelfallback stores ordered fallback aliases for configured models.
package modelfallback

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Model describes one configured model and its ordered fallback aliases.
type Model struct {
	Alias          string   `json:"alias"`
	Provider       string   `json:"provider"`
	FallbackModels []string `json:"fallback_models"`
}

type fileData struct {
	Models []Model `json:"models"`
}

type Store struct {
	mu     sync.RWMutex
	path   string
	models map[string]Model
}

// Open loads persisted settings over the defaults supplied by the YAML config.
func Open(path string, defaults []Model) (*Store, error) {
	store := newStore(path, defaults)
	if strings.TrimSpace(path) == "" {
		return store, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read model fallbacks: %w", err)
	}
	var file fileData
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("decode model fallbacks: %w", err)
	}
	for _, model := range file.Models {
		id := key(model.Provider, model.Alias)
		if _, exists := store.models[id]; !exists {
			return nil, fmt.Errorf("persisted fallback settings reference unknown model %q/%q", model.Provider, model.Alias)
		}
		store.models[id] = normalize(model)
	}
	return store, nil
}

// NewMemory creates an in-memory store with the same configured models and
// defaults used by Open, without going through filesystem initialization.
func NewMemory(defaults []Model) *Store {
	return newStore("", defaults)
}

func newStore(path string, defaults []Model) *Store {
	store := &Store{path: path, models: make(map[string]Model, len(defaults))}
	for _, model := range defaults {
		model.FallbackModels = append([]string(nil), model.FallbackModels...)
		store.models[key(model.Provider, model.Alias)] = model
	}
	return store
}

func (s *Store) List() []Model {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]Model, 0, len(s.models))
	for _, model := range s.models {
		result = append(result, clone(model))
	}
	sort.Slice(result, func(i, j int) bool {
		if strings.EqualFold(result[i].Provider, result[j].Provider) {
			return strings.ToLower(result[i].Alias) < strings.ToLower(result[j].Alias)
		}
		return strings.ToLower(result[i].Provider) < strings.ToLower(result[j].Provider)
	})
	return result
}

func (s *Store) Get(provider, alias string) (Model, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	model, ok := s.models[key(provider, alias)]
	return clone(model), ok
}

func (s *Store) Set(model Model) error {
	model = normalize(model)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.models[key(model.Provider, model.Alias)]; !exists {
		return fmt.Errorf("unknown model %q/%q", model.Provider, model.Alias)
	}
	updated := make(map[string]Model, len(s.models))
	for id, current := range s.models {
		updated[id] = clone(current)
	}
	updated[key(model.Provider, model.Alias)] = model
	if err := s.persist(updated); err != nil {
		return err
	}
	s.models = updated
	return nil
}

func (s *Store) persist(models map[string]Model) error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("create model fallback directory: %w", err)
	}
	file := fileData{Models: make([]Model, 0, len(models))}
	for _, model := range models {
		file.Models = append(file.Models, clone(model))
	}
	sort.Slice(file.Models, func(i, j int) bool {
		if strings.EqualFold(file.Models[i].Provider, file.Models[j].Provider) {
			return strings.ToLower(file.Models[i].Alias) < strings.ToLower(file.Models[j].Alias)
		}
		return strings.ToLower(file.Models[i].Provider) < strings.ToLower(file.Models[j].Provider)
	})
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return fmt.Errorf("encode model fallbacks: %w", err)
	}
	temporary := s.path + ".tmp"
	if err := os.WriteFile(temporary, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("write model fallbacks: %w", err)
	}
	if err := os.Rename(temporary, s.path); err != nil {
		_ = os.Remove(temporary)
		return fmt.Errorf("save model fallbacks: %w", err)
	}
	return nil
}

func normalize(model Model) Model {
	model.Provider = strings.TrimSpace(model.Provider)
	model.Alias = strings.TrimSpace(model.Alias)
	if model.FallbackModels == nil {
		model.FallbackModels = []string{}
	}
	for i := range model.FallbackModels {
		model.FallbackModels[i] = strings.TrimSpace(model.FallbackModels[i])
	}
	return model
}

func clone(model Model) Model {
	model.FallbackModels = append([]string(nil), model.FallbackModels...)
	if model.FallbackModels == nil {
		model.FallbackModels = []string{}
	}
	return model
}

func key(provider, alias string) string {
	return strings.ToLower(strings.TrimSpace(provider)) + "\x00" + strings.ToLower(strings.TrimSpace(alias))
}
