// Package chat_workspace stores saved dashboard conversations.
package chat_workspace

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
	ErrNotFound = errors.New("conversation not found")
	ErrInvalid  = errors.New("invalid conversation")
)

type Message struct {
	Role                 string         `json:"role"`
	Content              string         `json:"content"`
	Model                string         `json:"model,omitempty"`
	ResponseModel        string         `json:"response_model,omitempty"`
	RouteModel           string         `json:"route_model,omitempty"`
	Provider             string         `json:"provider,omitempty"`
	UpstreamModel        string         `json:"upstream_model,omitempty"`
	LatencyMS            float64        `json:"latency_ms,omitempty"`
	Usage                map[string]any `json:"usage,omitempty"`
	RouteAttempts        []RouteAttempt `json:"route_attempts,omitempty"`
	RouteAttemptsAtStart bool           `json:"route_attempts_at_start,omitempty"`
	CompletionStatus     string         `json:"completion_status,omitempty"`
	CreatedAt            string         `json:"created_at"`
}

type RouteAttempt struct {
	Attempt       int     `json:"attempt"`
	Model         string  `json:"model"`
	Upstream      string  `json:"upstream"`
	UpstreamModel string  `json:"upstream_model,omitempty"`
	Result        string  `json:"result"`
	StatusCode    int     `json:"status_code,omitempty"`
	DurationMS    float64 `json:"duration_ms"`
}

type Conversation struct {
	ID                string    `json:"id"`
	Title             string    `json:"title"`
	SystemInstruction string    `json:"system_instruction"`
	Model             string    `json:"model"`
	RouterPreset      string    `json:"router_preset,omitempty"`
	CreatedAt         string    `json:"created_at"`
	UpdatedAt         string    `json:"updated_at"`
	Messages          []Message `json:"messages"`
}

type fileData struct {
	Chats []Conversation `json:"chats"`
}

type Store struct {
	mu    sync.RWMutex
	path  string
	chats map[string]Conversation
}

func NewMemory() *Store {
	return &Store{chats: make(map[string]Conversation)}
}

func Open(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return NewMemory(), nil
	}
	store := &Store{path: path, chats: make(map[string]Conversation)}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return store, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read chat workspace: %w", err)
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	var file fileData
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("decode chat workspace: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, errors.New("decode chat workspace: multiple JSON values")
		}
		return nil, fmt.Errorf("decode chat workspace: %w", err)
	}
	for _, chat := range file.Chats {
		chat, err = normalize(chat)
		if err != nil {
			return nil, fmt.Errorf("invalid saved conversation: %w", err)
		}
		if chat.ID == "" {
			return nil, errors.New("invalid saved conversation: missing id")
		}
		if chat.CreatedAt == "" {
			chat.CreatedAt = time.Now().UTC().Format(time.RFC3339Nano)
		}
		if chat.UpdatedAt == "" {
			chat.UpdatedAt = chat.CreatedAt
		}
		if _, exists := store.chats[chat.ID]; exists {
			return nil, fmt.Errorf("invalid saved conversation %q: duplicate id", chat.ID)
		}
		store.chats[chat.ID] = chat
	}
	return store, nil
}

func (s *Store) List() []Conversation {
	s.mu.RLock()
	defer s.mu.RUnlock()
	chats := make([]Conversation, 0, len(s.chats))
	for _, chat := range s.chats {
		chats = append(chats, clone(chat))
	}
	sort.Slice(chats, func(i, j int) bool {
		if chats[i].UpdatedAt == chats[j].UpdatedAt {
			return chats[i].ID < chats[j].ID
		}
		return chats[i].UpdatedAt > chats[j].UpdatedAt
	})
	return chats
}

func (s *Store) Get(id string) (Conversation, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	chat, exists := s.chats[id]
	return clone(chat), exists
}

func (s *Store) Create(chat Conversation) (Conversation, error) {
	chat, err := normalize(chat)
	if err != nil {
		return Conversation{}, err
	}
	id, err := newID()
	if err != nil {
		return Conversation{}, fmt.Errorf("create conversation id: %w", err)
	}
	chat.ID = id
	chat.CreatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	chat.UpdatedAt = chat.CreatedAt
	s.mu.Lock()
	defer s.mu.Unlock()
	updated := cloneMap(s.chats)
	updated[chat.ID] = chat
	if err := s.persist(updated); err != nil {
		return Conversation{}, err
	}
	s.chats = updated
	return clone(chat), nil
}

