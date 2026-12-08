package speech_generation

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlerRelaysMP3AndUsesConfiguredUpstream(t *testing.T) {
	wantAudio := []byte("ID3\x03\x00\x00sample mp3 bytes")
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/audio/speech" {
			t.Errorf("upstream path = %q", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer speech-secret" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		var body struct {
			Model          string `json:"model"`
			Input          string `json:"input"`
			Voice          string `json:"voice"`
			ResponseFormat string `json:"response_format"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode upstream request: %v", err)
		}
		if body.Model != "tts-upstream" || body.Input != "你好，世界。" || body.Voice != "coral" || body.ResponseFormat != "mp3" {
			t.Errorf("upstream request = %+v", body)
		}
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write(wantAudio)
	}))
	defer upstream.Close()

	var profile string
	handler := NewHandler(func(r *http.Request, alias string) ([]Model, error) {
		profile = r.Header.Get("X-Router-Profile")
		if alias != "tts" {
			t.Errorf("requested alias = %q", alias)
		}
		return []Model{{UpstreamModel: "tts-upstream", BaseURL: upstream.URL + "/v1", APIKey: "speech-secret"}}, nil
	}, upstream.Client())
	request := httptest.NewRequest(http.MethodPost, "/v1/audio/speech", strings.NewReader(`{"model":"tts","input":"你好，世界。","voice":"coral"}`))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Router-Profile", "local")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK || recorder.Header().Get("Content-Type") != "audio/mpeg" {
		t.Fatalf("response = %d %q", recorder.Code, recorder.Header().Get("Content-Type"))
	}
	if got := recorder.Body.Bytes(); string(got) != string(wantAudio) {
		t.Errorf("response audio = %q, want %q", got, wantAudio)
	}
	if profile != "local" {
		t.Errorf("profile = %q", profile)
	}
}

func TestHandlerRejectsUnsupportedSpeechOptions(t *testing.T) {
	handler := NewHandler(func(_ *http.Request, alias string) ([]Model, error) {
		t.Errorf("resolver called for invalid request model %q", alias)
		return nil, nil
	}, nil)
	for _, body := range []string{
		`{"model":"tts","input":"你好","voice":"unknown"}`,
		`{"model":"tts","input":"你好","voice":"coral","response_format":"wav"}`,
		`{"model":"tts","input":"你好","voice":"coral","speed":1.2}`,
	} {
		request := httptest.NewRequest(http.MethodPost, "/v1/audio/speech", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusBadRequest {
			t.Errorf("request %s returned %d: %s", body, recorder.Code, recorder.Body.String())
		}
	}
}

func TestHandlerRelaysUpstreamError(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":{"message":"voice unavailable"}}`)
	}))
	defer upstream.Close()
	handler := NewHandler(func(_ *http.Request, _ string) ([]Model, error) {
		return []Model{{UpstreamModel: "tts", BaseURL: upstream.URL + "/v1"}}, nil
	}, upstream.Client())
	request := httptest.NewRequest(http.MethodPost, "/v1/audio/speech", strings.NewReader(`{"model":"tts","input":"hello","voice":"alloy"}`))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "voice unavailable") {
		t.Fatalf("response = %d %s", recorder.Code, recorder.Body.String())
	}
}
