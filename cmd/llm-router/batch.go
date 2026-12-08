package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/gateway/prompt_batches"
)

const batchResponseLimit = 8 << 20

func runBatch(args []string) error {
	flags := flag.NewFlagSet("batch", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	inputPath := flags.String("input", "", "输入 CSV 文件")
	model := flags.String("model", "", "网关中已配置的模型别名")
	promptColumn := flags.String("prompt-column", "", "包含提示词的 CSV 列名")
	idColumn := flags.String("id-column", "", "可选的 CSV 行标识列名")
	baseURL := flags.String("url", "http://127.0.0.1:8080", "运行中的 llm-router 地址")
	csvOutput := flags.String("csv-out", "answers.csv", "CSV 结果文件")
	jsonlOutput := flags.String("jsonl-out", "answers.jsonl", "JSONL 结果文件")
	rerun := flags.Bool("rerun-unsuccessful", false, "仅重跑之前导出中明确选定的失败行")
	previousPath := flags.String("previous", "", "与 --rerun-unsuccessful 配合使用的上一份批次 CSV")
	selected := flags.String("select", "", "要重跑的逗号分隔标识；未映射标识列时使用行号")
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "用法：llm-router batch --input 输入.csv --model 模型别名 --prompt-column 列名 [选项]")
		flags.VisitAll(func(item *flag.Flag) {
			defaultValue := ""
			if item.DefValue != "" {
				defaultValue = fmt.Sprintf("（默认值：%q）", item.DefValue)
			}
			fmt.Fprintf(flags.Output(), "  --%s：%s %s\n", item.Name, item.Usage, defaultValue)
		})
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("batch does not accept positional arguments")
	}
	if *inputPath == "" || *model == "" || *promptColumn == "" {
		return errors.New("batch requires --input, --model, and --prompt-column")
	}
	if *rerun && (*previousPath == "" || strings.TrimSpace(*selected) == "") {
		return errors.New("--rerun-unsuccessful requires --previous and --select")
	}
	if !*rerun && (*previousPath != "" || *selected != "") {
		return errors.New("--previous and --select require --rerun-unsuccessful")
	}
	if err := validateBatchOutputPaths(*inputPath, *csvOutput, *jsonlOutput); err != nil {
		return err
	}
	if err := checkBatchFileSize(*inputPath); err != nil {
		return err
	}

	input, err := os.Open(*inputPath)
	if err != nil {
		return fmt.Errorf("open input CSV: %w", err)
	}
	table, readErr := prompt_batches.ReadCSV(io.LimitReader(input, 10<<20))
	closeErr := input.Close()
	if readErr != nil {
		return fmt.Errorf("read input CSV: %w", readErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close input CSV: %w", closeErr)
	}
	preview, err := table.Preview(*promptColumn, *idColumn)
	if err != nil {
		return fmt.Errorf("map input columns: %w", err)
	}
	batch := prompt_batches.Batch{
		Name: *inputPath, Model: *model, PromptColumn: *promptColumn, IDColumn: *idColumn,
		Headers: preview.Headers, Rows: make([]prompt_batches.Row, 0, len(preview.Rows)),
	}
	seenIDs := make(map[string]bool, len(preview.Rows))
	for _, row := range preview.Rows {
		if seenIDs[row.ID] {
			return fmt.Errorf("input row identifier %q is repeated", row.ID)
		}
		seenIDs[row.ID] = true
		batch.Rows = append(batch.Rows, prompt_batches.Row{
			RowNumber: row.RowNumber, ID: row.ID, Values: row.Values, Prompt: row.Prompt, Status: "pending",
		})
	}
	selectedRows := map[int]bool(nil)
	if *rerun {
		selectedRows, err = loadPreviousResults(*previousPath, &batch, *selected)
		if err != nil {
			return err
		}
		for i := range batch.Rows {
			if selectedRows[batch.Rows[i].RowNumber] {
				batch.Rows[i].Status = "pending"
				batch.Rows[i].Response = ""
				batch.Rows[i].Error = ""
				batch.Rows[i].ElapsedMS = 0
				batch.Rows[i].Usage = nil
				batch.Rows[i].EstimatedCostUSD = nil
			}
		}
	}

	client := &http.Client{Timeout: 3 * time.Minute}
	if err := verifyModel(context.Background(), client, *baseURL, *model); err != nil {
		return err
	}
	for i := range batch.Rows {
		row := &batch.Rows[i]
		if selectedRows != nil && !selectedRows[row.RowNumber] {
			continue
		}
		row.Status = "running"
		started := time.Now()
		response, usage, cost, requestErr := completePrompt(context.Background(), client, *baseURL, *model, row.Prompt)
		row.ElapsedMS = time.Since(started).Milliseconds()
		row.Usage = usage
		row.EstimatedCostUSD = cost
		if requestErr != nil {
			row.Status = "failed"
			row.Error = requestErr.Error()
			fmt.Fprintf(os.Stderr, "row %s failed: %s\n", row.ID, row.Error)
			continue
		}
		row.Status = "succeeded"
		row.Response = response
		row.Error = ""
		fmt.Fprintf(os.Stderr, "row %s complete (%d ms)\n", row.ID, row.ElapsedMS)
	}

	if err := writeBatch(*csvOutput, *jsonlOutput, batch); err != nil {
		return err
	}
	failed := 0
	for _, row := range batch.Rows {
		if row.Status == "failed" {
			failed++
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d batch rows failed; results saved to %s and %s", failed, len(batch.Rows), *csvOutput, *jsonlOutput)
	}
	fmt.Fprintf(os.Stderr, "saved %d rows to %s and %s\n", len(batch.Rows), *csvOutput, *jsonlOutput)
	return nil
}

func verifyModel(ctx context.Context, client *http.Client, baseURL, model string) error {
	endpoint, err := gatewayEndpoint(baseURL, "/v1/models")
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("build model-list request: %w", err)
	}
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("request configured models: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("read configured models: %w", err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("configured model request returned HTTP %d", response.StatusCode)
	}
	var result struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return fmt.Errorf("parse configured models: %w", err)
	}
	for _, configured := range result.Data {
		if configured.ID == model {
			return nil
		}
	}
	return fmt.Errorf("model %q is not exposed by the configured gateway", model)
}

