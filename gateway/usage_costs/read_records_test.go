package usage_costs

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestReadRecordsPreservesPersistentDuplicateIDMerging(t *testing.T) {
	pricesPath := filepath.Join(t.TempDir(), "usage.json")
	logPath := recordsPath(pricesPath)
	data := strings.Join([]string{
		`{"id":"one","created_at":"2026-12-16T10:00:00Z","model":"assistant","provider":"primary","status":"completed","latency_ms":12,"usage":{"input_tokens":10,"output_tokens":5},"attempts":[{"provider":"primary","model":"assistant","outcome":"completed"}]}`,
		`{"id":"two","created_at":"2026-12-16T11:00:00Z","model":"other","status":"failed"}`,
		`{"id":"one","created_at":"2026-12-16T10:00:00Z","model":"assistant","usage":{"total_tokens":15}}`,
	}, "\n") + "\n"
	if err := os.WriteFile(logPath, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(logPath); err != nil {
		t.Fatal(err)
	} else if info.Mode().Perm()&0o200 == 0 {
		t.Fatalf("request log fixture must be owner-writable before Open, got mode %04o", info.Mode().Perm())
	}
	store, err := Open(pricesPath)
	if err != nil {
		t.Fatal(err)
	}
	want := store.Snapshot()
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(logPath, 0o400); err != nil {
		t.Fatal(err)
	}
	// An unrelated damaged price table must not prevent reading request usage.
	if err := os.WriteFile(pricesPath, []byte("invalid-price-json"), 0o400); err != nil {
		t.Fatal(err)
	}
	got, err := ReadRecords(pricesPath)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ReadRecords() = %+v, want persistent Open snapshot %+v", got, want)
	}
	if len(got) != 2 {
		t.Fatalf("ReadRecords() returned %d records, want 2", len(got))
	}
	merged := got[0]
	if merged.Usage == nil {
		t.Fatal("ReadRecords() lost merged usage")
	}
	for name, token := range map[string]struct {
		got  *int64
		want int64
	}{
		"input":  {merged.Usage.InputTokens, 10},
		"output": {merged.Usage.OutputTokens, 5},
		"total":  {merged.Usage.TotalTokens, 15},
	} {
		if token.got == nil || *token.got != token.want {
			t.Errorf("ReadRecords() merged %s tokens = %v, want %d", name, token.got, token.want)
		}
	}
	if len(merged.Attempts) != 1 || merged.Status != "completed" {
		t.Errorf("ReadRecords() lost original attempts or status: %+v", merged)
	}
	if after, err := os.ReadFile(logPath); err != nil || string(after) != data {
		t.Errorf("ReadRecords() changed request log: data=%q err=%v", after, err)
	}
}

func TestReadRecordsMissingLogDoesNotCreateDirectory(t *testing.T) {
	directory := t.TempDir()
	got, err := ReadRecords(filepath.Join(directory, "missing", "usage.json"))
	if err != nil || len(got) != 0 {
		t.Fatalf("ReadRecords(missing) = %v, %v", got, err)
	}
	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != 0 {
		t.Errorf("ReadRecords() created files or directories: entries=%v err=%v", entries, err)
	}
}
