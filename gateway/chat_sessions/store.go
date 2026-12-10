// Package chat_sessions stores conversations used by the model playground.
package chat_sessions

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

var (
	ErrNotFound = errors.New("会话不存在")
	ErrInvalid  = errors.New("会话内容无效")
)

type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
	CachedTokens     int `json:"cached_tokens,omitempty"`
}

type Message struct {
	Role          string `json:"role"`
	Content       string `json:"content"`
	Model         string `json:"model,omitempty"`
	UpstreamModel string `json:"upstream_model,omitempty"`
	Provider      string `json:"provider,omitempty"`
	LatencyMS     int64  `json:"latency_ms,omitempty"`
	Usage         *Usage `json:"usage,omitempty"`
	CreatedAt     string `json:"created_at"`
}

type Session struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Model     string    `json:"model,omitempty"`
	Provider  string    `json:"provider,omitempty"`
	CreatedAt string    `json:"created_at"`
	UpdatedAt string    `json:"updated_at"`
	Messages  []Message `json:"messages"`
}

type fileData struct {
	Sessions []Session `json:"sessions"`
}

// Store keeps sessions in memory and optionally persists each change to a JSON file.
type Store struct {
	mu       sync.RWMutex
	path     string
	sessions map[string]Session
}

func NewMemory() *Store {
	return &Store{sessions: make(map[string]Session)}
}

// Open loads a JSON-backed store. An empty path creates an in-memory store.
func Open(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return NewMemory(), nil
	}
	store := &Store{path: path, sessions: make(map[string]Session)}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取聊天会话: %w", err)
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	var file fileData
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("解析聊天会话: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, errors.New("解析聊天会话: 文件包含多个 JSON 对象")
		}
		return nil, fmt.Errorf("解析聊天会话: %w", err)
	}
	for _, session := range file.Sessions {
		session, err = normalize(session)
		if err != nil {
			return nil, fmt.Errorf("已保存会话无效: %w", err)
		}
		if session.ID == "" {
			return nil, errors.New("已保存会话无效: 缺少会话 ID")
		}
		if session.CreatedAt == "" {
			session.CreatedAt = time.Now().UTC().Format(time.RFC3339Nano)
		}
		if session.UpdatedAt == "" {
			session.UpdatedAt = session.CreatedAt
		}
		if _, exists := store.sessions[session.ID]; exists {
			return nil, fmt.Errorf("已保存会话无效: 会话 ID %q 重复", session.ID)
		}
		store.sessions[session.ID] = session
	}
	return store, nil
}

func (s *Store) List() []Session {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sessions := make([]Session, 0, len(s.sessions))
	for _, session := range s.sessions {
		sessions = append(sessions, clone(session))
	}
	sort.Slice(sessions, func(i, j int) bool {
		if sessions[i].UpdatedAt == sessions[j].UpdatedAt {
			return sessions[i].ID < sessions[j].ID
		}
		return sessions[i].UpdatedAt > sessions[j].UpdatedAt
	})
	return sessions
}

func (s *Store) Get(id string) (Session, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	session, exists := s.sessions[id]
	return clone(session), exists
}

func (s *Store) Create(session Session) (Session, error) {
	session = clone(session)
	session, err := normalize(session)
	if err != nil {
		return Session{}, err
	}
	id, err := newID()
	if err != nil {
		return Session{}, fmt.Errorf("创建会话 ID: %w", err)
	}
	session.ID = id
	session.CreatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	session.UpdatedAt = session.CreatedAt
	s.mu.Lock()
	defer s.mu.Unlock()
	updated := cloneMap(s.sessions)
	updated[session.ID] = clone(session)
	if err := s.persist(updated); err != nil {
		return Session{}, err
	}
	s.sessions = updated
	return clone(session), nil
}

