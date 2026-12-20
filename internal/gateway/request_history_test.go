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

func TestRequestHistoryDateAndUpstreamFilters(t *testing.T) {
	gateway := New(Config{})
	gateway.recent = []RequestRecord{
		{ID: "request-alpha", CreatedAt: "2024-05-10T10:00:00Z", Provider: "provider-alpha", Upstream: "provider-alpha (alpha.example/v1)"},
		{ID: "request-beta", CreatedAt: "2024-05-10T12:00:00Z", Provider: "provider-beta", Upstream: "provider-beta (beta.example/v1)"},
		{ID: "request-gamma", CreatedAt: "2024-05-11T00:00:00Z", Provider: "provider-gamma", Upstream: "provider-gamma (gamma.example/v1)"},
	}
	server := httptest.NewServer(gateway)
	defer server.Close()

	assertIDs := func(name string, query url.Values, expected ...string) {
		t.Helper()
		query.Set("range", "all")
		history := getRequestHistory(t, server.URL, query)
		actual := make(map[string]bool, len(history.Requests))
		for _, request := range history.Requests {
			actual[request.ID] = true
		}
		if history.Count != len(expected) || len(actual) != len(expected) {
			t.Fatalf("%s history count = %d, records = %v; want %v", name, history.Count, actual, expected)
		}
		for _, id := range expected {
			if !actual[id] {
				t.Errorf("%s history missing %q: %v", name, id, actual)
			}
		}
	}

	assertIDs("inclusive date bounds", url.Values{
		"from": {"2024-05-10"},
		"to":   {"2024-05-10"},
	}, "request-alpha", "request-beta")
	assertIDs("inclusive RFC3339 bounds", url.Values{
		"from": {"2024-05-10T10:00:00Z"},
		"to":   {"2024-05-10T12:00:00Z"},
	}, "request-alpha", "request-beta")
	assertIDs("from timestamp", url.Values{"from": {"2024-05-10T12:00:00Z"}}, "request-beta", "request-gamma")
	assertIDs("to timestamp", url.Values{"to": {"2024-05-10T10:00:00Z"}}, "request-alpha")
	assertIDs("provider filter", url.Values{"upstream": {"provider-beta"}}, "request-beta")
	assertIDs("displayed upstream filter", url.Values{"upstream": {"provider-gamma (gamma.example/v1)"}}, "request-gamma")
	assertIDs("unmatched upstream filter", url.Values{"upstream": {"provider"}})

	for name, query := range map[string]url.Values{
		"invalid from date":    {"from": {"2024-02-30"}},
		"invalid to timestamp": {"to": {"not-a-timestamp"}},
		"reversed bounds": {
			"from": {"2024-05-10T12:00:00Z"},
			"to":   {"2024-05-10T10:00:00Z"},
		},
	} {
		response, err := http.Get(server.URL + "/api/requests?" + query.Encode())
		if err != nil {
			t.Fatalf("%s request: %v", name, err)
		}
		body, readErr := io.ReadAll(response.Body)
		response.Body.Close()
		if readErr != nil {
			t.Fatalf("%s response body: %v", name, readErr)
		}
		if response.StatusCode != http.StatusBadRequest {
			t.Errorf("%s status = %d, body = %s; want %d", name, response.StatusCode, body, http.StatusBadRequest)
		}
	}
}

func TestRequestHistoryEmptyListIncludesCountAndArray(t *testing.T) {
	server := httptest.NewServer(New(Config{}))
	defer server.Close()

	response := getRequestHistory(t, server.URL, url.Values{"range": {"all"}})
	if response.Count != 0 {
		t.Fatalf("empty request history count = %d, want 0", response.Count)
	}
	if response.Requests == nil {
		t.Fatalf("empty request history requests = null, want an empty array")
	}
	if len(response.Requests) != 0 {
		t.Fatalf("empty request history records = %d, want 0", len(response.Requests))
	}
}

func TestRequestHistoryDetailNotFoundAndRejectsNestedIDs(t *testing.T) {
	server := httptest.NewServer(New(Config{}))
	defer server.Close()

	for _, path := range []string{
		"/api/requests/missing-request",
		"/api/requests/",
		"/api/requests/parent/child",
	} {
		response, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, response.Body)
		response.Body.Close()
		if response.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s status = %d, want %d", path, response.StatusCode, http.StatusNotFound)
		}
	}
}

func TestRequestHistoryCapsRecentListButKeepsPersistedDetails(t *testing.T) {
	gateway := New(Config{})
	server := httptest.NewServer(gateway)
	defer server.Close()

	createdAt := time.Now().UTC().Format(time.RFC3339Nano)
	for index := 0; index < 51; index++ {
		gateway.addRecord(RequestRecord{
			ID:         fmt.Sprintf("cap-%02d", index),
			CreatedAt:  createdAt,
			Model:      "local",
			Provider:   "test-upstream",
			Status:     "completed",
			StatusCode: http.StatusOK,
		})
	}

	history := getRequestHistory(t, server.URL, url.Values{"range": {"all"}})
	if history.Count != 50 || len(history.Requests) != 50 {
		t.Fatalf("capped request history count = %d, records = %d; want 50 each", history.Count, len(history.Requests))
	}
	visible := make(map[string]bool, len(history.Requests))
	for _, request := range history.Requests {
		visible[request.ID] = true
	}
	if visible["cap-00"] {
		t.Fatalf("oldest request cap-00 should have fallen out of recent list")
	}
	if !visible["cap-50"] {
		t.Fatalf("newest request cap-50 missing from recent list")
	}

	response, err := http.Get(server.URL + "/api/requests/cap-00")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("persisted request detail status = %d: %s", response.StatusCode, body)
	}
	var detail struct {
		Request RequestRecord `json:"request"`
	}
	if err := json.NewDecoder(response.Body).Decode(&detail); err != nil {
		t.Fatalf("decode persisted request detail: %v", err)
	}
	if detail.Request.ID != "cap-00" {
		t.Fatalf("persisted request detail ID = %q, want cap-00", detail.Request.ID)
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
