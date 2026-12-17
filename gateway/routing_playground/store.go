// Package routing_playground stores ordered request-routing rules.
package routing_playground

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"
)

var (
	ErrNotFound = errors.New("未找到该路由规则")
	ErrInvalid  = errors.New("路由规则配置无效")
)

// Criteria contains the optional conditions a request must satisfy. A rule
// with multiple conditions requires all of them to match.
type Criteria struct {
	Model      string `json:"model,omitempty"`
	Task       string `json:"task,omitempty"`
	ContextMin *int   `json:"context_min,omitempty"`
	ContextMax *int   `json:"context_max,omitempty"`
}

// Rule routes matching requests to a configured model alias.
type Rule struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Enabled bool     `json:"enabled"`
	Match   Criteria `json:"match"`
	Model   string   `json:"model"`
}

// Input describes the request attributes used during rule selection.
type Input struct {
	Model         string
	Task          string
	ContextLength int
}

// Result identifies the first enabled rule that matched a request.
type Result struct {
	RuleID   string   `json:"rule_id"`
	RuleName string   `json:"rule_name"`
	Model    string   `json:"model"`
	Match    Criteria `json:"match"`
}

type fileData struct {
	Rules []Rule `json:"rules"`
}

// Store keeps rules in priority order and optionally persists changes to JSON.
type Store struct {
	mu     sync.RWMutex
	path   string
	rules  []Rule
	nextID uint64
}

// NewMemory creates a rule store that is not persisted to disk.
func NewMemory() *Store { return &Store{} }

// Open loads rules from a JSON file. An empty path creates an in-memory store.
func Open(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return NewMemory(), nil
	}
	store := &Store{path: path}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取路由规则：%w", err)
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	var file fileData
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("解析路由规则：%w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, errors.New("解析路由规则：文件包含多个 JSON 值")
		}
		return nil, fmt.Errorf("解析路由规则：%w", err)
	}
	seen := make(map[string]struct{}, len(file.Rules))
	for i, rule := range file.Rules {
		rule, err = normalize(rule)
		if err != nil {
			return nil, fmt.Errorf("已保存的第 %d 条路由规则无效：%w", i+1, err)
		}
		if rule.ID == "" {
			return nil, fmt.Errorf("已保存的第 %d 条路由规则缺少 ID", i+1)
		}
		if _, exists := seen[rule.ID]; exists {
			return nil, fmt.Errorf("路由规则 ID %q 重复", rule.ID)
		}
		seen[rule.ID] = struct{}{}
		store.rules = append(store.rules, copyRule(rule))
	}
	return store, nil
}

// List returns a copy of all rules in priority order.
func (s *Store) List() []Rule {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return copyRules(s.rules)
}

