package gateway

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/gateway/prompt_batches"
)

const promptBatchPath = "/dashboard/api/prompt-batches"

type promptBatchView struct {
	prompt_batches.Batch
	Status string `json:"status"`
}

type promptBatchSummary struct {
	ID        string `json:"id"`
	Name      string `json:"name,omitempty"`
	Model     string `json:"model"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
}

type promptBatchInput struct {
	Name         string   `json:"name"`
	Model        string   `json:"model"`
	PromptColumn string   `json:"prompt_column"`
	IDColumn     string   `json:"id_column"`
	Headers      []string `json:"headers"`
	Rows         []struct {
		RowNumber int      `json:"row_number"`
		ID        string   `json:"id"`
		Prompt    string   `json:"prompt"`
		Values    []string `json:"values"`
	} `json:"rows"`
}

func (g *Gateway) handlePromptBatches(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, promptBatchPath)
	if path == "/preview" {
		g.previewPromptBatch(w, r)
		return
	}
	if path == "" {
		switch r.Method {
		case http.MethodGet:
			batches := g.promptBatches.List()
			summaries := make([]promptBatchSummary, 0, len(batches))
			for _, batch := range batches {
				summaries = append(summaries, promptBatchSummary{
					ID: batch.ID, Name: batch.Name, Model: batch.Model,
					Status: promptBatchStatus(batch), CreatedAt: batch.CreatedAt,
				})
			}
			writeJSON(w, http.StatusOK, map[string]any{"batches": summaries})
		case http.MethodPost:
			g.createPromptBatch(w, r)
		default:
			w.Header().Set("Allow", "GET, POST")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
		return
	}

	if !strings.HasPrefix(path, "/") {
		http.NotFound(w, r)
		return
	}
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		http.NotFound(w, r)
		return
	}
	id := parts[0]
	if len(parts) == 2 && (parts[1] == "export.csv" || parts[1] == "export.jsonl") {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		g.exportPromptBatch(w, id, parts[1])
		return
	}
	if len(parts) == 2 && parts[1] == "rerun" {
		g.rerunPromptBatch(w, r, id)
		return
	}
	if len(parts) != 1 || r.Method != http.MethodGet {
		w.Header().Set("Allow", "GET")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	batch, ok := g.promptBatches.Get(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "prompt batch not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"batch": viewPromptBatch(batch)})
}

func (g *Gateway) previewPromptBatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
	form, err := r.MultipartReader()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "upload a CSV file as multipart field csv"})
		return
	}
	var csvData []byte
	var promptColumn, idColumn string
	if err := readPromptBatchForm(form, &csvData, &promptColumn, &idColumn); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	table, err := prompt_batches.ReadCSV(bytes.NewReader(csvData))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if promptColumn == "" {
		writeJSON(w, http.StatusOK, map[string]any{"headers": table.Headers, "rows": []prompt_batches.PreviewRow{}})
		return
	}
	preview, err := table.Preview(promptColumn, idColumn)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, preview)
}

func readPromptBatchForm(reader *multipart.Reader, csvData *[]byte, promptColumn, idColumn *string) error {
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("read upload: %w", err)
		}
		switch part.FormName() {
		case "csv":
			data, err := io.ReadAll(io.LimitReader(part, (10<<20)+1))
			if err != nil {
				_ = part.Close()
				return fmt.Errorf("read CSV: %w", err)
			}
			if len(data) > 10<<20 {
				_ = part.Close()
				return errors.New("CSV must be 10 MB or smaller")
			}
			*csvData = data
		case "prompt_column":
			data, err := io.ReadAll(io.LimitReader(part, 1024))
			if err != nil {
				return fmt.Errorf("read prompt column: %w", err)
			}
			*promptColumn = string(data)
		case "id_column":
			data, err := io.ReadAll(io.LimitReader(part, 1024))
			if err != nil {
				return fmt.Errorf("read identifier column: %w", err)
			}
			*idColumn = string(data)
		}
		_ = part.Close()
	}
	if *csvData == nil {
		return errors.New("upload a CSV file as multipart field csv")
	}
	return nil
}

func (g *Gateway) createPromptBatch(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<20)
	var input promptBatchInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid prompt batch request"})
		return
	}
	if !g.hasConfiguredAlias(strings.TrimSpace(input.Model)) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "model must be a configured model alias"})
		return
	}
	if len(input.Headers) == 0 || len(input.Rows) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "batch requires headers and at least one prompt row"})
		return
	}
	promptIndex := batchColumnIndex(input.Headers, input.PromptColumn)
	if promptIndex < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "prompt column was not found in the CSV headers"})
		return
	}
	idIndex := -1
	if input.IDColumn != "" {
		idIndex = batchColumnIndex(input.Headers, input.IDColumn)
		if idIndex < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "identifier column was not found in the CSV headers"})
			return
		}
	}
	batch := prompt_batches.Batch{
		Name: strings.TrimSpace(input.Name), Model: strings.TrimSpace(input.Model),
		PromptColumn: input.PromptColumn, IDColumn: input.IDColumn,
		Headers: append([]string(nil), input.Headers...), Rows: make([]prompt_batches.Row, 0, len(input.Rows)),
	}
	for _, row := range input.Rows {
		if row.RowNumber < 2 || len(row.Values) != len(input.Headers) || strings.TrimSpace(row.Prompt) == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "each batch row needs a CSV row number, prompt, and original column values"})
			return
		}
		if row.Values[promptIndex] != row.Prompt {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("row %d prompt does not match the selected CSV column", row.RowNumber)})
			return
		}
		id := fmt.Sprintf("%d", row.RowNumber)
		if idIndex >= 0 && row.Values[idIndex] != "" {
			id = row.Values[idIndex]
		}
		if row.ID != id {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf("row %d identifier does not match the selected CSV column", row.RowNumber)})
			return
		}
		batch.Rows = append(batch.Rows, prompt_batches.Row{
			RowNumber: row.RowNumber, ID: id, Values: append([]string(nil), row.Values...),
			Prompt: row.Prompt, Status: prompt_batches.StatusPending,
		})
	}
	created, err := g.promptBatches.Create(batch)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	rowNumbers := make([]int, 0, len(created.Rows))
	for _, row := range created.Rows {
		rowNumbers = append(rowNumbers, row.RowNumber)
	}
	writeJSON(w, http.StatusCreated, map[string]any{"batch": viewPromptBatch(created)})
	go g.runPromptBatch(created.ID, rowNumbers)
}

func (g *Gateway) rerunPromptBatch(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var input struct {
		RowNumbers []int `json:"row_numbers"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil || len(input.RowNumbers) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "choose one or more unsuccessful row numbers to rerun"})
		return
	}
	selected := make(map[int]bool, len(input.RowNumbers))
	for _, rowNumber := range input.RowNumbers {
		if selected[rowNumber] {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "row numbers must be unique"})
			return
		}
		selected[rowNumber] = true
	}
	batch, err := g.promptBatches.Update(id, func(batch *prompt_batches.Batch) error {
		for rowNumber := range selected {
			found := false
			for _, row := range batch.Rows {
				if row.RowNumber != rowNumber {
					continue
				}
				found = true
				if row.Status != prompt_batches.StatusFailed {
					return fmt.Errorf("row %d is not unsuccessful and cannot be rerun", rowNumber)
				}
			}
			if !found {
				return fmt.Errorf("row %d was not found in this batch", rowNumber)
			}
		}
		for i := range batch.Rows {
			if selected[batch.Rows[i].RowNumber] {
				batch.Rows[i].Status = prompt_batches.StatusPending
				batch.Rows[i].Response = ""
				batch.Rows[i].Error = ""
				batch.Rows[i].ElapsedMS = 0
				batch.Rows[i].Usage = nil
				batch.Rows[i].EstimatedCostUSD = nil
			}
		}
		return nil
	})
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, prompt_batches.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"batch": viewPromptBatch(batch)})
	go g.runPromptBatch(id, input.RowNumbers)
}

