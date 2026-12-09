package modelpresets

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
)

func TestStoreCRUDAndPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "presets.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	original := Preset{Name: "writing-fast", Provider: "openai", ModelAlias: "fast", Temperature: 0.7, MaxOutputTokens: 400, SystemPrompt: "Be concise.\nUse plain language."}
	if err := store.Create(original); err != nil {
		t.Fatal(err)
	}
	if err := store.Duplicate(original.Name, "writing-fast-copy"); err != nil {
		t.Fatal(err)
	}
	original.Temperature = 0.2
	if err := store.Update(original.Name, original); err != nil {
		t.Fatal(err)
	}
	if err := store.Create(original); !errors.Is(err, ErrExists) {
		t.Fatalf("duplicate create error = %v, want ErrExists", err)
	}

	reloaded, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := reloaded.Get(original.Name)
	if !ok || got.Temperature != original.Temperature || got.SystemPrompt != original.SystemPrompt {
		t.Fatalf("persisted preset = %#v, found %v", got, ok)
	}
	if err := reloaded.Delete("writing-fast-copy"); err != nil {
		t.Fatal(err)
	}
	if _, ok := reloaded.Get("writing-fast-copy"); ok {
		t.Fatal("deleted preset is still present")
	}
}

func TestApplyDefaultsPreservesExplicitSettings(t *testing.T) {
	preset := Preset{Name: "code-careful", Provider: "openai", ModelAlias: "careful", Temperature: 0.1, MaxOutputTokens: 900, SystemPrompt: "Answer in concise steps."}
	input := map[string]json.RawMessage{"temperature": json.RawMessage("0.8"), "max_tokens": json.RawMessage("100")}
	if err := ApplyDefaults(input, preset); err != nil {
		t.Fatal(err)
	}
	if string(input["temperature"]) != "0.8" || string(input["max_tokens"]) != "100" {
		t.Fatalf("explicit settings were changed: %s / %s", input["temperature"], input["max_tokens"])
	}
	var messages []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal(input["messages"], &messages); err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || messages[0].Role != "system" || messages[0].Content != preset.SystemPrompt {
		t.Fatalf("preset system prompt = %#v", messages)
	}

	input = map[string]json.RawMessage{"max_completion_tokens": json.RawMessage("120"), "messages": json.RawMessage(`[{"role":"user","content":"hi"}]`)}
	if err := ApplyDefaults(input, preset); err != nil {
		t.Fatal(err)
	}
	if string(input["temperature"]) != "0.1" || string(input["max_completion_tokens"]) != "120" {
		t.Fatalf("defaults or explicit alias handling is wrong: %#v", input)
	}
	if _, exists := input["max_tokens"]; exists {
		t.Fatal("default max_tokens overrides explicit max_completion_tokens")
	}
	if err := json.Unmarshal(input["messages"], &messages); err != nil {
		t.Fatal(err)
	}
	if len(messages) != 2 || messages[0].Role != "system" || messages[1].Role != "user" {
		t.Fatalf("preset prompt should be prepended: %#v", messages)
	}
}

func TestImportIsAtomicAndPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "presets.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	initial := []Preset{
		{Name: "writing", Provider: "openai", ModelAlias: "fast", Temperature: 0.7, MaxOutputTokens: 500},
		{Name: "coding", Provider: "openai", ModelAlias: "careful", Temperature: 0.1, MaxOutputTokens: 900, SystemPrompt: "Use concise steps."},
	}
	if imported, err := store.Import(initial); err != nil || len(imported) != 2 {
		t.Fatalf("import = %d presets, %v", len(imported), err)
	}
	if _, err := store.Import([]Preset{
		{Name: "new-entry", Provider: "openai", ModelAlias: "fast", Temperature: 0.2, MaxOutputTokens: 100},
		{Name: "WRITING", Provider: "openai", ModelAlias: "careful", Temperature: 0.2, MaxOutputTokens: 100},
	}); !errors.Is(err, ErrExists) {
		t.Fatalf("conflicting import error = %v, want ErrExists", err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(reopened.List()) != 2 {
		t.Fatalf("presets after rejected import = %d, want 2", len(reopened.List()))
	}
	if _, ok := reopened.Get("new-entry"); ok {
		t.Fatal("part of rejected import was persisted")
	}
}
