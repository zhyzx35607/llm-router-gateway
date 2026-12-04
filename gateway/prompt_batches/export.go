package prompt_batches

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
)

type exportFields struct {
	rowNumber, rowID, answer, status, error, elapsed string
	promptTokens, completionTokens, totalTokens      string
	cost                                             string
}

func fieldsFor(headers []string) exportFields {
	used := make(map[string]bool, len(headers)+10)
	for _, header := range headers {
		used[header] = true
	}
	unique := func(base string) string {
		name := base
		for suffix := 2; used[name]; suffix++ {
			name = fmt.Sprintf("%s_%d", base, suffix)
		}
		used[name] = true
		return name
	}
	return exportFields{
		rowNumber: unique("batch_row_number"), rowID: unique("batch_row_id"),
		answer: unique("answer"), status: unique("batch_status"), error: unique("batch_error"),
		elapsed: unique("elapsed_ms"), promptTokens: unique("prompt_tokens"),
		completionTokens: unique("completion_tokens"), totalTokens: unique("total_tokens"),
		cost: unique("estimated_cost_usd"),
	}
}

// WriteCSV writes the original columns followed by row identity and result
// fields. Existing source columns are never overwritten when names collide.
func WriteCSV(destination io.Writer, batch Batch) error {
	writer := csv.NewWriter(destination)
	fields := fieldsFor(batch.Headers)
	header := append(append([]string(nil), batch.Headers...), fields.headers()...)
	if err := writer.Write(header); err != nil {
		return fmt.Errorf("write batch CSV header: %w", err)
	}
	for _, row := range batch.Rows {
		values := append(append([]string(nil), row.Values...), rowValues(row)...)
		if err := writer.Write(values); err != nil {
			return fmt.Errorf("write batch CSV row %d: %w", row.RowNumber, err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return fmt.Errorf("write batch CSV: %w", err)
	}
	return nil
}

// WriteJSONL writes one JSON object per result, retaining every source column.
func WriteJSONL(destination io.Writer, batch Batch) error {
	encoder := json.NewEncoder(destination)
	fields := fieldsFor(batch.Headers)
	for _, row := range batch.Rows {
		item := make(map[string]any, len(batch.Headers)+10)
		for i, header := range batch.Headers {
			if i < len(row.Values) {
				item[header] = row.Values[i]
			}
		}
		item[fields.rowNumber] = row.RowNumber
		item[fields.rowID] = row.ID
		item[fields.answer] = row.Response
		item[fields.status] = row.Status
		item[fields.error] = row.Error
		item[fields.elapsed] = row.ElapsedMS
		if row.Usage != nil {
			item[fields.promptTokens] = row.Usage.PromptTokens
			item[fields.completionTokens] = row.Usage.CompletionTokens
			item[fields.totalTokens] = row.Usage.TotalTokens
		}
		if row.EstimatedCostUSD != nil {
			item[fields.cost] = *row.EstimatedCostUSD
		}
		if err := encoder.Encode(item); err != nil {
			return fmt.Errorf("write batch JSONL row %d: %w", row.RowNumber, err)
		}
	}
	return nil
}

func (f exportFields) headers() []string {
	return []string{f.rowNumber, f.rowID, f.answer, f.status, f.error, f.elapsed, f.promptTokens, f.completionTokens, f.totalTokens, f.cost}
}

func rowValues(row Row) []string {
	values := []string{
		fmt.Sprint(row.RowNumber), row.ID, row.Response, row.Status, row.Error,
		fmt.Sprint(row.ElapsedMS), "", "", "", "",
	}
	if row.Usage != nil {
		values[6] = fmt.Sprint(row.Usage.PromptTokens)
		values[7] = fmt.Sprint(row.Usage.CompletionTokens)
		values[8] = fmt.Sprint(row.Usage.TotalTokens)
	}
	if row.EstimatedCostUSD != nil {
		values[9] = fmt.Sprint(*row.EstimatedCostUSD)
	}
	return values
}