func (g *Gateway) runPromptBatch(id string, rowNumbers []int) {
	for _, rowNumber := range rowNumbers {
		batch, err := g.promptBatches.Update(id, func(batch *prompt_batches.Batch) error {
			for i := range batch.Rows {
				if batch.Rows[i].RowNumber == rowNumber {
					batch.Rows[i].Status = prompt_batches.StatusRunning
					batch.Rows[i].Error = ""
					return nil
				}
			}
			return fmt.Errorf("row %d was not found", rowNumber)
		})
		if err != nil {
			return
		}
		var row prompt_batches.Row
		for _, candidate := range batch.Rows {
			if candidate.RowNumber == rowNumber {
				row = candidate
				break
			}
		}
		response, usage, cost, elapsed, callErr := g.promptBatchCompletion(batch.Model, row.Prompt)
		_, err = g.promptBatches.Update(id, func(current *prompt_batches.Batch) error {
			for i := range current.Rows {
				if current.Rows[i].RowNumber != rowNumber {
					continue
				}
				current.Rows[i].ElapsedMS = elapsed
				current.Rows[i].Usage = usage
				current.Rows[i].EstimatedCostUSD = cost
				current.Rows[i].Response = response
				if callErr != nil {
					current.Rows[i].Status = prompt_batches.StatusFailed
					current.Rows[i].Error = callErr.Error()
				} else {
					current.Rows[i].Status = prompt_batches.StatusSucceeded
					current.Rows[i].Error = ""
				}
				return nil
			}
			return fmt.Errorf("row %d was not found", rowNumber)
		})
		if err != nil {
			return
		}
	}
}

