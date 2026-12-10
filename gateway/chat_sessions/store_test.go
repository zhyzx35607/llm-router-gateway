package chat_sessions

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestSessionPersistsTurnsAndSupportsCRUD(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sessions.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	usage := &Usage{PromptTokens: 8, CompletionTokens: 12, TotalTokens: 20, CachedTokens: 3}
	created, err := store.Create(Session{
		Title: "行程讨论", Model: "model-a",
		Messages: []Message{
			{Role: "user", Content: "推荐一条路线"},
			{Role: "assistant", Content: "可以从市中心出发。", Model: "model-a", Provider: "provider-a", LatencyMS: 740, Usage: usage},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || created.CreatedAt == "" || created.UpdatedAt == "" {
		t.Fatalf("新建会话缺少元数据: %+v", created)
	}
	usage.TotalTokens = 99
	created.Messages[1].Usage.TotalTokens = 100
	if saved, exists := store.Get(created.ID); !exists || saved.Messages[1].Usage.TotalTokens != 20 {
		t.Fatalf("调用方修改了会话内部状态: %+v, exists=%t", saved, exists)
	}

	store, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	reopened, exists := store.Get(created.ID)
	if !exists || reopened.Model != "model-a" || len(reopened.Messages) != 2 || reopened.Messages[1].LatencyMS != 740 || reopened.Messages[1].Usage.TotalTokens != 20 || reopened.Messages[1].Usage.CachedTokens != 3 {
		t.Fatalf("重开后的会话 = %+v, exists=%t", reopened, exists)
	}

	reopened.Title, reopened.Model = "改名后的讨论", "model-b"
	reopened.Messages = append(reopened.Messages, Message{Role: "user", Content: "再补充交通方式"})
	updated, err := store.Update(created.ID, reopened)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Title != "改名后的讨论" || updated.Model != "model-b" || len(updated.Messages) != 3 || updated.CreatedAt != created.CreatedAt {
		t.Fatalf("更新后的会话 = %+v", updated)
	}

	store, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, exists := store.Get(created.ID); !exists || got.Title != "改名后的讨论" || len(got.Messages) != 3 {
		t.Fatalf("更新未持久化: %+v, exists=%t", got, exists)
	}
	if err := store.Delete(created.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(created.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("重复删除错误 = %v", err)
	}
	store, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := store.Get(created.ID); exists || len(store.List()) != 0 {
		t.Fatal("已删除的会话仍然存在")
	}
}

func TestSessionPersistsExpandedSystemPrompt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sessions.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	created, err := store.Create(Session{Messages: []Message{
		{Role: "system", Content: "你是旅行规划助手，预算为 500 元。"},
		{Role: "user", Content: "请规划两天行程。"},
	}})
	if err != nil {
		t.Fatal(err)
	}

	store, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	saved, exists := store.Get(created.ID)
	if !exists || len(saved.Messages) != 2 || saved.Messages[0].Role != "system" || saved.Messages[0].Content != "你是旅行规划助手，预算为 500 元。" {
		t.Fatalf("展开后的系统提示词未保存在会话中: %+v, exists=%t", saved, exists)
	}
}
