package gateway

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/gateway/prompt_batches"
)

func TestPromptBatchPreviewRunRerunAndExport(t *testing.T) {
	var retryCalls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decode provider request: %v", err)
			return
		}
		if len(request.Messages) != 1 {
			t.Errorf("provider messages = %#v", request.Messages)
			return
		}
		prompt := request.Messages[0].Content
		if prompt == "retry me" && retryCalls.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = io.WriteString(w, `{"error":"try again"}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}],"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}}`, "answer: "+prompt)
	}))
	defer upstream.Close()
	config := testConfig(upstream.URL, "")
	config.Providers[0].Models[0].InputCostPer1KTokens = costRate(0.01)
	config.Providers[0].Models[0].OutputCostPer1KTokens = costRate(0.02)
	server := httptest.NewServer(New(config))
	defer server.Close()

	preview := postPromptBatchCSV(t, server.URL, "", "", "")
	if len(preview.Headers) != 3 || len(preview.Rows) != 0 {
		t.Fatalf("headers-only preview = %#v", preview)
	}
	preview = postPromptBatchCSV(t, server.URL, "prompt", "key", "key,prompt,group\nA-19,\"  exact wording  \",first\nB-20,retry me,second\n")
	if preview.Rows[0].ID != "A-19" || preview.Rows[0].Prompt != "  exact wording  " || preview.Rows[0].Values[2] != "first" {
		t.Fatalf("mapped preview = %#v", preview.Rows[0])
	}

	createBody, err := json.Marshal(map[string]any{
		"name": "two prompts", "model": "local", "prompt_column": preview.PromptColumn,
		"id_column": preview.IDColumn, "headers": preview.Headers, "rows": preview.Rows,
	})
	if err != nil {
		t.Fatal(err)
	}
	createdResponse, err := http.Post(server.URL+promptBatchPath, "application/json", bytes.NewReader(createBody))
	if err != nil {
		t.Fatal(err)
	}
	var created struct {
		Batch promptBatchView `json:"batch"`
	}
	if createdResponse.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(createdResponse.Body)
		createdResponse.Body.Close()
		t.Fatalf("create batch returned %d: %s", createdResponse.StatusCode, body)
	}
	if err := json.NewDecoder(createdResponse.Body).Decode(&created); err != nil {
		createdResponse.Body.Close()
		t.Fatal(err)
	}
	createdResponse.Body.Close()
	batch := waitPromptBatch(t, server.URL, created.Batch.ID)
	if batch.Rows[0].Status != prompt_batches.StatusSucceeded || batch.Rows[0].Response != "answer:   exact wording  " || batch.Rows[1].Status != prompt_batches.StatusFailed {
		t.Fatalf("first run rows = %#v", batch.Rows)
	}
	if batch.Rows[0].Usage == nil || batch.Rows[0].Usage.TotalTokens != 5 || batch.Rows[0].EstimatedCostUSD == nil || *batch.Rows[0].EstimatedCostUSD <= 0 {
		t.Fatalf("usage/cost missing from batch row: %#v", batch.Rows[0])
	}

	rerunBody := strings.NewReader(`{"row_numbers":[3]}`)
	rerunResponse, err := http.Post(server.URL+promptBatchPath+"/"+batch.ID+"/rerun", "application/json", rerunBody)
	if err != nil {
		t.Fatal(err)
	}
	if rerunResponse.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(rerunResponse.Body)
		rerunResponse.Body.Close()
		t.Fatalf("rerun returned %d: %s", rerunResponse.StatusCode, body)
	}
	rerunResponse.Body.Close()
	batch = waitPromptBatch(t, server.URL, batch.ID)
	if batch.Rows[1].Status != prompt_batches.StatusSucceeded || batch.Rows[1].Response != "answer: retry me" || retryCalls.Load() != 2 {
		t.Fatalf("rerun row = %#v, calls=%d", batch.Rows[1], retryCalls.Load())
	}

	csvResponse, err := http.Get(server.URL + promptBatchPath + "/" + batch.ID + "/export.csv")
	if err != nil {
		t.Fatal(err)
	}
	csvRows, err := csv.NewReader(csvResponse.Body).ReadAll()
	csvResponse.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	columns := map[string]int{}
	for i, column := range csvRows[0] {
		columns[column] = i
	}
	if csvRows[1][columns["key"]] != "A-19" || csvRows[1][columns["answer"]] != "answer:   exact wording  " || csvRows[2][columns["key"]] != "B-20" || csvRows[2][columns["answer"]] != "answer: retry me" {
		t.Fatalf("CSV export lost input IDs or answers: %#v", csvRows)
	}

	jsonlResponse, err := http.Get(server.URL + promptBatchPath + "/" + batch.ID + "/export.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	jsonl, err := io.ReadAll(jsonlResponse.Body)
	jsonlResponse.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(jsonl)), "\n")
	var first map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
		t.Fatal(err)
	}
	if first["key"] != "A-19" || first["answer"] != "answer:   exact wording  " {
		t.Fatalf("JSONL export lost input ID or answer: %#v", first)
	}
}

func postPromptBatchCSV(t *testing.T, serverURL, promptColumn, idColumn, csvText string) prompt_batches.Preview {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if csvText == "" {
		csvText = "key,prompt,group\nA-19,\"  exact wording  \",first\nB-20,retry me,second\n"
	}
	file, err := form.CreateFormFile("csv", "input.csv")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(file, csvText); err != nil {
		t.Fatal(err)
	}
	if promptColumn != "" {
		if err := form.WriteField("prompt_column", promptColumn); err != nil {
			t.Fatal(err)
		}
	}
	if idColumn != "" {
		if err := form.WriteField("id_column", idColumn); err != nil {
			t.Fatal(err)
		}
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, serverURL+promptBatchPath+"/preview", &body)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", form.FormDataContentType())
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		message, _ := io.ReadAll(response.Body)
		t.Fatalf("preview returned %d: %s", response.StatusCode, message)
	}
	var preview prompt_batches.Preview
	if err := json.NewDecoder(response.Body).Decode(&preview); err != nil {
		t.Fatal(err)
	}
	return preview
}

func waitPromptBatch(t *testing.T, serverURL, id string) prompt_batches.Batch {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		response, err := http.Get(serverURL + promptBatchPath + "/" + id)
		if err != nil {
			t.Fatal(err)
		}
		var result struct {
			Batch promptBatchView `json:"batch"`
		}
		if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
			response.Body.Close()
			t.Fatal(err)
		}
		response.Body.Close()
		if !strings.Contains(result.Batch.Status, "pending") && result.Batch.Status != "running" {
			return result.Batch.Batch
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("prompt batch did not finish before timeout")
	return prompt_batches.Batch{}
}
