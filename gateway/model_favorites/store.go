// Package model_favorites stores the configured models saved by dashboard users.
package model_favorites

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

type fileData struct {
	Models []string `json:"models"`
}

// Store keeps favorite model IDs in memory and optionally persists changes.
type Store struct {
	mu     sync.RWMutex
	path   string
	models map[string]struct{}
}

// NewMemory creates a store that does not persist changes.
func NewMemory() *Store {
	return &Store{models: make(map[string]struct{})}
}

// Open loads a JSON-backed store. An empty path creates an in-memory store.
func Open(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return NewMemory(), nil
	}
	store := &Store{path: path, models: make(map[string]struct{})}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取常用模型：%w", err)
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	var file fileData
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("解析常用模型：%w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, errors.New("解析常用模型：文件包含多个 JSON 值")
		}
		return nil, fmt.Errorf("解析常用模型：%w", err)
	}
	for _, model := range file.Models {
		model = strings.TrimSpace(model)
		if model == "" {
			return nil, errors.New("解析常用模型：模型 ID 不能为空")
		}
		if _, exists := store.models[model]; exists {
			return nil, fmt.Errorf("解析常用模型：模型 ID %q 重复", model)
		}
		store.models[model] = struct{}{}
	}
	return store, nil
}

// List returns a sorted snapshot of saved model IDs.
func (s *Store) List() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]string, 0, len(s.models))
	for model := range s.models {
		result = append(result, model)
	}
	sort.Strings(result)
	return result
}

// Replace atomically replaces the saved models, persisting before publishing.
func (s *Store) Replace(models []string) error {
	updated := make(map[string]struct{}, len(models))
	for _, model := range models {
		model = strings.TrimSpace(model)
		if model == "" {
			return errors.New("常用模型 ID 不能为空")
		}
		if _, exists := updated[model]; exists {
			return fmt.Errorf("常用模型 ID %q 重复", model)
		}
		updated[model] = struct{}{}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.persist(updated); err != nil {
		return err
	}
	s.models = updated
	return nil
}

func (s *Store) persist(models map[string]struct{}) error {
	if s.path == "" {
		return nil
	}
	file := fileData{Models: make([]string, 0, len(models))}
	for model := range models {
		file.Models = append(file.Models, model)
	}
	sort.Strings(file.Models)
	encoded, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return fmt.Errorf("编码常用模型：%w", err)
	}
	directory := filepath.Dir(s.path)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return fmt.Errorf("创建常用模型目录：%w", err)
	}
	temporary, err := os.CreateTemp(directory, ".model-favorites-*.tmp")
	if err != nil {
		return fmt.Errorf("创建常用模型文件：%w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0600); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("设置常用模型文件权限：%w", err)
	}
	if _, err := temporary.Write(encoded); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("写入常用模型：%w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("关闭常用模型文件：%w", err)
	}
	if err := os.Rename(temporaryPath, s.path); err != nil {
		return fmt.Errorf("保存常用模型：%w", err)
	}
	return nil
}
