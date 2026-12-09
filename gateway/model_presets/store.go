// Package modelpresets stores named provider/model choices with generation defaults.
package modelpresets

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
)

var (
	ErrExists   = errors.New("预设名称已存在")
	ErrNotFound = errors.New("未找到该预设")
	ErrInvalid  = errors.New("预设配置无效")
)

var validName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

// Preset names a configured provider/model alias and its generation defaults.
type Preset struct {
	Name            string  `json:"name"`
	Provider        string  `json:"provider"`
	ModelAlias      string  `json:"model_alias"`
	Temperature     float64 `json:"temperature"`
	MaxOutputTokens int     `json:"max_output_tokens"`
	SystemPrompt    string  `json:"system_prompt,omitempty"`
}

type fileData struct {
	Presets []Preset `json:"presets"`
}

// Store keeps presets in memory and optionally persists each change to path.
type Store struct {
	mu      sync.RWMutex
	path    string
	presets map[string]Preset
}

// NewMemory creates an in-memory store, useful when persistence is not needed.
func NewMemory() *Store {
	return &Store{presets: make(map[string]Preset)}
}

// Open loads a JSON-backed store. An empty path creates an in-memory store.
func Open(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return NewMemory(), nil
	}
	store := &Store{path: path, presets: make(map[string]Preset)}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read model presets: %w", err)
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	var file fileData
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("decode model presets: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, errors.New("decode model presets: multiple JSON values")
		}
		return nil, fmt.Errorf("decode model presets: %w", err)
	}
	for _, preset := range file.Presets {
		preset, err = normalize(preset)
		if err != nil {
			return nil, fmt.Errorf("invalid persisted model preset: %w", err)
		}
		key := nameKey(preset.Name)
		if _, exists := store.presets[key]; exists {
			return nil, fmt.Errorf("invalid persisted model preset %q: %w", preset.Name, ErrExists)
		}
		store.presets[key] = preset
	}
	return store, nil
}

// List returns a name-sorted snapshot of all presets.
func (s *Store) List() []Preset {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]Preset, 0, len(s.presets))
	for _, preset := range s.presets {
		result = append(result, preset)
	}
	sort.Slice(result, func(i, j int) bool { return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name) })
	return result
}

// Get returns a preset by name, matching names without regard to case.
func (s *Store) Get(name string) (Preset, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	preset, ok := s.presets[nameKey(name)]
	return preset, ok
}

// Create adds a new preset.
func (s *Store) Create(preset Preset) error {
	preset, err := normalize(preset)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := nameKey(preset.Name)
	if _, exists := s.presets[key]; exists {
		return ErrExists
	}
	updated := clone(s.presets)
	updated[key] = preset
	if err := s.persist(updated); err != nil {
		return err
	}
	s.presets = updated
	return nil
}

// Update replaces the preset named oldName. The new preset may rename it.
func (s *Store) Update(oldName string, preset Preset) error {
	preset, err := normalize(preset)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	oldKey := nameKey(oldName)
	if _, exists := s.presets[oldKey]; !exists {
		return ErrNotFound
	}
	newKey := nameKey(preset.Name)
	if _, exists := s.presets[newKey]; exists && newKey != oldKey {
		return ErrExists
	}
	updated := clone(s.presets)
	delete(updated, oldKey)
	updated[newKey] = preset
	if err := s.persist(updated); err != nil {
		return err
	}
	s.presets = updated
	return nil
}

// Duplicate copies an existing preset under newName.
func (s *Store) Duplicate(name, newName string) error {
	preset, ok := s.Get(name)
	if !ok {
		return ErrNotFound
	}
	preset.Name = newName
	return s.Create(preset)
}

// Delete removes a preset.
func (s *Store) Delete(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := nameKey(name)
	if _, exists := s.presets[key]; !exists {
		return ErrNotFound
	}
	updated := clone(s.presets)
	delete(updated, key)
	if err := s.persist(updated); err != nil {
		return err
	}
	s.presets = updated
	return nil
}

