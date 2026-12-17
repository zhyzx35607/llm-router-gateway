package gateway

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadUsageRecordsResolvesConfiguredPath(t *testing.T) {
	for _, configuredPath := range []string{"", "custom/usage-data.json", "custom/extensionless"} {
		t.Run(configuredPath, func(t *testing.T) {
			directory := t.TempDir()
			usagePath := configuredPath
			if usagePath == "" {
				usagePath = "usage-costs.json"
			}
			logPath := filepath.Join(directory, usagePath[:len(usagePath)-len(filepath.Ext(usagePath))]+".jsonl")
			if err := os.MkdirAll(filepath.Dir(logPath), 0o700); err != nil {
				t.Fatal(err)
			}
			data := `{"id":"one","created_at":"2026-12-16T10:00:00Z","model":"assistant","status":"completed"}` + "\n"
			if err := os.WriteFile(logPath, []byte(data), 0o400); err != nil {
				t.Fatal(err)
			}
			configPath := filepath.Join(directory, "gateway.yaml")
			if err := os.WriteFile(configPath, []byte(fmt.Sprintf("usage_costs: %q\n", configuredPath)), 0o400); err != nil {
				t.Fatal(err)
			}
			records, err := ReadUsageRecords(configPath)
			if err != nil || len(records) != 1 || records[0].Model != "assistant" {
				t.Fatalf("ReadUsageRecords() = %+v, %v", records, err)
			}
		})
	}
}

func TestReadUsageRecordsIgnoresUnrelatedConfigFields(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "gateway.yaml")
	config := "providers:\n  - api_key: !!int FAKE_SECRET_FOR_REVIEW\n"
	if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := ReadUsageRecords(configPath)
	if err != nil || len(got) != 0 {
		t.Fatalf("ReadUsageRecords() = %v, %v", got, err)
	}
}

func TestReadUsageRecordsErrorsHideConfigAndRecordContents(t *testing.T) {
	const secret = "FAKE_SECRET_FOR_REVIEW"
	for _, test := range []struct {
		name      string
		config    string
		records   string
		wantError string
	}{
		{
			name:      "duplicate config key",
			config:    secret + ": first\n" + secret + ": second\n",
			wantError: "无法解析配置文件",
		},
		{
			name:      "invalid config type",
			config:    "usage_costs:\n  " + secret + ": value\n",
			wantError: "无法解析配置文件",
		},
		{
			name:      "invalid record",
			config:    "{}\n",
			records:   `{"status_code":123456789012345678901234567890}` + "\n",
			wantError: "无法读取请求记录",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			directory := t.TempDir()
			configPath := filepath.Join(directory, "gateway.yaml")
			if err := os.WriteFile(configPath, []byte(test.config), 0o600); err != nil {
				t.Fatal(err)
			}
			if test.records != "" {
				if err := os.WriteFile(filepath.Join(directory, "usage-costs.jsonl"), []byte(test.records), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			_, err := ReadUsageRecords(configPath)
			if err == nil || !strings.Contains(err.Error(), test.wantError) {
				t.Fatalf("ReadUsageRecords() error = %v, want %q", err, test.wantError)
			}
			for _, privateValue := range []string{secret, "123456789012345678901234567890"} {
				if strings.Contains(err.Error(), privateValue) {
					t.Errorf("ReadUsageRecords() exposed private value %q: %v", privateValue, err)
				}
			}
		})
	}

	_, err := ReadUsageRecords(filepath.Join(t.TempDir(), secret+".yaml"))
	if err == nil || !strings.Contains(err.Error(), "无法读取配置文件") || strings.Contains(err.Error(), secret) {
		t.Errorf("ReadUsageRecords(missing) error = %v", err)
	}
}
