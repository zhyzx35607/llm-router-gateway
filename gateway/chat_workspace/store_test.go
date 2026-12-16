package chat_workspace

import (
	"path/filepath"
	"testing"
)

func TestConversationSurvivesReopenAndCanBeUpdatedAndDeleted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "chats.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	created, err := store.Create(Conversation{
		Title: "First chat", SystemInstruction: "Be concise", Model: "local",
		Messages: []Message{
			{Role: "user", Content: "hello"},
			{
				Role: "assistant", Content: "hi", Model: "local", RouteModel: "local", Provider: "test-provider",
				UpstreamModel: "actual-model", LatencyMS: 31, Usage: map[string]any{"total_tokens": float64(5)},
				RouteAttempts:        []RouteAttempt{{Attempt: 1, Model: "local", Upstream: "test-provider", Result: "success", DurationMS: 31}},
				RouteAttemptsAtStart: true, CompletionStatus: "complete",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || created.CreatedAt == "" || created.UpdatedAt == "" {
		t.Fatalf("conversation metadata = %+v", created)
	}

	store, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	reopened, exists := store.Get(created.ID)
	if !exists || reopened.Title != "First chat" || len(reopened.Messages) != 2 || reopened.Messages[1].Model != "local" ||
		reopened.Messages[1].UpstreamModel != "actual-model" || reopened.Messages[1].CompletionStatus != "complete" ||
		len(reopened.Messages[1].RouteAttempts) != 1 || reopened.Messages[1].Usage["total_tokens"] != float64(5) {
		t.Fatalf("reopened conversation = %+v, exists=%t", reopened, exists)
	}
	updated, err := store.Update(created.ID, Conversation{
		Title: "Renamed", SystemInstruction: "Be brief", Model: "other",
		Messages: append(reopened.Messages, Message{Role: "user", Content: "next"}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Title != "Renamed" || updated.Model != "other" || updated.CreatedAt != created.CreatedAt || len(updated.Messages) != 3 {
		t.Fatalf("updated conversation = %+v", updated)
	}

	store, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	reopened, exists = store.Get(created.ID)
	if !exists || reopened.Title != "Renamed" || reopened.SystemInstruction != "Be brief" || reopened.Model != "other" {
		t.Fatalf("updated conversation did not survive reopen: %+v, exists=%t", reopened, exists)
	}
	if err := store.Delete(created.ID); err != nil {
		t.Fatal(err)
	}
	store, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := store.Get(created.ID); exists || len(store.List()) != 0 {
		t.Fatal("deleted conversation remained in persisted workspace")
	}
}
