package terminal_chat

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func TestSessionRoundTrip(t *testing.T) {
	directory := t.TempDir()
	want := Session{
		Name:  "notes",
		Model: "cloud",
		Messages: []Message{
			{Role: "user", Content: "Remember this detail."},
			{Role: "assistant", Content: "I will.", Model: "cloud"},
		},
	}
	if err := saveSession(directory, want); err != nil {
		t.Fatal(err)
	}
	got, found, err := loadSession(directory, want.Name)
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatal("saved session was not found")
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("loaded session = %#v, want %#v", got, want)
	}
}

func TestReadCompletionAssemblesStream(t *testing.T) {
	response := strings.Join([]string{
		`data: {"choices":[{"delta":{"content":"The answer "}}]}`,
		`data: {"choices":[{"delta":{"content":"is 42."}}]}`,
		`data: {"choices":[],"usage":{"prompt_tokens":7,"completion_tokens":4,"total_tokens":11}}`,
		"data: [DONE]",
		"",
	}, "\n")
	var output bytes.Buffer
	answer, usage, err := readCompletion(strings.NewReader(response), &output)
	if err != nil {
		t.Fatal(err)
	}
	if answer != "The answer is 42." || output.String() != answer {
		t.Fatalf("answer/output = %q/%q", answer, output.String())
	}
	if usage == nil || usage.PromptTokens != 7 || usage.CompletionTokens != 4 || usage.TotalTokens != 11 {
		t.Fatalf("usage = %#v", usage)
	}
}
