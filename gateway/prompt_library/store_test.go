package prompt_library

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestTemplatePersistenceRenderAndDelete(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prompt-library.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	created, err := store.Create(Template{
		Name:         "摘要测试",
		Description:  "面向指定读者的摘要",
		SystemPrompt: "你是 {{role}}，写作风格为 {{tone}}。",
		UserPrompt:   "为 {{audience}} 总结以下内容：{{source}}\n主题：{{主题}}",
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"role", "tone", "audience", "source", "主题"}; !reflect.DeepEqual(created.Variables, want) {
		t.Fatalf("variables = %#v, want %#v", created.Variables, want)
	}
	system, user, err := Render(created.SystemPrompt, created.UserPrompt, map[string]string{
		"role": "助手", "tone": "简洁", "audience": "新员工", "source": "资料内容", "主题": "中文占位符",
	})
	if err != nil {
		t.Fatal(err)
	}
	if system != "你是 助手，写作风格为 简洁。" || user != "为 新员工 总结以下内容：资料内容\n主题：中文占位符" {
		t.Fatalf("rendered prompts = %q / %q", system, user)
	}
	if _, _, err := Render(created.SystemPrompt, created.UserPrompt, map[string]string{"role": "助手"}); err == nil {
		t.Fatal("缺少变量时应返回错误")
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	loaded, exists := reopened.Get(created.ID)
	if !exists || loaded.UserPrompt != created.UserPrompt || !reflect.DeepEqual(loaded.Variables, created.Variables) {
		t.Fatalf("reloaded template = %#v, exists=%v", loaded, exists)
	}
	loaded.Description = "已更新用途"
	updated, err := reopened.Update(loaded.ID, loaded)
	if err != nil {
		t.Fatal(err)
	}
	reopened, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	loaded, exists = reopened.Get(created.ID)
	if !exists || loaded.Description != updated.Description {
		t.Fatalf("updated template after reopening = %#v, exists=%v", loaded, exists)
	}
	if err := reopened.Delete(created.ID); err != nil {
		t.Fatal(err)
	}
	reopened, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := reopened.Get(created.ID); exists {
		t.Fatal("deleted template remained after reopening")
	}
	if err := reopened.Delete(created.ID); err != ErrNotFound {
		t.Fatalf("delete missing template error = %v, want ErrNotFound", err)
	}
}
