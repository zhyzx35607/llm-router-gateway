package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zhyzx35607/llm-router-gateway/gateway/chat_sessions"
)

func TestChatSessionsAPIReopensConversation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sessions.json")
	store, err := chat_sessions.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	config := testConfig("http://127.0.0.1:1", "")
	config.ChatSessionStore = store
	server := httptest.NewServer(New(config))
	defer server.Close()

	response, err := http.Post(server.URL+chatSessionsPath, "application/json", strings.NewReader(`{"title":"测试会话","model":"local","provider":"test-provider","messages":[{"role":"user","content":"你好"},{"role":"assistant","content":"你好","model":"local","upstream_model":"actual-model","provider":"test-provider","latency_ms":31,"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	var created chat_sessions.Session
	if response.StatusCode != http.StatusCreated || json.NewDecoder(response.Body).Decode(&created) != nil {
		response.Body.Close()
		t.Fatalf("创建会话失败，状态码 %d", response.StatusCode)
	}
	response.Body.Close()
	if created.ID == "" || created.Provider != "test-provider" || len(created.Messages) != 2 || created.Messages[1].UpstreamModel != "actual-model" || created.Messages[1].Usage.TotalTokens != 5 {
		t.Fatalf("创建的会话信息不完整：%+v", created)
	}

	updateBody := `{"title":"已重命名","model":"second","provider":"next-provider","messages":[{"role":"user","content":"你好"},{"role":"assistant","content":"你好","model":"local","upstream_model":"actual-model","provider":"test-provider","latency_ms":31,"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}},{"role":"user","content":"继续"}]}`
	request, err := http.NewRequest(http.MethodPut, server.URL+chatSessionsPath+"/"+created.ID, strings.NewReader(updateBody))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	updatedResponse, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	updatedResponse.Body.Close()
	if updatedResponse.StatusCode != http.StatusOK {
		t.Fatalf("更新会话状态码 = %d", updatedResponse.StatusCode)
	}

	reopenedStore, err := chat_sessions.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	config.ChatSessionStore = reopenedStore
	reopened := httptest.NewServer(New(config))
	defer reopened.Close()
	getResponse, err := http.Get(reopened.URL + chatSessionsPath + "/" + created.ID)
	if err != nil {
		t.Fatal(err)
	}
	var saved chat_sessions.Session
	if getResponse.StatusCode != http.StatusOK || json.NewDecoder(getResponse.Body).Decode(&saved) != nil {
		getResponse.Body.Close()
		t.Fatalf("恢复会话失败，状态码 %d", getResponse.StatusCode)
	}
	getResponse.Body.Close()
	if saved.Title != "已重命名" || saved.Model != "second" || saved.Provider != "next-provider" || len(saved.Messages) != 3 || saved.Messages[1].Usage.TotalTokens != 5 {
		t.Fatalf("恢复的会话内容不完整：%+v", saved)
	}

	deleteRequest, err := http.NewRequest(http.MethodDelete, reopened.URL+chatSessionsPath+"/"+created.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	deleteResponse, err := http.DefaultClient.Do(deleteRequest)
	if err != nil {
		t.Fatal(err)
	}
	deleteResponse.Body.Close()
	if deleteResponse.StatusCode != http.StatusOK || len(reopenedStore.List()) != 0 {
		t.Fatalf("删除会话失败，状态码 %d", deleteResponse.StatusCode)
	}
}
