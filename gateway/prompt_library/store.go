// Package prompt_library stores reusable system and user prompt pairs.
package prompt_library

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	ErrNotFound = errors.New("提示词模板不存在")
	ErrInvalid  = errors.New("提示词模板无效")
)

var variablePattern = regexp.MustCompile(`\{\{\s*([\p{L}_][\p{L}\p{N}_]*)\s*\}\}`)

// Template is a saved pair of prompts. Variables is derived from both prompts.
type Template struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	SystemPrompt string   `json:"system_prompt"`
	UserPrompt   string   `json:"user_prompt"`
	Variables    []string `json:"variables"`
	CreatedAt    string   `json:"created_at"`
	UpdatedAt    string   `json:"updated_at"`
}

type fileData struct {
	Templates []Template `json:"templates"`
}

// Store keeps templates in memory and persists each change when path is set.
type Store struct {
	mu        sync.RWMutex
	path      string
	templates map[string]Template
}

func NewMemory() *Store { return &Store{templates: make(map[string]Template)} }

// Open loads a JSON-backed store. An empty path creates an in-memory store.
func Open(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return NewMemory(), nil
	}
	store := &Store{path: path, templates: make(map[string]Template)}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取提示词模板: %w", err)
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	var file fileData
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("解析提示词模板: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, errors.New("解析提示词模板: 文件包含多个 JSON 对象")
		}
		return nil, fmt.Errorf("解析提示词模板: %w", err)
	}
	for _, template := range file.Templates {
		if template.ID == "" {
			return nil, errors.New("已保存提示词模板缺少 ID")
		}
		if _, exists := store.templates[template.ID]; exists {
			return nil, fmt.Errorf("已保存提示词模板 ID 重复: %q", template.ID)
		}
		template, err = normalize(template)
		if err != nil {
			return nil, fmt.Errorf("已保存提示词模板无效: %w", err)
		}
		if template.CreatedAt == "" {
			template.CreatedAt = time.Now().UTC().Format(time.RFC3339Nano)
		}
		if template.UpdatedAt == "" {
			template.UpdatedAt = template.CreatedAt
		}
		store.templates[template.ID] = clone(template)
	}
	return store, nil
}

func (s *Store) List() []Template {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]Template, 0, len(s.templates))
	for _, template := range s.templates {
		result = append(result, clone(template))
	}
	sort.Slice(result, func(i, j int) bool {
		if strings.EqualFold(result[i].Name, result[j].Name) {
			return result[i].ID < result[j].ID
		}
		return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
	})
	return result
}

func (s *Store) Get(id string) (Template, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	template, exists := s.templates[id]
	return clone(template), exists
}

