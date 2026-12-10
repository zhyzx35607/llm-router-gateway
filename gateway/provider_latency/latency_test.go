package provider_latency

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCompareMeasuresFirstContentAndTotalTime(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer local-key" {
			t.Errorf("upstream request path/header = %q/%q", r.URL.Path, r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		time.Sleep(40 * time.Millisecond)
		_, _ = fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"hello"}}]}`)
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		time.Sleep(25 * time.Millisecond)
		_, _ = fmt.Fprintln(w, "data: [DONE]")
	}))
	defer upstream.Close()

	results := Compare(context.Background(), upstream.Client(), []Model{{
		ID: "local/answer", Name: "answer", Provider: "local", UpstreamModel: "upstream-answer",
		BaseURL: upstream.URL + "/v1", APIKey: "local-key",
	}}, "say hello", "")
	if len(results) != 1 {
		t.Fatalf("result count = %d", len(results))
	}
	result := results[0]
	if result.Status != "success" || result.StatusCode != http.StatusOK || result.Content != "hello" {
		t.Fatalf("result = %+v", result)
	}
	if result.TTFTMS == nil || *result.TTFTMS < 20 || result.TotalMS < *result.TTFTMS+10 {
		t.Fatalf("timings = TTFT %v, total %dms", result.TTFTMS, result.TotalMS)
	}
}

func TestCompareLeavesTTFTEmptyWhenStreamHasNoText(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintln(w, "data: [DONE]")
	}))
	defer upstream.Close()

	results := Compare(context.Background(), upstream.Client(), []Model{{
		ID: "local/empty", Name: "empty", UpstreamModel: "upstream-empty",
		BaseURL: upstream.URL + "/v1",
	}}, "say hello", "")
	if len(results) != 1 {
		t.Fatalf("result count = %d", len(results))
	}
	result := results[0]
	if result.Status != "success" || result.TTFTMS != nil || result.Content != "" {
		t.Fatalf("result = %+v", result)
	}
}

func TestCompareFailsWhenStreamEndsBeforeDone(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintln(w, `data: {"choices":[{"delta":{"content":"partial"}}]}`)
	}))
	defer upstream.Close()

	results := Compare(context.Background(), upstream.Client(), []Model{{
		ID: "local/truncated", UpstreamModel: "upstream-truncated", BaseURL: upstream.URL + "/v1",
	}}, "say hello", "")
	result := results[0]
	if result.Status != "failed" || result.StatusCode != http.StatusOK || result.Error == "" || result.Content != "partial" {
		t.Fatalf("result = %+v", result)
	}
}

func TestComparePropagatesContextCancellation(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
		_, _ = fmt.Fprintln(w, `data: [DONE]`)
	}))
	defer upstream.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	resultsDone := make(chan []Result, 1)
	go func() {
		resultsDone <- Compare(ctx, upstream.Client(), []Model{{
			ID: "local/cancelled", UpstreamModel: "upstream-cancelled", BaseURL: upstream.URL + "/v1",
		}}, "say hello", "")
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("upstream request did not start")
	}
	cancel()
	close(release)
	select {
	case results := <-resultsDone:
		if results[0].Status != "failed" || results[0].StatusCode != 0 {
			t.Fatalf("result = %+v", results[0])
		}
	case <-time.After(time.Second):
		t.Fatal("request did not stop after cancellation")
	}
}
