// Package prompt_templates stores reusable prompts with named fields.
package prompt_templates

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
	ErrNotFound = errors.New("prompt template not found")
	ErrInvalid  = errors.New("invalid prompt template")
)

var fieldPattern = regexp.MustCompile(`\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}\}`)

// Template is a reusable prompt. Fields is derived from Prompt and is kept in
// the JSON representation so clients can build a form without parsing syntax.
type Template struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Prompt      string   `json:"prompt"`
	Fields      []string `json:"fields"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
}

type fileData struct {
	Templates []Template `json:"templates"`
}

// Store keeps prompt templates in memory and optionally persists each change.
type Store struct {
	mu           sync.RWMutex
	path         string
	templates    map[string]Template
	seedExamples bool
}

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
		return nil, fmt.Errorf("read prompt templates: %w", err)
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	var file fileData
	if err := decoder.Decode(&file); err != nil {
		return nil, fmt.Errorf("decode prompt templates: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, errors.New("decode prompt templates: multiple JSON values")
		}
		return nil, fmt.Errorf("decode prompt templates: %w", err)
	}
	for _, template := range file.Templates {
		if template.ID == "" {
			return nil, errors.New("decode prompt templates: saved template is missing id")
		}
		if _, exists := store.templates[template.ID]; exists {
			return nil, fmt.Errorf("decode prompt templates: duplicate id %q", template.ID)
		}
		template, err = normalize(template)
		if err != nil {
			return nil, fmt.Errorf("decode prompt templates: %w", err)
		}
		if template.CreatedAt == "" {
			template.CreatedAt = time.Now().UTC().Format(time.RFC3339Nano)
		}
		if template.UpdatedAt == "" {
			template.UpdatedAt = template.CreatedAt
		}
		store.templates[template.ID] = cloneTemplate(template)
	}
	return store, nil
}

func (s *Store) List() []Template {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make([]Template, 0, len(s.templates))
	for _, template := range s.templates {
		result = append(result, cloneTemplate(template))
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
	return cloneTemplate(template), exists
}

func (s *Store) Create(template Template) (Template, error) {
	template, err := normalize(template)
	if err != nil {
		return Template{}, err
	}
	id, err := newID()
	if err != nil {
		return Template{}, fmt.Errorf("create prompt template id: %w", err)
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
	return cloneTemplate(template), nil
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
	return cloneTemplate(template), nil
}

func (s *Store) Duplicate(id, name string) (Template, error) {
	current, exists := s.Get(id)
	if !exists {
		return Template{}, ErrNotFound
	}
	if strings.TrimSpace(name) != "" {
		current.Name = name
	} else {
		current.Name += " copy"
	}
	current.ID = ""
	current.CreatedAt = ""
	current.UpdatedAt = ""
	return s.Create(current)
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

// Import adds a set of templates as new saved items in one persisted change.
func (s *Store) Import(templates []Template) ([]Template, error) {
	if len(templates) == 0 {
		return nil, fmt.Errorf("%w: import must contain at least one template", ErrInvalid)
	}
	imported := make([]Template, len(templates))
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for i, template := range templates {
		template, err := normalize(template)
		if err != nil {
			return nil, fmt.Errorf("template %d: %w", i+1, err)
		}
		id, err := newID()
		if err != nil {
			return nil, fmt.Errorf("create prompt template id: %w", err)
		}
		template.ID, template.CreatedAt, template.UpdatedAt = id, now, now
		imported[i] = template
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	updated := cloneMap(s.templates)
	for _, template := range imported {
		updated[template.ID] = template
	}
	if err := s.persist(updated); err != nil {
		return nil, err
	}
	s.templates = updated
	result := make([]Template, len(imported))
	for i, template := range imported {
		result[i] = cloneTemplate(template)
	}
	return result, nil
}

// SeedExamples installs practical editable examples only when the store is empty.
func (s *Store) SeedExamples() error {
	examples := []Template{
		{
			Name:        "Audience-aware rewrite",
			Description: "Adapt source material to a specific audience and tone.",
			Prompt:      "Rewrite the source text for {{audience}} in a {{tone}} tone. Keep the important facts, use clear language, and return only the rewritten text.\n\nSource text:\n{{source_text}}",
		},
		{
			Name:        "Meeting notes to action plan",
			Description: "Turn rough meeting notes into decisions and assigned next steps.",
			Prompt:      "Organize these meeting notes for {{team}}. Summarize the decisions, then list each action with an owner and due date when available. Mark missing details as unspecified.\n\nMeeting notes:\n{{meeting_notes}}",
		},
		{
			Name:        "Source-grounded summary",
			Description: "Summarize source material for a reader with a defined goal.",
			Prompt:      "Summarize the source for {{reader}} who needs to {{goal}}. Use only claims supported by the text. Include the main points and any material caveats.\n\nSource text:\n{{source_text}}",
		},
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
	now := time.Now().UTC().Format(time.RFC3339Nano)
	updated := make(map[string]Template, len(examples))
	for _, template := range examples {
		template, err := normalize(template)
		if err != nil {
			return err
		}
		id, err := newID()
		if err != nil {
			return fmt.Errorf("create prompt template id: %w", err)
		}
		template.ID, template.CreatedAt, template.UpdatedAt = id, now, now
		updated[id] = template
	}
	if err := s.persist(updated); err != nil {
		return err
	}
	s.templates = updated
	s.seedExamples = false
	return nil
}

func Fields(prompt string) []string {
	matches := fieldPattern.FindAllStringSubmatch(prompt, -1)
	fields := make([]string, 0, len(matches))
	seen := make(map[string]bool, len(matches))
	for _, match := range matches {
		if !seen[match[1]] {
			seen[match[1]] = true
			fields = append(fields, match[1])
		}
	}
	return fields
}

func Render(prompt string, values map[string]string) (string, error) {
	for _, field := range Fields(prompt) {
		if _, exists := values[field]; !exists {
			return "", fmt.Errorf("value for %q is required", field)
		}
	}
	return fieldPattern.ReplaceAllStringFunc(prompt, func(match string) string {
		field := fieldPattern.FindStringSubmatch(match)[1]
		return values[field]
	}), nil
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
	if strings.TrimSpace(template.Prompt) == "" || len(template.Prompt) > 200000 || hasControlExceptWhitespace(template.Prompt) {
		return Template{}, fmt.Errorf("%w: prompt is required and must be 200,000 bytes or fewer", ErrInvalid)
	}
	template.Fields = Fields(template.Prompt)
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

func cloneTemplate(template Template) Template {
	template.Fields = append([]string(nil), template.Fields...)
	return template
}

func cloneMap(source map[string]Template) map[string]Template {
	updated := make(map[string]Template, len(source)+1)
	for id, template := range source {
		updated[id] = cloneTemplate(template)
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
		return fmt.Errorf("encode prompt templates: %w", err)
	}
	directory := filepath.Dir(s.path)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return fmt.Errorf("create prompt template directory: %w", err)
	}
	temporary, err := os.CreateTemp(directory, ".prompt-templates-*.tmp")
	if err != nil {
		return fmt.Errorf("create prompt template file: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0600); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("secure prompt template file: %w", err)
	}
	if _, err := temporary.Write(encoded); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("write prompt templates: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close prompt template file: %w", err)
	}
	if err := os.Rename(temporaryPath, s.path); err != nil {
		return fmt.Errorf("replace prompt template file: %w", err)
	}
	return nil
}
