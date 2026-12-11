package model_favorites

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestStorePersistsFavoriteModels(t *testing.T) {
	path := filepath.Join(t.TempDir(), "favorites.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Replace([]string{"provider-b/model", "provider-a/model"}); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"provider-a/model", "provider-b/model"}
	if got := reopened.List(); !reflect.DeepEqual(got, want) {
		t.Fatalf("persisted favorite models = %v, want %v", got, want)
	}
	if err := reopened.Replace([]string{"provider-b/model"}); err != nil {
		t.Fatal(err)
	}
	reopened, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.List(); !reflect.DeepEqual(got, []string{"provider-b/model"}) {
		t.Fatalf("favorite removal was not persisted = %v", got)
	}
}
