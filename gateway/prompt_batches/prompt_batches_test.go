package prompt_batches

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestCSVMappingAndExportsPreserveIdentifiersAndInput(t *testing.T) {
	table, err := ReadCSV(strings.NewReader("ticket,prompt,owner\nA-104,\"Explain, briefly\",Mina\nA-105,\"Line one\nLine two\",Lee\n"))
	if err != nil {
		t.Fatal(err)
	}
	preview, err := table.Preview("prompt", "ticket")
	if err != nil {
		t.Fatal(err)
	}
	if preview.Rows[0].ID != "A-104" || preview.Rows[0].Prompt != "Explain, briefly" || preview.Rows[1].Prompt != "Line one\nLine two" {
		t.Fatalf("mapped preview = %#v", preview.Rows)
	}

	batch := Batch{
		Model: "configured-model", Headers: preview.Headers,
		Rows: []Row{
			{RowNumber: preview.Rows[0].RowNumber, ID: preview.Rows[0].ID, Values: preview.Rows[0].Values, Prompt: preview.Rows[0].Prompt, Status: StatusSucceeded, Response: "Answer A", Usage: &Usage{PromptTokens: 5, CompletionTokens: 3, TotalTokens: 8}},
			{RowNumber: preview.Rows[1].RowNumber, ID: preview.Rows[1].ID, Values: preview.Rows[1].Values, Prompt: preview.Rows[1].Prompt, Status: StatusFailed, Error: "provider error"},
		},
	}
	var csvOutput bytes.Buffer
	if err := WriteCSV(&csvOutput, batch); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&csvOutput).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	columns := make(map[string]int)
	for i, name := range rows[0] {
		columns[name] = i
	}
	if rows[1][columns["ticket"]] != "A-104" || rows[1][columns["answer"]] != "Answer A" || rows[2][columns["ticket"]] != "A-105" {
		t.Fatalf("CSV export did not preserve identifiers and answers: %#v", rows)
	}

	var jsonl bytes.Buffer
	if err := WriteJSONL(&jsonl, batch); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(jsonl.String()), "\n")
	var exported map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &exported); err != nil {
		t.Fatal(err)
	}
	if exported["ticket"] != "A-104" || exported["prompt"] != "Explain, briefly" || exported["answer"] != "Answer A" {
		t.Fatalf("JSONL export = %#v", exported)
	}
}

func TestStorePersistsRowUpdates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prompt-batches.json")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	created, err := store.Create(Batch{
		Model: "model", PromptColumn: "prompt", IDColumn: "key", Headers: []string{"key", "prompt"},
		Rows: []Row{{ID: "x-1", Prompt: "hello", Values: []string{"x-1", "hello"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.Update(created.ID, func(batch *Batch) error {
		batch.Rows[0].Status = StatusSucceeded
		batch.Rows[0].Response = "world"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := reopened.Get(created.ID)
	if !ok || got.Rows[0].Status != StatusSucceeded || got.Rows[0].Response != "world" {
		t.Fatalf("persisted batch = %#v, found=%t", got, ok)
	}
}