// Import adds presets in one persisted change. Names that already exist, or
// appear more than once in the import, reject the whole batch.
func (s *Store) Import(presets []Preset) ([]Preset, error) {
	if len(presets) == 0 {
		return nil, fmt.Errorf("%w：导入文件至少需要包含一个预设", ErrInvalid)
	}
	normalized := make([]Preset, len(presets))
	keys := make(map[string]struct{}, len(presets))
	for i, preset := range presets {
		value, err := normalize(preset)
		if err != nil {
			return nil, fmt.Errorf("第 %d 个预设：%w", i+1, err)
		}
		key := nameKey(value.Name)
		if _, exists := keys[key]; exists {
			return nil, fmt.Errorf("预设“%s”：%w", value.Name, ErrExists)
		}
		keys[key] = struct{}{}
		normalized[i] = value
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	updated := clone(s.presets)
	for _, preset := range normalized {
		key := nameKey(preset.Name)
		if _, exists := updated[key]; exists {
			return nil, fmt.Errorf("预设“%s”：%w", preset.Name, ErrExists)
		}
		updated[key] = preset
	}
	if err := s.persist(updated); err != nil {
		return nil, err
	}
	s.presets = updated
	return append([]Preset(nil), normalized...), nil
}

// ApplyDefaults adds preset generation settings only when the request omitted
// them, and prepends the preset system prompt to the chat messages. An explicit
// max_tokens or max_completion_tokens takes precedence.
func ApplyDefaults(input map[string]json.RawMessage, preset Preset) error {
	preset, err := normalize(preset)
	if err != nil {
		return err
	}
	if input == nil {
		return errors.New("request body is missing")
	}
	if _, exists := input["temperature"]; !exists {
		input["temperature"], _ = json.Marshal(preset.Temperature)
	}
	if _, maxTokens := input["max_tokens"]; !maxTokens {
		if _, maxCompletionTokens := input["max_completion_tokens"]; !maxCompletionTokens {
			input["max_tokens"], _ = json.Marshal(preset.MaxOutputTokens)
		}
	}
	if preset.SystemPrompt != "" {
		var messages []json.RawMessage
		if raw, exists := input["messages"]; exists {
			if err := json.Unmarshal(raw, &messages); err != nil {
				return fmt.Errorf("request messages must be an array: %w", err)
			}
		}
		prompt, _ := json.Marshal(map[string]string{"role": "system", "content": preset.SystemPrompt})
		messages = append([]json.RawMessage{prompt}, messages...)
		input["messages"], _ = json.Marshal(messages)
	}
	return nil
}

func normalize(preset Preset) (Preset, error) {
	preset.Name = strings.TrimSpace(preset.Name)
	preset.Provider = strings.TrimSpace(preset.Provider)
	preset.ModelAlias = strings.TrimSpace(preset.ModelAlias)
	if !validPrompt(preset.SystemPrompt) {
		return Preset{}, fmt.Errorf("%w：系统提示词中包含无效控制字符", ErrInvalid)
	}
	if !validName.MatchString(preset.Name) {
		return Preset{}, fmt.Errorf("%w：名称须以字母或数字开头，最多 64 位，只能包含字母、数字、连字符和下划线", ErrInvalid)
	}
	if !validText(preset.Provider) {
		return Preset{}, fmt.Errorf("%w：必须选择服务商", ErrInvalid)
	}
	if !validText(preset.ModelAlias) {
		return Preset{}, fmt.Errorf("%w：必须选择模型", ErrInvalid)
	}
	if math.IsNaN(preset.Temperature) || math.IsInf(preset.Temperature, 0) || preset.Temperature < 0 || preset.Temperature > 2 {
		return Preset{}, fmt.Errorf("%w：温度须介于 0 和 2 之间", ErrInvalid)
	}
	if preset.MaxOutputTokens < 1 {
		return Preset{}, fmt.Errorf("%w：最大输出长度须为正整数", ErrInvalid)
	}
	return preset, nil
}

func validText(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func validPrompt(value string) bool {
	for _, r := range value {
		if (r < 0x20 && r != '\n' && r != '\r' && r != '\t') || r == 0x7f {
			return false
		}
	}
	return true
}

func nameKey(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

func clone(source map[string]Preset) map[string]Preset {
	updated := make(map[string]Preset, len(source)+1)
	for key, preset := range source {
		updated[key] = preset
	}
	return updated
}

func (s *Store) persist(presets map[string]Preset) error {
	if s.path == "" {
		return nil
	}
	data := fileData{Presets: make([]Preset, 0, len(presets))}
	for _, preset := range presets {
		data.Presets = append(data.Presets, preset)
	}
	sort.Slice(data.Presets, func(i, j int) bool {
		return strings.ToLower(data.Presets[i].Name) < strings.ToLower(data.Presets[j].Name)
	})
	encoded, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return fmt.Errorf("encode model presets: %w", err)
	}
	directory := filepath.Dir(s.path)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return fmt.Errorf("create model preset directory: %w", err)
	}
	temporary, err := os.CreateTemp(directory, ".model-presets-*.tmp")
	if err != nil {
		return fmt.Errorf("create model preset file: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0600); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("secure model preset file: %w", err)
	}
	if _, err := temporary.Write(encoded); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("write model preset file: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close model preset file: %w", err)
	}
	if err := os.Rename(temporaryPath, s.path); err != nil {
		return fmt.Errorf("replace model preset file: %w", err)
	}
	return nil
}
