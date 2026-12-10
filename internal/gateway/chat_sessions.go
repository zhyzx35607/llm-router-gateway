package gateway

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/zhyzx35607/llm-router-gateway/gateway/chat_sessions"
)

const chatSessionsPath = "/dashboard/api/chat-sessions"

type chatSessionInput struct {
	Title    string                  `json:"title"`
	Model    string                  `json:"model"`
	Provider string                  `json:"provider"`
	Messages []chat_sessions.Message `json:"messages"`
}

func (g *Gateway) handleChatSessions(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == chatSessionsPath {
		switch r.Method {
		case http.MethodGet:
			sessions := g.chatSessions.List()
			summaries := make([]chatSessionSummary, 0, len(sessions))
			for _, session := range sessions {
				summaries = append(summaries, chatSessionSummary{
					ID: session.ID, Title: session.Title, Model: session.Model, Provider: session.Provider, UpdatedAt: session.UpdatedAt,
				})
			}
			writeJSON(w, http.StatusOK, map[string]any{"sessions": summaries})
		case http.MethodPost:
			input, err := decodeChatSessionInput(w, r)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			session, err := g.chatSessions.Create(input.session())
			if err != nil {
				writeChatSessionStoreError(w, err)
				return
			}
			writeJSON(w, http.StatusCreated, session)
		default:
			w.Header().Set("Allow", "GET, POST")
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不受支持"})
		}
		return
	}

	id := strings.TrimPrefix(r.URL.Path, chatSessionsPath+"/")
	if id == "" || strings.Contains(id, "/") {
		http.NotFound(w, r)
		return
	}
	switch r.Method {
	case http.MethodGet:
		session, exists := g.chatSessions.Get(id)
		if !exists {
			writeChatSessionNotFound(w)
			return
		}
		writeJSON(w, http.StatusOK, session)
	case http.MethodPut:
		input, err := decodeChatSessionInput(w, r)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		session, err := g.chatSessions.Update(id, input.session())
		if err != nil {
			writeChatSessionStoreError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, session)
	case http.MethodDelete:
		if err := g.chatSessions.Delete(id); err != nil {
			writeChatSessionStoreError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{})
	default:
		w.Header().Set("Allow", "GET, PUT, DELETE")
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不受支持"})
	}
}

type chatSessionSummary struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Model     string `json:"model,omitempty"`
	Provider  string `json:"provider,omitempty"`
	UpdatedAt string `json:"updated_at"`
}

func decodeChatSessionInput(w http.ResponseWriter, r *http.Request) (chatSessionInput, error) {
	var input chatSessionInput
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20))
	if err := decoder.Decode(&input); err != nil {
		return chatSessionInput{}, errors.New("请求内容无效")
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return chatSessionInput{}, errors.New("请求内容无效")
	}
	return input, nil
}

func (input chatSessionInput) session() chat_sessions.Session {
	return chat_sessions.Session{Title: input.Title, Model: input.Model, Provider: input.Provider, Messages: input.Messages}
}

func writeChatSessionNotFound(w http.ResponseWriter) {
	writeJSON(w, http.StatusNotFound, map[string]string{"error": chat_sessions.ErrNotFound.Error()})
}

func writeChatSessionStoreError(w http.ResponseWriter, err error) {
	if errors.Is(err, chat_sessions.ErrNotFound) {
		writeChatSessionNotFound(w)
		return
	}
	status := http.StatusInternalServerError
	if errors.Is(err, chat_sessions.ErrInvalid) {
		status = http.StatusBadRequest
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
