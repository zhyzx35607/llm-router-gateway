// Package modelaliases stores friendly names that point to configured models.
package modelaliases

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
	"unicode/utf8"
)

var (
	ErrExists   = errors.New("模型别名已存在")
	ErrNotFound = errors.New("未找到该模型别名")
	ErrInvalid  = errors.New("模型别名配置无效")
)

// Alias 将易懂名称映射到现有服务商及其模型配置别名。
type Alias struct {
	Name       string `json:"name"`
	Provider   string `json:"provider"`
	ModelAlias string `json:"model_alias"`
	Enabled    bool   `json:"enabled"`
}

type fileData struct {
	Aliases []Alias `json:"aliases"`
}

// Store 在线程安全的内存存储中维护别名，并可将变更写入 JSON 文件。
type Store struct {
	mu      sync.RWMutex
	path    string
	aliases map[string]Alias
}

// NewMemory 创建不持久化的别名存储。
func NewMemory() *Store {
	return &Store{aliases: make(map[string]Alias)}
}

// Open 从 JSON 文件加载别名。路径为空时使用内存存储。
func Open(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return NewMemory(), nil
	}
	store := &Store{path: path, aliases: make(map[string]Alias)}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取模型别名：%w", err)
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	var file fileData
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("解析模型别名：%w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, errors.New("解析模型别名：文件包含多个 JSON 值")
		}
		return nil, fmt.Errorf("解析模型别名：%w", err)
	}
	for _, alias := range file.Aliases {
		alias, err = normalize(alias)
		if err != nil {
			return nil, fmt.Errorf("已保存的模型别名无效：%w", err)
		}
		key := nameKey(alias.Name)
		if _, exists := store.aliases[key]; exists {
			return nil, fmt.Errorf("模型别名“%s”：%w", alias.Name, ErrExists)
		}
		store.aliases[key] = alias
	}
	return store, nil
}

// List 按名称排序并返回全部别名，包括已停用的别名。
func (s *Store) List() []Alias {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]Alias, 0, len(s.aliases))
	for _, alias := range s.aliases {
		result = append(result, alias)
	}
	sort.Slice(result, func(i, j int) bool {
		return nameKey(result[i].Name) < nameKey(result[j].Name)
	})
	return result
}

// Get 按名称获取别名，不区分英文字母大小写。
func (s *Store) Get(name string) (Alias, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	alias, ok := s.aliases[nameKey(name)]
	return alias, ok
}

// Resolve 查找已启用的别名。停用项视为未找到。
func (s *Store) Resolve(name string) (Alias, bool) {
	alias, ok := s.Get(name)
	return alias, ok && alias.Enabled
}

// Create 新增模型别名。
func (s *Store) Create(alias Alias) error {
	alias, err := normalize(alias)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := nameKey(alias.Name)
	if _, exists := s.aliases[key]; exists {
		return ErrExists
	}
	updated := clone(s.aliases)
	updated[key] = alias
	if err := s.persist(updated); err != nil {
		return err
	}
	s.aliases = updated
	return nil
}

// Update 替换指定名称的别名，支持同时修改名称和模型映射。
func (s *Store) Update(oldName string, alias Alias) error {
	alias, err := normalize(alias)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	oldKey := nameKey(oldName)
	if _, exists := s.aliases[oldKey]; !exists {
		return ErrNotFound
	}
	newKey := nameKey(alias.Name)
	if _, exists := s.aliases[newKey]; exists && newKey != oldKey {
		return ErrExists
	}
	updated := clone(s.aliases)
	delete(updated, oldKey)
	updated[newKey] = alias
	if err := s.persist(updated); err != nil {
		return err
	}
	s.aliases = updated
	return nil
}

// Delete 删除指定名称的别名。
func (s *Store) Delete(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := nameKey(name)
	if _, exists := s.aliases[key]; !exists {
		return ErrNotFound
	}
	updated := clone(s.aliases)
	delete(updated, key)
	if err := s.persist(updated); err != nil {
		return err
	}
	s.aliases = updated
	return nil
}

func normalize(alias Alias) (Alias, error) {
	alias.Name = strings.TrimSpace(alias.Name)
	alias.Provider = strings.TrimSpace(alias.Provider)
	alias.ModelAlias = strings.TrimSpace(alias.ModelAlias)
	if !validText(alias.Name) || utf8.RuneCountInString(alias.Name) > 64 {
		return Alias{}, fmt.Errorf("%w：名称不能为空、最多 64 个字符且不能包含控制字符", ErrInvalid)
	}
	if !validText(alias.Provider) {
		return Alias{}, fmt.Errorf("%w：必须选择服务商", ErrInvalid)
	}
	if !validText(alias.ModelAlias) {
		return Alias{}, fmt.Errorf("%w：必须选择模型", ErrInvalid)
	}
	return alias, nil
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

func nameKey(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

func clone(source map[string]Alias) map[string]Alias {
	updated := make(map[string]Alias, len(source)+1)
	for key, alias := range source {
		updated[key] = alias
	}
	return updated
}

func (s *Store) persist(aliases map[string]Alias) error {
	if s.path == "" {
		return nil
	}
	file := fileData{Aliases: make([]Alias, 0, len(aliases))}
	for _, alias := range aliases {
		file.Aliases = append(file.Aliases, alias)
	}
	sort.Slice(file.Aliases, func(i, j int) bool {
		return nameKey(file.Aliases[i].Name) < nameKey(file.Aliases[j].Name)
	})
	encoded, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return fmt.Errorf("编码模型别名：%w", err)
	}
	directory := filepath.Dir(s.path)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return fmt.Errorf("创建模型别名目录：%w", err)
	}
	temporary, err := os.CreateTemp(directory, ".model-aliases-*.tmp")
	if err != nil {
		return fmt.Errorf("创建模型别名文件：%w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0600); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("设置模型别名文件权限：%w", err)
	}
	if _, err := temporary.Write(encoded); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("写入模型别名：%w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("关闭模型别名文件：%w", err)
	}
	if err := os.Rename(temporaryPath, s.path); err != nil {
		return fmt.Errorf("替换模型别名文件：%w", err)
	}
	return nil
}