func completePrompt(ctx context.Context, client *http.Client, baseURL, model, prompt string) (string, *prompt_batches.Usage, *float64, error) {
	endpoint, err := gatewayEndpoint(baseURL, "/v1/chat/completions")
	if err != nil {
		return "", nil, nil, err
	}
	requestBody, err := json.Marshal(map[string]any{
		"model":    model,
		"messages": []map[string]string{{"role": "user", "content": prompt}},
	})
	if err != nil {
		return "", nil, nil, fmt.Errorf("encode completion request: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(requestBody))
	if err != nil {
		return "", nil, nil, fmt.Errorf("build completion request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return "", nil, nil, fmt.Errorf("request completion: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, batchResponseLimit+1))
	if err != nil {
		return "", nil, nil, fmt.Errorf("read completion response: %w", err)
	}
	if len(body) > batchResponseLimit {
		return "", nil, nil, errors.New("completion response exceeded 8 MiB")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		message := strings.TrimSpace(string(body))
		if message == "" {
			message = http.StatusText(response.StatusCode)
		}
		if len(message) > 500 {
			message = message[:500]
		}
		return "", nil, nil, fmt.Errorf("gateway returned HTTP %d: %s", response.StatusCode, message)
	}
	var result struct {
		Usage   *prompt_batches.Usage `json:"usage"`
		Choices []struct {
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", nil, nil, fmt.Errorf("parse completion response: %w", err)
	}
	if len(result.Choices) == 0 || len(result.Choices[0].Message.Content) == 0 {
		return "", result.Usage, nil, errors.New("gateway response contains no answer")
	}
	var answer string
	if err := json.Unmarshal(result.Choices[0].Message.Content, &answer); err != nil {
		answer = string(result.Choices[0].Message.Content)
	}
	var cost *float64
	if rawCost := response.Header.Get("X-Estimated-Cost-USD"); rawCost != "" {
		if parsed, parseErr := strconv.ParseFloat(rawCost, 64); parseErr == nil {
			cost = &parsed
		}
	}
	return answer, result.Usage, cost, nil
}

func gatewayEndpoint(baseURL, path string) (string, error) {
	parsed, err := url.Parse(strings.TrimRight(baseURL, "/"))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
		return "", errors.New("--url must be an HTTP(S) gateway URL without credentials")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/") + path
	return parsed.String(), nil
}

type previousRow struct {
	id        string
	status    string
	answer    string
	errText   string
	elapsedMS int64
	usage     *prompt_batches.Usage
	cost      *float64
}

func loadPreviousResults(path string, batch *prompt_batches.Batch, selection string) (map[int]bool, error) {
	selectedIDs := splitSelection(selection)
	if len(selectedIDs) == 0 {
		return nil, errors.New("--select must include at least one row ID")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open previous CSV: %w", err)
	}
	defer file.Close()
	if err := checkBatchFileSize(path); err != nil {
		return nil, err
	}
	reader := csv.NewReader(io.LimitReader(file, 10<<20))
	reader.FieldsPerRecord = -1
	headers, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("read previous CSV header: %w", err)
	}
	if len(headers) < len(batch.Headers) {
		return nil, errors.New("previous CSV does not look like a batch export")
	}
	for i, header := range batch.Headers {
		if headers[i] != header {
			return nil, errors.New("previous CSV input columns do not match --input")
		}
	}
	indexes := make(map[string]int, 7)
	for _, column := range []string{"batch_row_number", "batch_row_id", "answer", "batch_status", "batch_error", "elapsed_ms", "prompt_tokens", "completion_tokens", "total_tokens", "estimated_cost_usd"} {
		index := metadataIndex(headers, batch.Headers, column)
		if index < 0 {
			return nil, fmt.Errorf("previous CSV is missing %q batch column", column)
		}
		indexes[column] = index
	}
	byNumber := make(map[int]previousRow, len(batch.Rows))
	for {
		values, readErr := reader.Read()
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return nil, fmt.Errorf("read previous CSV: %w", readErr)
		}
		get := func(column string) string {
			index := indexes[column]
			if index >= len(values) {
				return ""
			}
			return values[index]
		}
		rowNumber, parseErr := strconv.Atoi(get("batch_row_number"))
		if parseErr != nil {
			return nil, errors.New("previous CSV contains an invalid row number")
		}
		if _, duplicate := byNumber[rowNumber]; duplicate {
			return nil, fmt.Errorf("previous CSV repeats row number %d", rowNumber)
		}
		previous := previousRow{id: get("batch_row_id"), status: get("batch_status"), answer: get("answer"), errText: get("batch_error")}
		previous.elapsedMS, _ = strconv.ParseInt(get("elapsed_ms"), 10, 64)
		promptTokens, _ := strconv.Atoi(get("prompt_tokens"))
		completionTokens, _ := strconv.Atoi(get("completion_tokens"))
		totalTokens, _ := strconv.Atoi(get("total_tokens"))
		if get("prompt_tokens") != "" || get("completion_tokens") != "" || get("total_tokens") != "" {
			previous.usage = &prompt_batches.Usage{PromptTokens: promptTokens, CompletionTokens: completionTokens, TotalTokens: totalTokens}
		}
		if value, parseErr := strconv.ParseFloat(get("estimated_cost_usd"), 64); parseErr == nil {
			previous.cost = &value
		}
		byNumber[rowNumber] = previous
	}
	selectedRows := make(map[int]bool, len(selectedIDs))
	selectedFound := make(map[string]bool, len(selectedIDs))
	for i := range batch.Rows {
		row := &batch.Rows[i]
		previous, exists := byNumber[row.RowNumber]
		if !exists {
			return nil, fmt.Errorf("previous CSV has no result for row %s", row.ID)
		}
		if previous.id != row.ID {
			return nil, fmt.Errorf("previous CSV row %d has ID %q; input has %q", row.RowNumber, previous.id, row.ID)
		}
		row.Status = previous.status
		row.Response = previous.answer
		row.Error = previous.errText
		row.ElapsedMS = previous.elapsedMS
		row.Usage = previous.usage
		row.EstimatedCostUSD = previous.cost
		matched := false
		for _, selectedID := range selectedIDs {
			matches := selectedID == row.ID
			if batch.IDColumn == "" {
				matches = selectedID == strconv.Itoa(row.RowNumber)
			}
			if matches {
				if strings.ToLower(previous.status) != "failed" {
					return nil, fmt.Errorf("selected row %q is not unsuccessful", selectedID)
				}
				selectedRows[row.RowNumber] = true
				selectedFound[selectedID] = true
				matched = true
			}
		}
		if !matched && row.Status == "" {
			return nil, fmt.Errorf("previous CSV row %d has no batch status", row.RowNumber)
		}
	}
	for _, selectedID := range selectedIDs {
		if !selectedFound[selectedID] {
			return nil, fmt.Errorf("selected row %q was not found in the input CSV", selectedID)
		}
	}
	return selectedRows, nil
}

func splitSelection(value string) []string {
	parts := strings.Split(value, ",")
	selected := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			selected = append(selected, part)
		}
	}
	return selected
}