// Create appends a new rule and assigns its ID.
func (s *Store) Create(rule Rule) (Rule, error) {
	rule.ID = ""
	rule, err := normalize(rule)
	if err != nil {
		return Rule{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for {
		s.nextID++
		rule.ID = fmt.Sprintf("rule-%d", s.nextID)
		if !containsID(s.rules, rule.ID) {
			break
		}
	}
	updated := append(copyRules(s.rules), copyRule(rule))
	if err := s.persist(updated); err != nil {
		return Rule{}, err
	}
	s.rules = updated
	return copyRule(rule), nil
}

// Update replaces a rule without changing its position or ID.
func (s *Store) Update(id string, rule Rule) (Rule, error) {
	rule.ID = id
	rule, err := normalize(rule)
	if err != nil {
		return Rule{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	index := indexOf(s.rules, id)
	if index < 0 {
		return Rule{}, ErrNotFound
	}
	updated := copyRules(s.rules)
	updated[index] = copyRule(rule)
	if err := s.persist(updated); err != nil {
		return Rule{}, err
	}
	s.rules = updated
	return copyRule(rule), nil
}

// Delete removes a rule.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := indexOf(s.rules, id)
	if index < 0 {
		return ErrNotFound
	}
	updated := copyRules(s.rules)
	updated = append(updated[:index], updated[index+1:]...)
	if err := s.persist(updated); err != nil {
		return err
	}
	s.rules = updated
	return nil
}

// SetEnabled changes whether a rule participates in selection.
func (s *Store) SetEnabled(id string, enabled bool) (Rule, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	index := indexOf(s.rules, id)
	if index < 0 {
		return Rule{}, ErrNotFound
	}
	updated := copyRules(s.rules)
	updated[index].Enabled = enabled
	if err := s.persist(updated); err != nil {
		return Rule{}, err
	}
	s.rules = updated
	return copyRule(updated[index]), nil
}

// Move shifts a rule one position up or down in priority order.
func (s *Store) Move(id, direction string) error {
	direction = strings.ToLower(strings.TrimSpace(direction))
	if direction != "up" && direction != "down" {
		return fmt.Errorf("%w：移动方向须为 up 或 down", ErrInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	index := indexOf(s.rules, id)
	if index < 0 {
		return ErrNotFound
	}
	other := index - 1
	if direction == "down" {
		other = index + 1
	}
	if other < 0 || other >= len(s.rules) {
		return nil
	}
	updated := copyRules(s.rules)
	updated[index], updated[other] = updated[other], updated[index]
	if err := s.persist(updated); err != nil {
		return err
	}
	s.rules = updated
	return nil
}

// Reorder sets the exact priority order. Every current rule ID must appear once.
func (s *Store) Reorder(ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(ids) != len(s.rules) {
		return fmt.Errorf("%w：排序列表必须包含全部规则", ErrInvalid)
	}
	byID := make(map[string]Rule, len(s.rules))
	for _, rule := range s.rules {
		byID[rule.ID] = rule
	}
	updated := make([]Rule, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		rule, exists := byID[id]
		if !exists {
			return fmt.Errorf("%w：排序列表含未知规则 %q", ErrInvalid, id)
		}
		if _, exists := seen[id]; exists {
			return fmt.Errorf("%w：排序列表含重复规则 %q", ErrInvalid, id)
		}
		seen[id] = struct{}{}
		updated = append(updated, copyRule(rule))
	}
	if err := s.persist(updated); err != nil {
		return err
	}
	s.rules = updated
	return nil
}

// Select returns the first enabled rule whose populated conditions match.
func (s *Store) Select(input Input) (Result, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, rule := range s.rules {
		if rule.Enabled && matches(rule.Match, input) {
			return Result{RuleID: rule.ID, RuleName: rule.Name, Model: rule.Model, Match: copyCriteria(rule.Match)}, true
		}
	}
	return Result{}, false
}

func matches(criteria Criteria, input Input) bool {
	if criteria.Model != "" && criteria.Model != strings.TrimSpace(input.Model) {
		return false
	}
	if criteria.Task != "" && !strings.EqualFold(criteria.Task, strings.TrimSpace(input.Task)) {
		return false
	}
	if criteria.ContextMin != nil && input.ContextLength < *criteria.ContextMin {
		return false
	}
	if criteria.ContextMax != nil && input.ContextLength > *criteria.ContextMax {
		return false
	}
	return true
}

func normalize(rule Rule) (Rule, error) {
	rule.ID = strings.TrimSpace(rule.ID)
	rule.Name = strings.TrimSpace(rule.Name)
	rule.Model = strings.TrimSpace(rule.Model)
	rule.Match.Model = strings.TrimSpace(rule.Match.Model)
	rule.Match.Task = strings.TrimSpace(rule.Match.Task)
	if !validText(rule.Name) || utf8.RuneCountInString(rule.Name) > 64 {
		return Rule{}, fmt.Errorf("%w：名称不能为空、最多 64 个字符且不能包含控制字符", ErrInvalid)
	}
	if !validText(rule.Model) {
		return Rule{}, fmt.Errorf("%w：必须选择目标模型", ErrInvalid)
	}
	if !validOptionalText(rule.Match.Model) || !validOptionalText(rule.Match.Task) {
		return Rule{}, fmt.Errorf("%w：匹配条件不能包含控制字符", ErrInvalid)
	}
	if rule.Match.ContextMin != nil && *rule.Match.ContextMin < 0 {
		return Rule{}, fmt.Errorf("%w：上下文长度不能小于 0", ErrInvalid)
	}
	if rule.Match.ContextMax != nil && *rule.Match.ContextMax < 0 {
		return Rule{}, fmt.Errorf("%w：上下文长度不能小于 0", ErrInvalid)
	}
	if rule.Match.ContextMin != nil && rule.Match.ContextMax != nil && *rule.Match.ContextMin > *rule.Match.ContextMax {
		return Rule{}, fmt.Errorf("%w：上下文下限不能大于上限", ErrInvalid)
	}
	return copyRule(rule), nil
}

func validText(value string) bool { return value != "" && validOptionalText(value) }

func validOptionalText(value string) bool {
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func copyRule(rule Rule) Rule {
	rule.Match = copyCriteria(rule.Match)
	return rule
}

func copyCriteria(criteria Criteria) Criteria {
	if criteria.ContextMin != nil {
		value := *criteria.ContextMin
		criteria.ContextMin = &value
	}
	if criteria.ContextMax != nil {
		value := *criteria.ContextMax
		criteria.ContextMax = &value
	}
	return criteria
}

func copyRules(rules []Rule) []Rule {
	result := make([]Rule, len(rules))
	for i, rule := range rules {
		result[i] = copyRule(rule)
	}
	return result
}

func containsID(rules []Rule, id string) bool { return indexOf(rules, id) >= 0 }

func indexOf(rules []Rule, id string) int {
	for i := range rules {
		if rules[i].ID == id {
			return i
		}
	}
	return -1
}

func (s *Store) persist(rules []Rule) error {
	if s.path == "" {
		return nil
	}
	encoded, err := json.MarshalIndent(fileData{Rules: rules}, "", "  ")
	if err != nil {
		return fmt.Errorf("编码路由规则：%w", err)
	}
	directory := filepath.Dir(s.path)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return fmt.Errorf("创建路由规则目录：%w", err)
	}
	temporary, err := os.CreateTemp(directory, ".routing-rules-*.tmp")
	if err != nil {
		return fmt.Errorf("创建路由规则文件：%w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0600); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("设置路由规则文件权限：%w", err)
	}
	if _, err := temporary.Write(encoded); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("写入路由规则：%w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("关闭路由规则文件：%w", err)
	}
	if err := os.Rename(temporaryPath, s.path); err != nil {
		return fmt.Errorf("替换路由规则文件：%w", err)
	}
	return nil
}
