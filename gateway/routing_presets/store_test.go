package routingpresets

import (
	"path/filepath"
	"testing"
)

func TestOpenPersistsPresetsAndActiveSelection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "routing-presets.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	temperature, maxTokens := 0.2, 512
	preset := Preset{Name: "writing-fast", Provider: "openai", Model: "fast", Temperature: &temperature, MaxTokens: &maxTokens}
	if err := store.Create(preset); err != nil {
		t.Fatal(err)
	}
	if err := store.SetActive(preset.Name); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := reopened.Active()
	if !ok || got.Name != preset.Name || got.Model != preset.Model || got.Provider != preset.Provider || got.Temperature == nil || *got.Temperature != temperature || got.MaxTokens == nil || *got.MaxTokens != maxTokens {
		t.Fatalf("reopened active preset = %#v, found %v", got, ok)
	}
}