func metadataIndex(headers, inputHeaders []string, name string) int {
	input := make(map[string]bool, len(inputHeaders))
	for _, header := range inputHeaders {
		input[header] = true
	}
	for suffix := 1; suffix < 100; suffix++ {
		candidate := name
		if suffix > 1 {
			candidate = fmt.Sprintf("%s_%d", name, suffix)
		}
		if input[candidate] {
			continue
		}
		for index, header := range headers {
			if header == candidate {
				return index
			}
		}
	}
	return -1
}

func writeBatch(csvPath, jsonlPath string, batch prompt_batches.Batch) error {
	csvFile, err := os.Create(csvPath)
	if err != nil {
		return fmt.Errorf("create CSV export: %w", err)
	}
	csvErr := prompt_batches.WriteCSV(csvFile, batch)
	closeErr := csvFile.Close()
	if csvErr != nil {
		return fmt.Errorf("write CSV export: %w", csvErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close CSV export: %w", closeErr)
	}
	jsonlFile, err := os.Create(jsonlPath)
	if err != nil {
		return fmt.Errorf("create JSONL export: %w", err)
	}
	jsonlErr := prompt_batches.WriteJSONL(jsonlFile, batch)
	closeErr = jsonlFile.Close()
	if jsonlErr != nil {
		return fmt.Errorf("write JSONL export: %w", jsonlErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close JSONL export: %w", closeErr)
	}
	return nil
}

func validateBatchOutputPaths(inputPath, csvPath, jsonlPath string) error {
	input, err := filepath.Abs(inputPath)
	if err != nil {
		return fmt.Errorf("resolve input CSV path: %w", err)
	}
	csvFile, err := filepath.Abs(csvPath)
	if err != nil {
		return fmt.Errorf("resolve CSV output path: %w", err)
	}
	jsonlFile, err := filepath.Abs(jsonlPath)
	if err != nil {
		return fmt.Errorf("resolve JSONL output path: %w", err)
	}
	if input == csvFile || input == jsonlFile {
		return errors.New("batch output paths must not overwrite the input CSV")
	}
	if csvFile == jsonlFile {
		return errors.New("CSV and JSONL output paths must be different")
	}
	return nil
}

func checkBatchFileSize(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("stat CSV %q: %w", path, err)
	}
	if info.Size() > 10<<20 {
		return fmt.Errorf("CSV %q exceeds the 10 MiB limit", path)
	}
	return nil
}
