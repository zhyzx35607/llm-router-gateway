// Package request_templates stores reusable chat completion request payloads.
package request_templates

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
	"unicode"
)

var (
	ErrNotFound = errors.New("request template not found")
	ErrInvalid  = errors.New("invalid request template")
)

// Template is a reusable chat completion request payload.
type Template struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Request     json.RawMessage `json:"request"`
	CreatedAt   string          `json:"created_at"`
	UpdatedAt   string          `json:"updated_at"`
}

type fileData struct {
	Templates []Template `json:"templates"`
}

// Store keeps templates in memory and optionally persists each change to path.
type Store struct {
	mu           sync.RWMutex
	path         string
	templates    map[string]Template
	seedExamples bool
}

// NewMemory creates an in-memory store.
func NewMemory() *Store {
	return &Store{templates: make(map[string]Template), seedExamples: true}
}

// Open loads a JSON-backed store. An empty path creates an in-memory store.
func Open(path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return NewMemory(), nil
	}
	store := &Store{path: path, templates: make(map[string]Template)}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		store.seedExamples = true
		return store, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read request templates: %w", err)
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	var file fileData
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("decode request templates: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, errors.New("decode request templates: multiple JSON values")
		}
		return nil, fmt.Errorf("decode request templates: %w", err)
	}
	for _, template := range file.Templates {
		if template.ID == "" {
			return nil, errors.New("decode request templates: saved template is missing id")
		}
		if _, exists := store.templates[template.ID]; exists {
			return nil, fmt.Errorf("decode request templates: duplicate id %q", template.ID)
		}
		template, err = normalize(template)
		if err != nil {
			return nil, fmt.Errorf("decode request templates: %w", err)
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

// List returns a name-sorted snapshot of all templates.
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

// Get returns a template by ID.
func (s *Store) Get(id string) (Template, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	template, exists := s.templates[id]
	return clone(template), exists
}

// Create adds a template and assigns its ID and timestamps.
func (s *Store) Create(template Template) (Template, error) {
	template, err := normalize(template)
	if err != nil {
		return Template{}, err
	}
	id, err := newID()
	if err != nil {
		return Template{}, fmt.Errorf("create request template id: %w", err)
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

// Update replaces a template's name, description, and request payload.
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

// Delete removes a template by ID.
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

// SeedExamples creates an editable chat request example when the store is empty.
// defaultModel is copied into the example as its model alias.
func (s *Store) SeedExamples(defaultModel string) error {
	request := map[string]any{
		"messages":    []map[string]string{{"role": "user", "content": "请用一段简洁的话回答。"}},
		"temperature": 0.3,
		"max_tokens":  256,
	}
	if strings.TrimSpace(defaultModel) != "" {
		request["model"] = strings.TrimSpace(defaultModel)
	}
	payload, err := json.Marshal(request)
	if err != nil {
		return fmt.Errorf("encode request template example: %w", err)
	}
	example, err := normalize(Template{
		Name:        "简短对话",
		Description: "适用于单轮对话的简洁请求。",
		Request:     payload,
	})
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.seedExamples {
		return nil
	}
	if len(s.templates) != 0 {
		s.seedExamples = false
		return nil
	}
	id, err := newID()
	if err != nil {
		return fmt.Errorf("create request template id: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	example.ID, example.CreatedAt, example.UpdatedAt = id, now, now
	updated := map[string]Template{id: example}
	if err := s.persist(updated); err != nil {
		return err
	}
	s.templates = updated
	s.seedExamples = false
	return nil
}

func normalize(template Template) (Template, error) {
	template.Name = strings.TrimSpace(template.Name)
	template.Description = strings.TrimSpace(template.Description)
	if template.Name == "" || len([]rune(template.Name)) > 120 || hasControl(template.Name) {
		return Template{}, fmt.Errorf("%w: name is required and must be 120 characters or fewer", ErrInvalid)
	}
	if len([]rune(template.Description)) > 500 || hasControl(template.Description) {
		return Template{}, fmt.Errorf("%w: description must be 500 characters or fewer", ErrInvalid)
	}
	if len(template.Request) == 0 || len(template.Request) > 1<<20 {
		return Template{}, fmt.Errorf("%w: request must be a JSON object no larger than 1 MiB", ErrInvalid)
	}
	var request any
	if err := json.Unmarshal(template.Request, &request); err != nil {
		return Template{}, fmt.Errorf("%w: request must be valid JSON: %v", ErrInvalid, err)
	}
	if _, ok := request.(map[string]any); !ok {
		return Template{}, fmt.Errorf("%w: request must be a JSON object", ErrInvalid)
	}
	if containsCredentialKey(request) {
		return Template{}, fmt.Errorf("%w: request must not contain credential fields", ErrInvalid)
	}
	template.Request = append(json.RawMessage(nil), template.Request...)
	return template, nil
}

func containsCredentialKey(value any) bool {
	switch value := value.(type) {
	case map[string]any:
		for key, nested := range value {
			if isCredentialKey(key) || containsCredentialKey(nested) {
				return true
			}
		}
	case []any:
		for _, nested := range value {
			if containsCredentialKey(nested) {
				return true
			}
		}
	}
	return false
}

func isCredentialKey(key string) bool {
	var normalized strings.Builder
	for _, character := range strings.ToLower(key) {
		if unicode.IsLetter(character) || unicode.IsDigit(character) {
			normalized.WriteRune(character)
		}
	}
	key = normalized.String()
	for _, marker := range []string{
		"apikey", "apitoken", "authorization", "accesstoken", "refreshtoken",
		"clienttoken", "bearertoken", "idtoken", "secret", "password",
		"credential", "privatekey", "accesskey",
	} {
		if strings.Contains(key, marker) {
			return true
		}
	}
	switch key {
	case "token", "bearer":
		return true
	default:
		return false
	}
}

func hasControl(value string) bool {
	for _, character := range value {
		if character < 0x20 || character == 0x7f {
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
	template.Request = append(json.RawMessage(nil), template.Request...)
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
		return fmt.Errorf("encode request templates: %w", err)
	}
	directory := filepath.Dir(s.path)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return fmt.Errorf("create request template directory: %w", err)
	}
	temporary, err := os.CreateTemp(directory, ".request-templates-*.tmp")
	if err != nil {
		return fmt.Errorf("create request template file: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0600); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("secure request template file: %w", err)
	}
	if _, err := temporary.Write(encoded); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("write request templates: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close request template file: %w", err)
	}
	if err := os.Rename(temporaryPath, s.path); err != nil {
		return fmt.Errorf("replace request templates: %w", err)
	}
	return nil
}
