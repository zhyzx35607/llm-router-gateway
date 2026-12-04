// Package prompt_batches parses prompt CSV files and stores their results.
package prompt_batches

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
)

// CSVRow is one source record. Number is the record number in the file, with
// the header as record one.
type CSVRow struct {
	Number int      `json:"row_number"`
	Values []string `json:"values"`
}

// Table keeps the source headers and values in their original order.
type Table struct {
	Headers []string `json:"headers"`
	Rows    []CSVRow `json:"rows"`
}

type PreviewRow struct {
	RowNumber int      `json:"row_number"`
	ID        string   `json:"id"`
	Prompt    string   `json:"prompt"`
	Values    []string `json:"values"`
}

// Preview is the exact input that will be sent after mapping the columns.
type Preview struct {
	Headers      []string     `json:"headers"`
	PromptColumn string       `json:"prompt_column"`
	IDColumn     string       `json:"id_column,omitempty"`
	Rows         []PreviewRow `json:"rows"`
}

// ReadCSV reads a headered CSV file and rejects ambiguous or malformed input.
func ReadCSV(source io.Reader) (Table, error) {
	reader := csv.NewReader(source)
	reader.FieldsPerRecord = -1
	reader.ReuseRecord = false
	records, err := reader.ReadAll()
	if err != nil {
		return Table{}, fmt.Errorf("read CSV: %w", err)
	}
	if len(records) == 0 {
		return Table{}, errors.New("CSV must include a header row")
	}
	headers := records[0]
	if len(headers) == 0 {
		return Table{}, errors.New("CSV must include at least one column")
	}
	seen := make(map[string]bool, len(headers))
	for i, header := range headers {
		key := strings.TrimSpace(header)
		if key == "" {
			return Table{}, fmt.Errorf("CSV column %d has an empty header", i+1)
		}
		if seen[key] {
			return Table{}, fmt.Errorf("CSV has duplicate column %q", key)
		}
		seen[key] = true
	}
	rows := make([]CSVRow, 0, len(records)-1)
	for i, values := range records[1:] {
		if len(values) != len(headers) {
			return Table{}, fmt.Errorf("CSV row %d has %d values; expected %d", i+2, len(values), len(headers))
		}
		rows = append(rows, CSVRow{Number: i + 2, Values: append([]string(nil), values...)})
	}
	if len(rows) == 0 {
		return Table{}, errors.New("CSV must include at least one data row")
	}
	return Table{Headers: append([]string(nil), headers...), Rows: rows}, nil
}

// Preview maps a prompt column and an optional identifier column. Prompt text
// is preserved verbatim; rows with whitespace-only prompts are rejected.
func (t Table) Preview(promptColumn, idColumn string) (Preview, error) {
	promptIndex := columnIndex(t.Headers, promptColumn)
	if promptIndex < 0 {
		return Preview{}, fmt.Errorf("prompt column %q was not found", promptColumn)
	}
	idIndex := -1
	if idColumn != "" {
		idIndex = columnIndex(t.Headers, idColumn)
		if idIndex < 0 {
			return Preview{}, fmt.Errorf("identifier column %q was not found", idColumn)
		}
	}
	preview := Preview{
		Headers: append([]string(nil), t.Headers...), PromptColumn: promptColumn,
		IDColumn: idColumn, Rows: make([]PreviewRow, 0, len(t.Rows)),
	}
	for _, row := range t.Rows {
		prompt := row.Values[promptIndex]
		if strings.TrimSpace(prompt) == "" {
			return Preview{}, fmt.Errorf("CSV row %d has an empty prompt", row.Number)
		}
		id := fmt.Sprintf("%d", row.Number)
		if idIndex >= 0 && row.Values[idIndex] != "" {
			id = row.Values[idIndex]
		}
		preview.Rows = append(preview.Rows, PreviewRow{
			RowNumber: row.Number, ID: id, Prompt: prompt, Values: append([]string(nil), row.Values...),
		})
	}
	return preview, nil
}

func columnIndex(headers []string, name string) int {
	for i, header := range headers {
		if header == name {
			return i
		}
	}
	return -1
}
