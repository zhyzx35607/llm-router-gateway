// Package routingpresets stores named model routing choices.
package routingpresets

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
	ErrExists   = errors.New("路由方案名称已存在")
	ErrNotFound = errors.New("未找到该路由方案")
	ErrInvalid  = errors.New("路由方案配置无效")
)

var validName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

// Preset selects a configured model and optional routing hints.
type Preset struct {
	Name          string   `json:"name"`
	Model         string   `json:"model"`
	Provider      string   `json:"provider,omitempty"`
	RouterProfile string   `json:"router_profile,omitempty"`
	Temperature   *float64 `json:"temperature,omitempty"`
	MaxTokens     *int     `json:"max_tokens,omitempty"`
}

type fileData struct {
	Presets []Preset `json:"presets"`
	Active  string   `json:"active,omitempty"`
}

// Store keeps presets in memory and optionally persists each change to path.
type Store struct {
	mu      sync.RWMutex
	path    string
	presets map[string]Preset
	active  string
}

// NewMemory creates an in-memory store.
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
		return nil, fmt.Errorf("读取路由方案: %w", err)
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	var file fileData
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("解析路由方案: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, errors.New("解析路由方案: 存在多个 JSON 值")
		}
		return nil, fmt.Errorf("解析路由方案: %w", err)
	}
	for _, preset := range file.Presets {
		preset, err = normalize(preset)
		if err != nil {
			return nil, fmt.Errorf("持久化路由方案无效: %w", err)
		}
		key := nameKey(preset.Name)
		if _, exists := store.presets[key]; exists {
			return nil, fmt.Errorf("持久化路由方案 %q: %w", preset.Name, ErrExists)
		}
		store.presets[key] = preset
	}
	if strings.TrimSpace(file.Active) != "" {
		preset, exists := store.presets[nameKey(file.Active)]
		if !exists {
			return nil, fmt.Errorf("持久化活动路由方案 %q: %w", file.Active, ErrNotFound)
		}
		store.active = preset.Name
	}
	return store, nil
}

// List returns a name-sorted snapshot of all presets.
func (s *Store) List() []Preset {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]Preset, 0, len(s.presets))
	for _, preset := range s.presets {
		result = append(result, copyPreset(preset))
	}
	sort.Slice(result, func(i, j int) bool {
		return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
	})
	return result
}

// Get returns a preset by name, matching names without regard to case.
func (s *Store) Get(name string) (Preset, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	preset, ok := s.presets[nameKey(name)]
	return copyPreset(preset), ok
}

// Active returns the selected preset, if one is selected.
func (s *Store) Active() (Preset, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.active == "" {
		return Preset{}, false
	}
	preset, ok := s.presets[nameKey(s.active)]
	return copyPreset(preset), ok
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
	if err := s.persist(updated, s.active); err != nil {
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
	active := s.active
	if nameKey(active) == oldKey {
		active = preset.Name
	}
	if err := s.persist(updated, active); err != nil {
		return err
	}
	s.presets = updated
	s.active = active
	return nil
}

// Delete removes a preset and clears it if it was active.
func (s *Store) Delete(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := nameKey(name)
	if _, exists := s.presets[key]; !exists {
		return ErrNotFound
	}
	updated := clone(s.presets)
	delete(updated, key)
	active := s.active
	if nameKey(active) == key {
		active = ""
	}
	if err := s.persist(updated, active); err != nil {
		return err
	}
	s.presets = updated
	s.active = active
	return nil
}

// SetActive selects a preset for dashboard clients and persists the selection.
func (s *Store) SetActive(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	preset, exists := s.presets[nameKey(name)]
	if !exists {
		return ErrNotFound
	}
	if err := s.persist(s.presets, preset.Name); err != nil {
		return err
	}
	s.active = preset.Name
	return nil
}

func normalize(preset Preset) (Preset, error) {
	preset = copyPreset(preset)
	preset.Name = strings.TrimSpace(preset.Name)
	preset.Model = strings.TrimSpace(preset.Model)
	preset.Provider = strings.TrimSpace(preset.Provider)
	preset.RouterProfile = strings.TrimSpace(preset.RouterProfile)
	if !validName.MatchString(preset.Name) {
		return Preset{}, fmt.Errorf("%w: 名称须以字母或数字开头，最多 64 位，只能包含字母、数字、连字符和下划线", ErrInvalid)
	}
	if !validText(preset.Model) {
		return Preset{}, fmt.Errorf("%w: 必须选择模型", ErrInvalid)
	}
	if preset.Temperature != nil && (math.IsNaN(*preset.Temperature) || math.IsInf(*preset.Temperature, 0) || *preset.Temperature < 0 || *preset.Temperature > 2) {
		return Preset{}, fmt.Errorf("%w: 温度须介于 0 和 2 之间", ErrInvalid)
	}
	if preset.MaxTokens != nil && *preset.MaxTokens < 0 {
		return Preset{}, fmt.Errorf("%w: 最大输出长度不能小于 0", ErrInvalid)
	}
	if !validOptionalText(preset.Provider) || !validOptionalText(preset.RouterProfile) {
		return Preset{}, fmt.Errorf("%w: 服务商和路由配置不能包含控制字符", ErrInvalid)
	}
	return preset, nil
}

func validText(value string) bool {
	return value != "" && validOptionalText(value)
}

func validOptionalText(value string) bool {
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func nameKey(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

func clone(source map[string]Preset) map[string]Preset {
	updated := make(map[string]Preset, len(source)+1)
	for key, preset := range source {
		updated[key] = copyPreset(preset)
	}
	return updated
}

func copyPreset(preset Preset) Preset {
	if preset.Temperature != nil {
		value := *preset.Temperature
		preset.Temperature = &value
	}
	if preset.MaxTokens != nil {
		value := *preset.MaxTokens
		preset.MaxTokens = &value
	}
	return preset
}

func (s *Store) persist(presets map[string]Preset, active string) error {
	if s.path == "" {
		return nil
	}
	data := fileData{Presets: make([]Preset, 0, len(presets)), Active: active}
	for _, preset := range presets {
		data.Presets = append(data.Presets, preset)
	}
	sort.Slice(data.Presets, func(i, j int) bool {
		return strings.ToLower(data.Presets[i].Name) < strings.ToLower(data.Presets[j].Name)
	})
	encoded, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return fmt.Errorf("编码路由方案: %w", err)
	}
	directory := filepath.Dir(s.path)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return fmt.Errorf("创建路由方案目录: %w", err)
	}
	temporary, err := os.CreateTemp(directory, ".routing-presets-*.tmp")
	if err != nil {
		return fmt.Errorf("创建路由方案文件: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0600); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("保护路由方案文件: %w", err)
	}
	if _, err := temporary.Write(encoded); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("写入路由方案文件: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("关闭路由方案文件: %w", err)
	}
	if err := os.Rename(temporaryPath, s.path); err != nil {
		return fmt.Errorf("替换路由方案文件: %w", err)
	}
	return nil
}