func (g *Gateway) promptBatchCompletion(model, prompt string) (string, *prompt_batches.Usage, *float64, int64, error) {
	requestBody, _ := json.Marshal(map[string]any{
		"model":    model,
		"messages": []map[string]string{{"role": "user", "content": prompt}},
	})
	request := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(requestBody))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	started := time.Now()
	g.handleChat(response, request)
	elapsed := time.Since(started).Milliseconds()
	result := response.Result()
	defer result.Body.Close()
	body, err := io.ReadAll(io.LimitReader(result.Body, 8<<20))
	if err != nil {
		return "", nil, nil, elapsed, fmt.Errorf("read gateway response: %w", err)
	}
	var payload struct {
		Usage   *prompt_batches.Usage `json:"usage"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if result.StatusCode < 200 || result.StatusCode >= 300 {
		return "", nil, nil, elapsed, safeBatchError(body, result.StatusCode)
	}
	if err := json.Unmarshal(body, &payload); err != nil || len(payload.Choices) == 0 {
		return "", payload.Usage, nil, elapsed, errors.New("gateway returned an invalid completion")
	}
	var cost *float64
	if raw := result.Header.Get("X-Estimated-Cost-USD"); raw != "" {
		if value, err := strconv.ParseFloat(raw, 64); err == nil {
			cost = &value
		}
	}
	return payload.Choices[0].Message.Content, payload.Usage, cost, elapsed, nil
}

func safeBatchError(body []byte, status int) error {
	message := strings.TrimSpace(string(body))
	if len(message) > 2000 {
		message = message[:2000]
	}
	if message == "" {
		message = http.StatusText(status)
	}
	var payload map[string]any
	if json.Unmarshal(body, &payload) == nil {
		if value, ok := payload["error"].(string); ok && strings.TrimSpace(value) != "" {
			message = strings.TrimSpace(value)
		}
	}
	return fmt.Errorf("%s", message)
}

func (g *Gateway) exportPromptBatch(w http.ResponseWriter, id, format string) {
	batch, ok := g.promptBatches.Get(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "prompt batch not found"})
		return
	}
	filename := "prompt-batch-" + id
	if format == "export.csv" {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`.csv"`)
		if err := prompt_batches.WriteCSV(w, batch); err != nil {
			return
		}
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`.jsonl"`)
	if err := prompt_batches.WriteJSONL(w, batch); err != nil {
		return
	}
}

func viewPromptBatch(batch prompt_batches.Batch) promptBatchView {
	return promptBatchView{Batch: batch, Status: promptBatchStatus(batch)}
}

func promptBatchStatus(batch prompt_batches.Batch) string {
	failed, complete := 0, 0
	for _, row := range batch.Rows {
		switch row.Status {
		case prompt_batches.StatusPending, prompt_batches.StatusRunning:
			return row.Status
		case prompt_batches.StatusFailed:
			failed++
			complete++
		case prompt_batches.StatusSucceeded:
			complete++
		}
	}
	if complete < len(batch.Rows) {
		return prompt_batches.StatusPending
	}
	if failed > 0 {
		return "completed_with_errors"
	}
	return "completed"
}

func batchColumnIndex(headers []string, name string) int {
	for i, header := range headers {
		if header == name {
			return i
		}
	}
	return -1
}
