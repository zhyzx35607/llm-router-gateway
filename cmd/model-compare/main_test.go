package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestWriteMarkdownContainsUntrustedTextInFencedBlocks(t *testing.T) {
	prompt := "first line\n## injected heading\n```\nthird line"
	response := "answer\n```\n## injected answer"
	item := result{
		Model:    "model\n## injected model",
		Provider: "provider\n- injected field",
		Route:    "route\n## injected route",
		Response: response,
	}
	errorItem := result{Model: "failed-model", Error: "error\n## injected error\n```"}

	var output bytes.Buffer
	if err := writeMarkdown(&output, prompt, []result{item, errorItem}); err != nil {
		t.Fatalf("write Markdown: %v", err)
	}
	markdown := output.String()
	for _, value := range []string{prompt, response, errorItem.Error} {
		fence := markdownFence(value)
		if !strings.Contains(markdown, fence+"text\n"+value+"\n"+fence) {
			t.Errorf("Markdown does not fence value safely: %q\n%s", value, markdown)
		}
	}
	if strings.Contains(markdown, "## injected model\n") || strings.Contains(markdown, "## injected route\n") {
		t.Fatalf("metadata escaped its inline code span: %s", markdown)
	}
}

func TestMarkdownFenceExceedsEmbeddedBacktickRun(t *testing.T) {
	if got, want := markdownFence("a```b"), "````"; got != want {
		t.Fatalf("markdownFence() = %q, want %q", got, want)
	}
}
