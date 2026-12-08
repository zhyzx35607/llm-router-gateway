package audio_transcription

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlerRelaysAudioAndFallsBack(t *testing.T) {
	var calls int
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/v1/audio/transcriptions" {
			t.Errorf("upstream path = %q", r.URL.Path)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("parse upstream multipart: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			t.Errorf("upstream file missing: %v", err)
		} else {
			defer file.Close()
			audio, _ := io.ReadAll(file)
			if string(audio) != "sample audio" {
				t.Errorf("upstream audio = %q", audio)
			}
		}
		if r.FormValue("model") != "whisper-upstream" || r.FormValue("language") != "zh" {
			t.Errorf("upstream fields = model %q, language %q", r.FormValue("model"), r.FormValue("language"))
		}
		wantKey := "first-key"
		if calls == 2 {
			wantKey = "second-key"
		}
		if r.Header.Get("Authorization") != "Bearer "+wantKey {
			t.Errorf("authorization = %q, want %q", r.Header.Get("Authorization"), wantKey)
		}
		if calls == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = io.WriteString(w, `{"text":"你好"}`)
	}))
	defer upstream.Close()

	var profile string
	handler := NewHandler(func(r *http.Request, alias string) ([]Model, error) {
		profile = r.Header.Get("X-Router-Profile")
		if alias != "whisper" {
			t.Errorf("requested alias = %q", alias)
		}
		return []Model{
			{UpstreamModel: "whisper-upstream", BaseURL: upstream.URL + "/v1", APIKey: "first-key"},
			{UpstreamModel: "whisper-upstream", BaseURL: upstream.URL + "/v1", APIKey: "second-key"},
		}, nil
	}, upstream.Client())

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, transcriptionRequest(t, "whisper", "zh", ""))
	if recorder.Code != http.StatusOK || strings.TrimSpace(recorder.Body.String()) != `{"text":"你好"}` {
		t.Fatalf("response = %d %s", recorder.Code, recorder.Body.String())
	}
	if recorder.Header().Get("Content-Type") != "application/json" {
		t.Errorf("content type = %q", recorder.Header().Get("Content-Type"))
	}
	if calls != 2 || profile != "local" {
		t.Errorf("upstream calls = %d, profile = %q", calls, profile)
	}
}

func TestHandlerRejectsUnsupportedMultipartFields(t *testing.T) {
	handler := NewHandler(func(_ *http.Request, _ string) ([]Model, error) {
		return []Model{{UpstreamModel: "whisper", BaseURL: "http://upstream/v1"}}, nil
	}, nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, transcriptionRequest(t, "whisper", "", "prompt"))
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
}

func transcriptionRequest(t *testing.T, model, language, extraField string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile("file", "sample.wav")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(file, "sample audio")
	_ = writer.WriteField("model", model)
	if language != "" {
		_ = writer.WriteField("language", language)
	}
	if extraField != "" {
		_ = writer.WriteField(extraField, "ignored")
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/v1/audio/transcriptions", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.Header.Set("X-Router-Profile", "local")
	return request
}
