package key_usage

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRecordsAreKeyScopedPersistentAndExported(t *testing.T) {
	path := filepath.Join(t.TempDir(), "key-usage.jsonl")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	input, output, total := int64(12), int64(4), int64(16)
	requests := []Request{
		{ID: "req-a", CreatedAt: time.Date(2026, 12, 8, 23, 0, 0, 0, time.UTC), APIKey: "secret-alpha", Model: "alpha", Provider: "provider-a", StatusCode: 200, InputTokens: &input, OutputTokens: &output, TotalTokens: &total},
		{ID: "req-b", CreatedAt: time.Date(2026, 12, 9, 1, 0, 0, 0, time.UTC), APIKey: "secret-beta", Model: "beta", StatusCode: 502},
		{ID: "req-c", CreatedAt: time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC), APIKey: "secret-alpha", Model: "alpha", Provider: "provider-a", StatusCode: 200},
	}
	for _, request := range requests {
		if err := store.Record(request); err != nil {
			t.Fatal(err)
		}
	}
	alphaID := keyID("secret-alpha")
	summary, err := store.Summary("2026-12-09", "2026-12-09", alphaID)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Requests != 1 || len(summary.Models) != 1 || summary.Models[0].Model != "alpha" || len(summary.Days) != 1 {
		t.Fatalf("unexpected key/date summary: %+v", summary)
	}
	rows, err := store.Detail(alphaID, "2026-12-08", "2026-12-09")
	if err != nil || len(rows) != 2 {
		t.Fatalf("unexpected details: rows=%+v err=%v", rows, err)
	}
	var csv bytes.Buffer
	if err := WriteCSV(&csv, rows); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(csv.String(), "请求 ID,时间（UTC）,密钥 ID,模型,服务商,状态码,输入令牌,输出令牌,总令牌") || !strings.Contains(csv.String(), "req-a,") || strings.Contains(csv.String(), "secret-alpha") {
		t.Fatalf("CSV should contain request data without a raw key: %q", csv.String())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "secret-alpha") || strings.Contains(string(data), "secret-beta") {
		t.Fatalf("persistent records exposed a raw key: %s", data)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	keys := store.Keys()
	if len(keys) != 2 {
		t.Fatalf("expected two distinct opaque keys after reload, got %+v", keys)
	}
}
