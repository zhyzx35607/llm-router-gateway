package gateway

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

type requestHistoryResponse struct {
	Requests []RequestRecord `json:"requests"`
	Count    int             `json:"count"`
}

func TestRequestHistoryFiltersDetailsAndRedactsSecrets(t *testing.T) {
	const (
		providerSecret = "history-provider-api-key"
		callerSecret   = "history-caller-auth-token"
		promptSecret   = "history-prompt-secret"
	)

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode upstream request: %v", err)
			return
		}
		if len(request.Messages) == 0 {
			t.Error("upstream request has no messages")
			return
		}
		if strings.Contains(request.Messages[0].Content, "force failure") {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = fmt.Fprintf(w, `{"error":{"message":"upstream failure %s"}}`, providerSecret)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"choices":[{"message":{"content":"history success"}}],"usage":{"prompt_tokens":4,"completion_tokens":2,"total_tokens":6}}`)
	}))
	defer upstream.Close()

	server := httptest.NewServer(New(testConfig(upstream.URL, providerSecret)))
	defer server.Close()

	success := postRequestHistoryChat(t, server.URL, `{"model":"local","messages":[{"role":"user","content":"`+promptSecret+`"}]}`, callerSecret)
	if success.StatusCode != http.StatusOK {
		t.Fatalf("successful chat request = %d %s", success.StatusCode, success.Body)
	}
	if success.RequestID == "" {
		t.Fatal("successful chat request did not return a request ID")
	}

	failure := postRequestHistoryChat(t, server.URL, `{"model":"local","messages":[{"role":"user","content":"force failure"}]}`, callerSecret)
	if failure.StatusCode != http.StatusInternalServerError {
		t.Fatalf("failed chat request = %d %s", failure.StatusCode, failure.Body)
	}
	if failure.RequestID == "" || failure.RequestID == success.RequestID {
		t.Fatalf("failed chat request ID = %q, success ID = %q", failure.RequestID, success.RequestID)
	}

	all := getRequestHistory(t, server.URL, url.Values{"range": {"all"}})
	if all.Count != 2 || len(all.Requests) != 2 {
		t.Fatalf("all request history count = %d, records = %d", all.Count, len(all.Requests))
	}
	byID := make(map[string]RequestRecord, len(all.Requests))
	for _, record := range all.Requests {
		byID[record.ID] = record
	}
	successRecord, successOK := byID[success.RequestID]
	failureRecord, failureOK := byID[failure.RequestID]
	if !successOK || !failureOK {
		t.Fatalf("history does not contain both response IDs: %+v", all.Requests)
	}
	if successRecord.Status != "completed" || successRecord.StatusCode != http.StatusOK || successRecord.Model != "local" || successRecord.Provider != "test-upstream" || successRecord.UpstreamModel != "upstream-model" || successRecord.Content != "history success" {
		t.Fatalf("successful history record = %+v", successRecord)
	}
	if successRecord.Usage == nil || successRecord.Usage.TotalTokens != 6 || len(successRecord.Attempts) != 1 {
		t.Fatalf("successful history usage or attempts = %+v", successRecord)
	}
	if failureRecord.Status != "failed" || failureRecord.StatusCode != http.StatusInternalServerError || failureRecord.Model != "local" || failureRecord.Provider != "test-upstream" || len(failureRecord.Attempts) != 1 {
		t.Fatalf("failed history record = %+v", failureRecord)
	}

	listBody := mustReadRequestHistoryBody(t, server.URL+"/api/requests?range=all")
	if strings.Contains(string(listBody), providerSecret) || strings.Contains(string(listBody), callerSecret) || strings.Contains(string(listBody), promptSecret) || strings.Contains(string(listBody), "replay_request") {
		t.Fatalf("request history list leaked sensitive data or replay inputs: %s", listBody)
	}

	createdAt, err := time.Parse(time.RFC3339Nano, successRecord.CreatedAt)
	if err != nil {
		t.Fatalf("parse successful record timestamp %q: %v", successRecord.CreatedAt, err)
	}
	date := createdAt.Format("2006-01-02")
	for name, query := range map[string]url.Values{
		"RFC3339 bounds": {
			"from": {createdAt.Add(-time.Hour).Format(time.RFC3339Nano)},
			"to":   {createdAt.Add(time.Hour).Format(time.RFC3339Nano)},
		},
		"date bounds": {
			"from": {date},
			"to":   {date},
		},
	} {
		filtered := getRequestHistory(t, server.URL, query)
		if filtered.Count != 2 || len(filtered.Requests) != 2 {
			t.Errorf("%s history count = %d, records = %d", name, filtered.Count, len(filtered.Requests))
		}
	}

	providerFiltered := getRequestHistory(t, server.URL, url.Values{"upstream": {"test-upstream"}})
	if providerFiltered.Count != 2 || len(providerFiltered.Requests) != 2 {
		t.Fatalf("provider-filtered history = %+v", providerFiltered)
	}
	displayedUpstream := successRecord.Upstream
	displayedFiltered := getRequestHistory(t, server.URL, url.Values{"upstream": {displayedUpstream}})
	if displayedFiltered.Count != 2 || len(displayedFiltered.Requests) != 2 {
		t.Fatalf("displayed-upstream-filtered history = %+v", displayedFiltered)
	}

	for name, status := range map[string]string{"success": "completed", "completed": "completed", "failure": "failed", "failed": "failed"} {
		filtered := getRequestHistory(t, server.URL, url.Values{"status": {name}})
		if filtered.Count != 1 || len(filtered.Requests) != 1 || filtered.Requests[0].Status != status {
			t.Errorf("status=%s history = %+v", name, filtered)
		}
	}

	exact := getRequestHistory(t, server.URL, url.Values{"request_id": {failure.RequestID}})
	if exact.Count != 1 || len(exact.Requests) != 1 || exact.Requests[0].ID != failure.RequestID {
		t.Fatalf("exact request_id history = %+v", exact)
	}

	detailResponse, err := http.Get(server.URL + "/api/requests/" + success.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	detailBody, readErr := io.ReadAll(detailResponse.Body)
	detailResponse.Body.Close()
	if readErr != nil {
		t.Fatal(readErr)
	}
	if detailResponse.StatusCode != http.StatusOK {
		t.Fatalf("request detail status = %d: %s", detailResponse.StatusCode, detailBody)
	}
	var detail struct {
		Request       RequestRecord   `json:"request"`
		ReplayRequest json.RawMessage `json:"replay_request"`
	}
	if err := json.Unmarshal(detailBody, &detail); err != nil {
		t.Fatalf("decode request detail: %v", err)
	}
	if detail.Request.ID != successRecord.ID || detail.Request.Status != successRecord.Status || detail.Request.StatusCode != successRecord.StatusCode || detail.Request.Provider != successRecord.Provider || detail.Request.Upstream != successRecord.Upstream {
		t.Fatalf("request detail does not match list record: detail=%+v list=%+v", detail.Request, successRecord)
	}
	if len(detail.ReplayRequest) == 0 || string(detail.ReplayRequest) == "null" || !strings.Contains(string(detail.ReplayRequest), promptSecret) {
		t.Fatalf("request detail did not include replay input: %s", detailBody)
	}
	if strings.Contains(string(detailBody), providerSecret) || strings.Contains(string(detailBody), callerSecret) {
		t.Fatalf("request detail leaked credentials: %s", detailBody)
	}
}

type requestHistoryChatResponse struct {
	StatusCode int
	Body       string
	RequestID  string
}

func postRequestHistoryChat(t *testing.T, serverURL, body, callerSecret string) requestHistoryChatResponse {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, serverURL+"/v1/chat/completions", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+callerSecret)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	responseBody, readErr := io.ReadAll(response.Body)
	response.Body.Close()
	if readErr != nil {
		t.Fatal(readErr)
	}
	return requestHistoryChatResponse{
		StatusCode: response.StatusCode,
		Body:       string(responseBody),
		RequestID:  response.Header.Get("X-LLM-Router-Request-ID"),
	}
}

func getRequestHistory(t *testing.T, serverURL string, query url.Values) requestHistoryResponse {
	t.Helper()
	return decodeRequestHistory(t, mustReadRequestHistoryBody(t, serverURL+"/api/requests?"+query.Encode()))
}

func mustReadRequestHistoryBody(t *testing.T, endpoint string) []byte {
	t.Helper()
	response, err := http.Get(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	body, readErr := io.ReadAll(response.Body)
	response.Body.Close()
	if readErr != nil {
		t.Fatal(readErr)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("request history status = %d: %s", response.StatusCode, body)
	}
	return body
}

func decodeRequestHistory(t *testing.T, body []byte) requestHistoryResponse {
	t.Helper()
	var result requestHistoryResponse
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatalf("decode request history: %v", err)
	}
	return result
}
