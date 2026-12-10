package gateway

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/zhyzx35607/llm-router-gateway/gateway/chat_workspace"
)

const chatsPath = "/dashboard/api/chats"

type chatSummary struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Model     string `json:"model"`
	UpdatedAt string `json:"updated_at"`
}

type chatInput struct {
	Title             string                   `json:"title"`
	SystemInstruction string                   `json:"system_instruction"`
	Model             string                   `json:"model"`
	RouterPreset      string                   `json:"router_preset,omitempty"`
	Messages          []chat_workspace.Message `json:"messages"`
}

func (g *Gateway) handleChats(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == chatsPath {
		switch r.Method {
		case http.MethodGet:
			chats := g.chats.List()
			summaries := make([]chatSummary, 0, len(chats))
			for _, chat := range chats {
				summaries = append(summaries, chatSummary{ID: chat.ID, Title: chat.Title, Model: chat.Model, UpdatedAt: chat.UpdatedAt})
			}
			writeJSON(w, http.StatusOK, map[string]any{"chats": summaries})
		case http.MethodPost:
			input, err := decodeChatInput(w, r)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			chat, err := g.chats.Create(input.conversation())
			if err != nil {
				writeChatStoreError(w, err)
				return
			}
			writeJSON(w, http.StatusCreated, chat)
		default:
			w.Header().Set("Allow", "GET, POST")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
		return
	}

	path := strings.TrimPrefix(r.URL.Path, chatsPath+"/")
	parts := strings.Split(path, "/")
	if len(parts) == 2 && parts[0] != "" && parts[1] == "export" {
		g.handleChatExport(w, r, parts[0])
		return
	}
	if len(parts) != 1 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	id := parts[0]
	switch r.Method {
	case http.MethodGet:
		chat, exists := g.chats.Get(id)
		if !exists {
			writeChatNotFound(w)
			return
		}
		writeJSON(w, http.StatusOK, chat)
	case http.MethodPut:
		input, err := decodeChatInput(w, r)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		chat, err := g.chats.Update(id, input.conversation())
		if err != nil {
			writeChatStoreError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, chat)
	case http.MethodDelete:
		if err := g.chats.Delete(id); err != nil {
			writeChatStoreError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{})
	default:
		w.Header().Set("Allow", "GET, PUT, DELETE")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (g *Gateway) handleChatExport(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	chat, exists := g.chats.Get(id)
	if !exists {
		writeChatNotFound(w)
		return
	}
	switch r.URL.Query().Get("format") {
	case "json":
		data, err := json.MarshalIndent(chat, "", "  ")
		if err != nil {
			http.Error(w, "could not encode conversation", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename=\"conversation.json\"")
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintln(w, string(data))
	case "markdown":
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename=\"conversation.md\"")
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprint(w, chatMarkdown(chat))
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "format must be markdown or json"})
	}
}

func chatMarkdown(chat chat_workspace.Conversation) string {
	var output strings.Builder
	fmt.Fprintf(&output, "# %s\n\n", chat.Title)
	if chat.SystemInstruction != "" {
		fmt.Fprintf(&output, "## System instruction\n\n%s\n\n", chat.SystemInstruction)
	}
	for _, message := range chat.Messages {
		label := "You"
		if message.Role == "assistant" {
			label = "Assistant"
		}
		if message.Model != "" {
			label += " · " + message.Model
		}
		fmt.Fprintf(&output, "## %s\n\n%s\n\n", label, message.Content)
	}
	return output.String()
}

func decodeChatInput(w http.ResponseWriter, r *http.Request) (chatInput, error) {
	var input chatInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20)).Decode(&input); err != nil {
		return chatInput{}, errors.New("invalid request body")
	}
	return input, nil
}

func (input chatInput) conversation() chat_workspace.Conversation {
	return chat_workspace.Conversation{
		Title: input.Title, SystemInstruction: input.SystemInstruction,
		Model: input.Model, RouterPreset: input.RouterPreset, Messages: input.Messages,
	}
}

func writeChatNotFound(w http.ResponseWriter) {
	writeJSON(w, http.StatusNotFound, map[string]string{"error": chat_workspace.ErrNotFound.Error()})
}

func writeChatStoreError(w http.ResponseWriter, err error) {
	if errors.Is(err, chat_workspace.ErrNotFound) {
		writeChatNotFound(w)
		return
	}
	status := http.StatusInternalServerError
	if errors.Is(err, chat_workspace.ErrInvalid) {
		status = http.StatusBadRequest
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
