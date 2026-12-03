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
	original := Preset{Name: "writing-fast", Provider: "openai", ModelAlias: "fast", Temperature: 0.7, MaxOutputTokens: 400}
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
	if !ok || got.Temperature != original.Temperature {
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
	preset := Preset{Name: "code-careful", Provider: "openai", ModelAlias: "careful", Temperature: 0.1, MaxOutputTokens: 900}
	input := map[string]json.RawMessage{"temperature": json.RawMessage("0.8"), "max_tokens": json.RawMessage("100")}
	if err := ApplyDefaults(input, preset); err != nil {
		t.Fatal(err)
	}
	if string(input["temperature"]) != "0.8" || string(input["max_tokens"]) != "100" {
		t.Fatalf("explicit settings were changed: %s / %s", input["temperature"], input["max_tokens"])
	}

	input = map[string]json.RawMessage{"max_completion_tokens": json.RawMessage("120")}
	if err := ApplyDefaults(input, preset); err != nil {
		t.Fatal(err)
	}
	if string(input["temperature"]) != "0.1" || string(input["max_completion_tokens"]) != "120" {
		t.Fatalf("defaults or explicit alias handling is wrong: %#v", input)
	}
	if _, exists := input["max_tokens"]; exists {
		t.Fatal("default max_tokens overrides explicit max_completion_tokens")
	}
}