// Update replaces a session's editable fields while preserving its ID and creation time.
func (s *Store) Update(id string, session Session) (Session, error) {
	session = clone(session)
	session, err := normalize(session)
	if err != nil {
		return Session{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	current, exists := s.sessions[id]
	if !exists {
		return Session{}, ErrNotFound
	}
	session.ID = id
	session.CreatedAt = current.CreatedAt
	session.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	updated := cloneMap(s.sessions)
	updated[id] = clone(session)
	if err := s.persist(updated); err != nil {
		return Session{}, err
	}
	s.sessions = updated
	return clone(session), nil
}

func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.sessions[id]; !exists {
		return ErrNotFound
	}
	updated := cloneMap(s.sessions)
	delete(updated, id)
	if err := s.persist(updated); err != nil {
		return err
	}
	s.sessions = updated
	return nil
}

func normalize(session Session) (Session, error) {
	session.Title = strings.TrimSpace(session.Title)
	if session.Title == "" {
		session.Title = "新对话"
	}
	if len([]rune(session.Title)) > 160 {
		return Session{}, fmt.Errorf("%w: 标题不能超过 160 个字符", ErrInvalid)
	}
	session.Model = strings.TrimSpace(session.Model)
	session.Provider = strings.TrimSpace(session.Provider)
	if session.Messages == nil {
		session.Messages = []Message{}
	}
	for i := range session.Messages {
		message := &session.Messages[i]
		if message.Role != "system" && message.Role != "user" && message.Role != "assistant" {
			return Session{}, fmt.Errorf("%w: 第 %d 条消息的角色不受支持", ErrInvalid, i+1)
		}
		if message.CreatedAt == "" {
			message.CreatedAt = time.Now().UTC().Format(time.RFC3339Nano)
		}
		if message.Usage != nil {
			if message.Usage.PromptTokens < 0 || message.Usage.CompletionTokens < 0 || message.Usage.TotalTokens < 0 || message.Usage.CachedTokens < 0 {
				return Session{}, fmt.Errorf("%w: 第 %d 条消息的用量不能为负数", ErrInvalid, i+1)
			}
		}
	}
	return session, nil
}

func newID() (string, error) {
	data := make([]byte, 16)
	if _, err := rand.Read(data); err != nil {
		return "", err
	}
	return hex.EncodeToString(data), nil
}

func clone(session Session) Session {
	session.Messages = append([]Message(nil), session.Messages...)
	if session.Messages == nil {
		session.Messages = []Message{}
	}
	for i := range session.Messages {
		if session.Messages[i].Usage != nil {
			usage := *session.Messages[i].Usage
			session.Messages[i].Usage = &usage
		}
	}
	return session
}

func cloneMap(source map[string]Session) map[string]Session {
	updated := make(map[string]Session, len(source)+1)
	for id, session := range source {
		updated[id] = clone(session)
	}
	return updated
}

func (s *Store) persist(sessions map[string]Session) error {
	if s.path == "" {
		return nil
	}
	file := fileData{Sessions: make([]Session, 0, len(sessions))}
	for _, session := range sessions {
		file.Sessions = append(file.Sessions, session)
	}
	sort.Slice(file.Sessions, func(i, j int) bool { return file.Sessions[i].ID < file.Sessions[j].ID })
	encoded, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return fmt.Errorf("编码聊天会话: %w", err)
	}
	directory := filepath.Dir(s.path)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return fmt.Errorf("创建聊天会话目录: %w", err)
	}
	temporary, err := os.CreateTemp(directory, ".chat-sessions-*.tmp")
	if err != nil {
		return fmt.Errorf("创建聊天会话文件: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0600); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("设置聊天会话文件权限: %w", err)
	}
	if _, err := temporary.Write(encoded); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("写入聊天会话: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("关闭聊天会话文件: %w", err)
	}
	if err := os.Rename(temporaryPath, s.path); err != nil {
		return fmt.Errorf("替换聊天会话文件: %w", err)
	}
	return nil
}