func (s *Store) Create(template Template) (Template, error) {
	template, err := normalize(template)
	if err != nil {
		return Template{}, err
	}
	id, err := newID()
	if err != nil {
		return Template{}, fmt.Errorf("创建提示词模板 ID: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	template.ID, template.CreatedAt, template.UpdatedAt = id, now, now
	s.mu.Lock()
	defer s.mu.Unlock()
	updated := cloneMap(s.templates)
	updated[id] = template
	if err := s.persist(updated); err != nil {
		return Template{}, err
	}
	s.templates = updated
	return clone(template), nil
}

func (s *Store) Update(id string, template Template) (Template, error) {
	template, err := normalize(template)
	if err != nil {
		return Template{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	current, exists := s.templates[id]
	if !exists {
		return Template{}, ErrNotFound
	}
	template.ID = id
	template.CreatedAt = current.CreatedAt
	template.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	updated := cloneMap(s.templates)
	updated[id] = template
	if err := s.persist(updated); err != nil {
		return Template{}, err
	}
	s.templates = updated
	return clone(template), nil
}

func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.templates[id]; !exists {
		return ErrNotFound
	}
	updated := cloneMap(s.templates)
	delete(updated, id)
	if err := s.persist(updated); err != nil {
		return err
	}
	s.templates = updated
	return nil
}

// Fields returns unique variables in first-occurrence order across both prompts.
func Fields(systemPrompt, userPrompt string) []string {
	seen := make(map[string]bool)
	fields := make([]string, 0)
	for _, prompt := range []string{systemPrompt, userPrompt} {
		for _, match := range variablePattern.FindAllStringSubmatch(prompt, -1) {
			if !seen[match[1]] {
				seen[match[1]] = true
				fields = append(fields, match[1])
			}
		}
	}
	return fields
}

// Render replaces variables in both prompts and reports the first missing value.
func Render(systemPrompt, userPrompt string, values map[string]string) (string, string, error) {
	for _, field := range Fields(systemPrompt, userPrompt) {
		if _, exists := values[field]; !exists {
			return "", "", fmt.Errorf("变量 %q 尚未填写", field)
		}
	}
	render := func(prompt string) string {
		return variablePattern.ReplaceAllStringFunc(prompt, func(match string) string {
			return values[variablePattern.FindStringSubmatch(match)[1]]
		})
	}
	return render(systemPrompt), render(userPrompt), nil
}

func normalize(template Template) (Template, error) {
	template.Name = strings.TrimSpace(template.Name)
	template.Description = strings.TrimSpace(template.Description)
	if template.Name == "" || len([]rune(template.Name)) > 120 || hasControl(template.Name) {
		return Template{}, fmt.Errorf("%w: 名称不能为空且不能超过 120 个字符", ErrInvalid)
	}
	if len([]rune(template.Description)) > 500 || hasControl(template.Description) {
		return Template{}, fmt.Errorf("%w: 用途说明不能超过 500 个字符", ErrInvalid)
	}
	if len(template.SystemPrompt) > 200000 || len(template.UserPrompt) > 200000 || (strings.TrimSpace(template.SystemPrompt) == "" && strings.TrimSpace(template.UserPrompt) == "") || hasControlExceptWhitespace(template.SystemPrompt) || hasControlExceptWhitespace(template.UserPrompt) {
		return Template{}, fmt.Errorf("%w: 系统提示词和用户提示词至少填写一项，且各自不能超过 200,000 字节", ErrInvalid)
	}
	template.Variables = Fields(template.SystemPrompt, template.UserPrompt)
	return template, nil
}

func hasControl(value string) bool {
	for _, character := range value {
		if character < 0x20 || character == 0x7f {
			return true
		}
	}
	return false
}

func hasControlExceptWhitespace(value string) bool {
	for _, character := range value {
		if (character < 0x20 && character != '\n' && character != '\r' && character != '\t') || character == 0x7f {
			return true
		}
	}
	return false
}

func newID() (string, error) {
	data := make([]byte, 16)
	if _, err := rand.Read(data); err != nil {
		return "", err
	}
	return hex.EncodeToString(data), nil
}

func clone(template Template) Template {
	template.Variables = append([]string(nil), template.Variables...)
	return template
}

func cloneMap(source map[string]Template) map[string]Template {
	updated := make(map[string]Template, len(source)+1)
	for id, template := range source {
		updated[id] = clone(template)
	}
	return updated
}

func (s *Store) persist(templates map[string]Template) error {
	if s.path == "" {
		return nil
	}
	file := fileData{Templates: make([]Template, 0, len(templates))}
	for _, template := range templates {
		file.Templates = append(file.Templates, template)
	}
	sort.Slice(file.Templates, func(i, j int) bool {
		if strings.EqualFold(file.Templates[i].Name, file.Templates[j].Name) {
			return file.Templates[i].ID < file.Templates[j].ID
		}
		return strings.ToLower(file.Templates[i].Name) < strings.ToLower(file.Templates[j].Name)
	})
	encoded, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return fmt.Errorf("编码提示词模板: %w", err)
	}
	directory := filepath.Dir(s.path)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return fmt.Errorf("创建提示词模板目录: %w", err)
	}
	temporary, err := os.CreateTemp(directory, ".prompt-library-*.tmp")
	if err != nil {
		return fmt.Errorf("创建提示词模板文件: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0600); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("设置提示词模板文件权限: %w", err)
	}
	if _, err := temporary.Write(encoded); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("写入提示词模板: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("关闭提示词模板文件: %w", err)
	}
	if err := os.Rename(temporaryPath, s.path); err != nil {
		return fmt.Errorf("替换提示词模板文件: %w", err)
	}
	return nil
}
