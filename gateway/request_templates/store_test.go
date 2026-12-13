package request_templates

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestStoreCRUDAndPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "templates.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	original := Template{
		Name:        "  Quick answer  ",
		Description: "A concise answer",
		Request:     json.RawMessage(`{"model":"fast","messages":[{"role":"user","content":"hello"}],"temperature":0.2}`),
	}
	created, err := store.Create(original)
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || created.CreatedAt == "" || created.UpdatedAt == "" {
		t.Fatalf("created template is missing metadata: %#v", created)
	}
	if created.Name != "Quick answer" {
		t.Fatalf("created name = %q, want trimmed name", created.Name)
	}

	original.Request[0] = ' '
	created.Request[0] = ' '
	got, exists := store.Get(created.ID)
	if !exists || string(got.Request) != `{"model":"fast","messages":[{"role":"user","content":"hello"}],"temperature":0.2}` {
		t.Fatalf("stored template = %#v, exists=%v", got, exists)
	}

	updated, err := store.Update(created.ID, Template{
		Name:        "Updated answer",
		Description: "Updated description",
		Request:     json.RawMessage(`{"model":"careful","messages":[{"role":"user","content":"hi"}]}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.CreatedAt != created.CreatedAt || updated.UpdatedAt == "" {
		t.Fatalf("updated timestamps = created %q, updated %q", updated.CreatedAt, updated.UpdatedAt)
	}

	reloaded, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	got, exists = reloaded.Get(created.ID)
	if !exists || got.Name != "Updated answer" || got.Description != "Updated description" || !sameJSON(got.Request, updated.Request) {
		t.Fatalf("persisted template = %#v, exists=%v", got, exists)
	}
	if got := reloaded.List(); len(got) != 1 || got[0].ID != created.ID {
		t.Fatalf("listed templates = %#v", got)
	}
	if err := reloaded.Delete(created.ID); err != nil {
		t.Fatal(err)
	}
	if err := reloaded.Delete(created.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete error = %v, want ErrNotFound", err)
	}
}

func sameJSON(left, right []byte) bool {
	var leftValue, rightValue any
	if json.Unmarshal(left, &leftValue) != nil || json.Unmarshal(right, &rightValue) != nil {
		return false
	}
	return reflect.DeepEqual(leftValue, rightValue)
}

func TestRejectsCredentialKeysRecursively(t *testing.T) {
	store := NewMemory()
	for _, payload := range []string{
		`{"model":"fast","api_key":"secret"}`,
		`{"messages":[{"role":"user","headers":{"Authorization":"Bearer secret"}}]}`,
		`{"tools":[{"function":{"parameters":{"properties":{"access_token":{"type":"string"}}}}}]}`,
		`{"metadata":[{"clientSecret":"hidden"}]}`,
		`{"config":{"password":"hidden"}}`,
		`{"headers":{"X-Access-Key":"hidden"}}`,
		`{"auth":{"api_token":"hidden"}}`,
		`{"token":"hidden"}`,
		`{"credentials":{"name":"service"}}`,
		`{"private_key":"hidden"}`,
	} {
		if _, err := store.Create(Template{Name: "unsafe", Request: json.RawMessage(payload)}); !errors.Is(err, ErrInvalid) {
			t.Errorf("Create(%s) error = %v, want ErrInvalid", payload, err)
		}
	}
	if _, err := store.Create(Template{
		Name:    "safe text",
		Request: json.RawMessage(`{"messages":[{"role":"user","content":"my password is private"}]}`),
	}); err != nil {
		t.Fatalf("credential words in values should be allowed: %v", err)
	}
}

func TestOpenRejectsPersistedCredentialKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "templates.json")
	data := `{"templates":[{"id":"saved","name":"unsafe","request":{"messages":[{"api-key":"hidden"}]}}]}`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); !errors.Is(err, ErrInvalid) {
		t.Fatalf("Open error = %v, want ErrInvalid", err)
	}
}

func TestSeedExamplesUsesDefaultModelAndOnlySeedsEmptyStore(t *testing.T) {
	store := NewMemory()
	if err := store.SeedExamples("configured-alias"); err != nil {
		t.Fatal(err)
	}
	seeded := store.List()
	if len(seeded) != 1 {
		t.Fatalf("seeded templates = %d, want 1", len(seeded))
	}
	var request map[string]any
	if err := json.Unmarshal(seeded[0].Request, &request); err != nil {
		t.Fatal(err)
	}
	if request["model"] != "configured-alias" {
		t.Fatalf("seeded model = %#v, want configured-alias", request["model"])
	}
	if err := store.SeedExamples("another-alias"); err != nil {
		t.Fatal(err)
	}
	if got := store.List(); len(got) != 1 || !reflect.DeepEqual(got[0], seeded[0]) {
		t.Fatalf("second seed changed existing templates: %#v", got)
	}
}

func TestDeletedExamplesStayDeletedAfterReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "templates.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SeedExamples("configured-alias"); err != nil {
		t.Fatal(err)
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
	if err := reopened.SeedExamples("configured-alias"); err != nil {
		t.Fatal(err)
	}
	if got := len(reopened.List()); got != 0 {
		t.Fatalf("templates after deleting all and reopening = %d, want 0", got)
	}
}

func TestUpdateRejectsCredentialsWithoutChangingStoredTemplate(t *testing.T) {
	store := NewMemory()
	created, err := store.Create(Template{Name: "safe", Request: json.RawMessage(`{"model":"fast"}`)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update(created.ID, Template{Name: "unsafe", Request: json.RawMessage(`{"nested":[{"password":"secret"}]}`)}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("Update error = %v, want ErrInvalid", err)
	}
	got, exists := store.Get(created.ID)
	if !exists || got.Name != "safe" || string(got.Request) != `{"model":"fast"}` {
		t.Fatalf("template after rejected update = %#v, exists=%v", got, exists)
	}
}
