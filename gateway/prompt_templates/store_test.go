package prompt_templates

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestRenderAndPersistentTemplateCRUD(t *testing.T) {
	path := filepath.Join(t.TempDir(), "templates.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}

	prompt := "Write for {{audience}}.\n\n{{source_text}}\nAgain: {{audience}}"
	created, err := store.Create(Template{Name: "Summary prompt", Description: "A short summary", Prompt: prompt})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(created.Fields, []string{"audience", "source_text"}) {
		t.Fatalf("fields = %#v", created.Fields)
	}
	rendered, err := Render(prompt, map[string]string{"audience": "new readers", "source_text": "first line\nsecond line"})
	if err != nil {
		t.Fatal(err)
	}
	if want := "Write for new readers.\n\nfirst line\nsecond line\nAgain: new readers"; rendered != want {
		t.Fatalf("rendered prompt = %q, want %q", rendered, want)
	}
	if _, err := Render(prompt, map[string]string{"audience": "new readers"}); err == nil {
		t.Fatal("missing placeholder value was accepted")
	}

	created.Description = "Updated description"
	updated, err := store.Update(created.ID, created)
	if err != nil {
		t.Fatal(err)
	}
	copy, err := store.Duplicate(updated.ID, "Summary copy")
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	got, exists := reloaded.Get(created.ID)
	if !exists || got.Description != "Updated description" {
		t.Fatalf("updated template after reload = %#v, exists=%v", got, exists)
	}
	if got, exists := reloaded.Get(copy.ID); !exists || got.Prompt != prompt || got.Name != "Summary copy" {
		t.Fatalf("duplicate template after reload = %#v, exists=%v", got, exists)
	}
	if err := reloaded.Delete(copy.ID); err != nil {
		t.Fatal(err)
	}
}

func TestDeletedExamplesStayDeletedAfterReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "templates.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SeedExamples(); err != nil {
		t.Fatal(err)
	}
	if got := len(store.List()); got != 3 {
		t.Fatalf("seeded templates = %d, want 3", got)
	}
	for _, template := range store.List() {
		if err := store.Delete(template.ID); err != nil {
			t.Fatal(err)
		}
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := reopened.SeedExamples(); err != nil {
		t.Fatal(err)
	}
	if got := len(reopened.List()); got != 0 {
		t.Fatalf("templates after deleting all and reopening = %d, want 0", got)
	}
}
