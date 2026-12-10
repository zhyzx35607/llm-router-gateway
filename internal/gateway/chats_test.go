package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zhyzx35607/llm-router-gateway/gateway/chat_workspace"
)

func TestChatWorkspaceAPIReopensSavedConversation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "chats.json")
	store, err := chat_workspace.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	config := testConfig("http://127.0.0.1:1", "")
	config.ChatStore = store
	server := httptest.NewServer(New(config))
	defer server.Close()

	createdResponse, err := http.Post(server.URL+"/dashboard/api/chats", "application/json", strings.NewReader(`{"title":"New chat","system_instruction":"Be concise","model":"local","router_preset":"balanced","messages":[{"role":"user","content":"hello"},{"role":"assistant","content":"hi","model":"local"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	var created chat_workspace.Conversation
	if createdResponse.StatusCode != http.StatusCreated {
		t.Fatalf("create status = %d", createdResponse.StatusCode)
	}
	if err := json.NewDecoder(createdResponse.Body).Decode(&created); err != nil {
		createdResponse.Body.Close()
		t.Fatal(err)
	}
	createdResponse.Body.Close()
	if created.ID == "" || len(created.Messages) != 2 || created.RouterPreset != "balanced" {
		t.Fatalf("created conversation = %+v", created)
	}

	updateBody := `{"title":"Renamed chat","system_instruction":"Answer with detail","model":"local","router_preset":"coding","messages":[{"role":"user","content":"hello"},{"role":"assistant","content":"hi","model":"local"},{"role":"user","content":"continue"}]}`
	updatedResponse, err := http.NewRequest(http.MethodPut, server.URL+"/dashboard/api/chats/"+created.ID, strings.NewReader(updateBody))
	if err != nil {
		t.Fatal(err)
	}
	updatedResponse.Header.Set("Content-Type", "application/json")
	result, err := http.DefaultClient.Do(updatedResponse)
	if err != nil {
		t.Fatal(err)
	}
	result.Body.Close()
	if result.StatusCode != http.StatusOK {
		t.Fatalf("update status = %d", result.StatusCode)
	}

	config.ChatStore, err = chat_workspace.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	reopened := httptest.NewServer(New(config))
	defer reopened.Close()
	getResponse, err := http.Get(reopened.URL + "/dashboard/api/chats/" + created.ID)
	if err != nil {
		t.Fatal(err)
	}
	var saved chat_workspace.Conversation
	if err := json.NewDecoder(getResponse.Body).Decode(&saved); err != nil {
		getResponse.Body.Close()
		t.Fatal(err)
	}
	getResponse.Body.Close()
	if getResponse.StatusCode != http.StatusOK || saved.Title != "Renamed chat" || saved.SystemInstruction != "Answer with detail" || saved.RouterPreset != "coding" || len(saved.Messages) != 3 {
		t.Fatalf("reopened conversation = %+v, status=%d", saved, getResponse.StatusCode)
	}
	markdownResponse, err := http.Get(reopened.URL + "/dashboard/api/chats/" + created.ID + "/export?format=markdown")
	if err != nil {
		t.Fatal(err)
	}
	markdown, err := io.ReadAll(markdownResponse.Body)
	markdownResponse.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if markdownResponse.StatusCode != http.StatusOK || !strings.Contains(markdownResponse.Header.Get("Content-Disposition"), "conversation.md") || !strings.Contains(string(markdown), "Assistant · local") {
		t.Fatalf("markdown export = status %d, headers %v, body %q", markdownResponse.StatusCode, markdownResponse.Header, markdown)
	}
	jsonResponse, err := http.Get(reopened.URL + "/dashboard/api/chats/" + created.ID + "/export?format=json")
	if err != nil {
		t.Fatal(err)
	}
	var exported chat_workspace.Conversation
	if err := json.NewDecoder(jsonResponse.Body).Decode(&exported); err != nil {
		jsonResponse.Body.Close()
		t.Fatal(err)
	}
	jsonResponse.Body.Close()
	if jsonResponse.StatusCode != http.StatusOK || !strings.Contains(jsonResponse.Header.Get("Content-Disposition"), "conversation.json") || exported.Title != saved.Title || len(exported.Messages) != len(saved.Messages) {
		t.Fatalf("json export = status %d, conversation %+v", jsonResponse.StatusCode, exported)
	}

	listResponse, err := http.Get(reopened.URL + "/dashboard/api/chats")
	if err != nil {
		t.Fatal(err)
	}
	var listed struct {
		Chats []chatSummary `json:"chats"`
	}
	if err := json.NewDecoder(listResponse.Body).Decode(&listed); err != nil {
		listResponse.Body.Close()
		t.Fatal(err)
	}
	listResponse.Body.Close()
	if len(listed.Chats) != 1 || listed.Chats[0].ID != created.ID {
		t.Fatalf("conversation list = %+v", listed.Chats)
	}

	deleteRequest, err := http.NewRequest(http.MethodDelete, reopened.URL+"/dashboard/api/chats/"+created.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	deleteResponse, err := http.DefaultClient.Do(deleteRequest)
	if err != nil {
		t.Fatal(err)
	}
	deleteResponse.Body.Close()
	if deleteResponse.StatusCode != http.StatusOK {
		t.Fatalf("delete status = %d", deleteResponse.StatusCode)
	}
}
