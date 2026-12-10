package modelaliases

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestAliasResolvesWhileEnabledAndPersistsChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "model-aliases.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	alias := Alias{Name: "快速写作", Provider: "openai", ModelAlias: "writer", Enabled: true}
	if err := store.Create(alias); err != nil {
		t.Fatal(err)
	}
	resolved, ok := store.Resolve(" 快速写作 ")
	if !ok || resolved != alias {
		t.Fatalf("Resolve() = (%+v, %t), want (%+v, true)", resolved, ok, alias)
	}

	alias.Enabled = false
	if err := store.Update(alias.Name, alias); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.Resolve(alias.Name); ok {
		t.Fatal("停用别名仍可用于请求")
	}
	if got, ok := store.Get(alias.Name); !ok || got != alias {
		t.Fatalf("Get() = (%+v, %t), want (%+v, true)", got, ok, alias)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := reopened.Get(alias.Name); !ok || got != alias {
		t.Fatalf("重载后的 Get() = (%+v, %t), want (%+v, true)", got, ok, alias)
	}
}

func TestAliasCreateRenameAndDelete(t *testing.T) {
	store := NewMemory()
	first := Alias{Name: "便宜翻译", Provider: "local", ModelAlias: "translator", Enabled: true}
	if err := store.Create(first); err != nil {
		t.Fatal(err)
	}
	if err := store.Create(first); !errors.Is(err, ErrExists) {
		t.Fatalf("重复新增错误 = %v，期望 ErrExists", err)
	}
	updated := Alias{Name: "代码主力", Provider: "local", ModelAlias: "coder", Enabled: true}
	if err := store.Update(first.Name, updated); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.Get(first.Name); ok {
		t.Fatal("重命名后仍能找到旧名称")
	}
	if got, ok := store.Resolve(updated.Name); !ok || got != updated {
		t.Fatalf("Resolve() = (%+v, %t), want (%+v, true)", got, ok, updated)
	}
	if err := store.Delete(updated.Name); err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(updated.Name); !errors.Is(err, ErrNotFound) {
		t.Fatalf("重复删除错误 = %v，期望 ErrNotFound", err)
	}
}
