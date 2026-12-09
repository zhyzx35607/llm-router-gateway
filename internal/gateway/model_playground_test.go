package gateway

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestModelPlaygroundStreamsSelectedConfiguredModelsAndRecordsUsage(t *testing.T) {
	const prompt = "请用两句话说明向量数据库的用途。"
	firstKey, secondKey := "first-playground-key", "second-playground-key"
	firstProvider, secondProvider := "first-provider", "second-provider"
	firstUpstream, secondUpstream := "first-upstream-model", "second-upstream-model"
	firstChunks := make(chan string, 2)
	continueStreams := make(chan struct{}, 2)

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Model    string `json:"model"`
			Stream   bool   `json:"stream"`
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
			StreamOptions struct {
				IncludeUsage bool `json:"include_usage"`
			} `json:"stream_options"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			t.Errorf("decode upstream request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		keyByModel := map[string]string{firstUpstream: firstKey, secondUpstream: secondKey}
		if input.Model != firstUpstream && input.Model != secondUpstream {
			t.Errorf("upstream model = %q", input.Model)
		}
		if r.Header.Get("Authorization") != "Bearer "+keyByModel[input.Model] {
			t.Errorf("model %q authorization = %q", input.Model, r.Header.Get("Authorization"))
		}
		if !input.Stream || !input.StreamOptions.IncludeUsage || len(input.Messages) != 1 ||
			input.Messages[0].Role != "user" || input.Messages[0].Content != prompt {
			t.Errorf("playground upstream request = %+v", input)
		}

		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)
		firstAnswer, secondAnswer := "第一段回答。", "第二段回答。"
		if input.Model == secondUpstream {
			firstAnswer, secondAnswer = "另一模型的第一段。", "另一模型的第二段。"
		}
		_, _ = fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\n", firstAnswer)
		flusher.Flush()
		firstChunks <- input.Model
		select {
		case <-continueStreams:
		case <-r.Context().Done():
			return
		}
		_, _ = fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\n", secondAnswer)
		_, _ = io.WriteString(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":5,\"completion_tokens\":4,\"total_tokens\":9}}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
		flusher.Flush()
	}))
	defer upstream.Close()

	config := Config{Providers: []Provider{
		{Name: firstProvider, BaseURL: upstream.URL + "/v1", APIKey: firstKey, Models: []ModelConfig{{
			Alias: "shared", Model: firstUpstream, InputCostPer1KTokens: costRate(0.1), OutputCostPer1KTokens: costRate(0.2),
		}}},
		{Name: secondProvider, BaseURL: upstream.URL + "/v1", APIKey: secondKey, Models: []ModelConfig{{
			Alias: "shared", Model: secondUpstream, InputCostPer1KTokens: costRate(0.1), OutputCostPer1KTokens: costRate(0.2),
		}}},
	}}
	server := httptest.NewServer(New(config))
	defer server.Close()

	selected := []struct {
		provider string
		model    string
		first    string
		second   string
	}{
		{firstProvider, firstUpstream, "第一段回答。", "第二段回答。"},
		{secondProvider, secondUpstream, "另一模型的第一段。", "另一模型的第二段。"},
	}
	client := &http.Client{Timeout: 5 * time.Second}
	for _, model := range selected {
		request, err := http.NewRequest(http.MethodPost, server.URL+"/v1/chat/completions", strings.NewReader(
			fmt.Sprintf(`{"model":"shared","messages":[{"role":"user","content":%q}],"stream":true}`, prompt),
		))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("X-Router-Provider", model.provider)
		response, err := client.Do(request)
		if err != nil {
			t.Fatalf("stream from provider %q: %v", model.provider, err)
		}
		if response.StatusCode != http.StatusOK || !strings.HasPrefix(response.Header.Get("Content-Type"), "text/event-stream") {
			response.Body.Close()
			t.Fatalf("provider %q stream status/content type = %d %q", model.provider, response.StatusCode, response.Header.Get("Content-Type"))
		}
		reader := bufio.NewReader(response.Body)
		firstEvent, err := reader.ReadString('\n')
		if err != nil || !strings.Contains(firstEvent, model.first) {
			response.Body.Close()
			t.Fatalf("provider %q first streamed answer = %q, error %v", model.provider, firstEvent, err)
		}
		if got := <-firstChunks; got != model.model {
			response.Body.Close()
			t.Fatalf("provider %q was routed to %q", model.provider, got)
		}
		continueStreams <- struct{}{}
		tail, err := io.ReadAll(reader)
		response.Body.Close()
		if err != nil {
			t.Fatalf("read provider %q stream: %v", model.provider, err)
		}
		if !strings.Contains(string(tail), model.second) || !strings.Contains(string(tail), `"total_tokens":9`) || !strings.Contains(string(tail), "data: [DONE]") {
			t.Fatalf("provider %q stream tail = %s", model.provider, tail)
		}
	}

	response, err := http.Get(server.URL + "/api/requests?range=all")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var history struct {
		Requests []RequestRecord `json:"requests"`
	}
	if err := json.NewDecoder(response.Body).Decode(&history); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK || len(history.Requests) != 2 {
		t.Fatalf("playground request history status=%d records=%+v", response.StatusCode, history.Requests)
	}
	recordsByProvider := make(map[string]RequestRecord, len(history.Requests))
	for _, record := range history.Requests {
		recordsByProvider[record.Provider] = record
	}
	for _, model := range selected {
		record, ok := recordsByProvider[model.provider]
		if !ok || record.Model != "shared" || record.RequestedModel != "shared" || record.UpstreamModel != model.model ||
			record.Content != model.first+model.second || record.Status != "completed" || record.StatusCode != http.StatusOK || record.LatencyMS < 0 {
			t.Fatalf("provider %q request record = %+v", model.provider, record)
		}
		if record.Usage == nil || record.Usage.PromptTokens != 5 || record.Usage.CompletionTokens != 4 || record.Usage.TotalTokens != 9 {
			t.Fatalf("provider %q usage = %+v", model.provider, record.Usage)
		}
		if record.EstimatedCostUSD == nil || *record.EstimatedCostUSD <= 0 {
			t.Fatalf("provider %q estimated cost = %v", model.provider, record.EstimatedCostUSD)
		}
	}
}