func (s *Store) Update(id string, chat Conversation) (Conversation, error) {
	chat, err := normalize(chat)
	if err != nil {
		return Conversation{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	current, exists := s.chats[id]
	if !exists {
		return Conversation{}, ErrNotFound
	}
	chat.ID = id
	chat.CreatedAt = current.CreatedAt
	chat.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	updated := cloneMap(s.chats)
	updated[id] = chat
	if err := s.persist(updated); err != nil {
		return Conversation{}, err
	}
	s.chats = updated
	return clone(chat), nil
}

func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.chats[id]; !exists {
		return ErrNotFound
	}
	updated := cloneMap(s.chats)
	delete(updated, id)
	if err := s.persist(updated); err != nil {
		return err
	}
	s.chats = updated
	return nil
}

func normalize(chat Conversation) (Conversation, error) {
	chat.Title = strings.TrimSpace(chat.Title)
	if chat.Title == "" {
		chat.Title = "New conversation"
	}
	if len([]rune(chat.Title)) > 160 {
		return Conversation{}, fmt.Errorf("%w: title must be 160 characters or fewer", ErrInvalid)
	}
	chat.Model = strings.TrimSpace(chat.Model)
	chat.RouterPreset = strings.TrimSpace(chat.RouterPreset)
	if chat.Messages == nil {
		chat.Messages = []Message{}
	}
	for i := range chat.Messages {
		message := &chat.Messages[i]
		if message.Role != "user" && message.Role != "assistant" {
			return Conversation{}, fmt.Errorf("%w: message %d has unsupported role %q", ErrInvalid, i+1, message.Role)
		}
		if message.CreatedAt == "" {
			message.CreatedAt = time.Now().UTC().Format(time.RFC3339Nano)
		}
	}
	return chat, nil
}

func newID() (string, error) {
	data := make([]byte, 16)
	if _, err := rand.Read(data); err != nil {
		return "", err
	}
	return hex.EncodeToString(data), nil
}

func clone(chat Conversation) Conversation {
	chat.Messages = append([]Message(nil), chat.Messages...)
	for i := range chat.Messages {
		if chat.Messages[i].Usage != nil {
			usage := make(map[string]any, len(chat.Messages[i].Usage))
			for key, value := range chat.Messages[i].Usage {
				usage[key] = value
			}
			chat.Messages[i].Usage = usage
		}
		chat.Messages[i].RouteAttempts = append([]RouteAttempt(nil), chat.Messages[i].RouteAttempts...)
	}
	if chat.Messages == nil {
		chat.Messages = []Message{}
	}
	return chat
}

func cloneMap(source map[string]Conversation) map[string]Conversation {
	updated := make(map[string]Conversation, len(source)+1)
	for id, chat := range source {
		updated[id] = clone(chat)
	}
	return updated
}

func (s *Store) persist(chats map[string]Conversation) error {
	if s.path == "" {
		return nil
	}
	data := fileData{Chats: make([]Conversation, 0, len(chats))}
	for _, chat := range chats {
		data.Chats = append(data.Chats, chat)
	}
	sort.Slice(data.Chats, func(i, j int) bool { return data.Chats[i].ID < data.Chats[j].ID })
	encoded, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return fmt.Errorf("encode chat workspace: %w", err)
	}
	directory := filepath.Dir(s.path)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return fmt.Errorf("create chat workspace directory: %w", err)
	}
	temporary, err := os.CreateTemp(directory, ".chat-workspace-*.tmp")
	if err != nil {
		return fmt.Errorf("create chat workspace file: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0600); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("secure chat workspace file: %w", err)
	}
	if _, err := temporary.Write(encoded); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("write chat workspace: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close chat workspace: %w", err)
	}
	if err := os.Rename(temporaryPath, s.path); err != nil {
		return fmt.Errorf("replace chat workspace: %w", err)
	}
	return nil
}
