package gateway

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadConfigRejectsAmbiguousAliasesAndWhitespaceNames(t *testing.T) {
	tests := []struct {
		name       string
		provider   string
		models     string
		wantErrSub string
	}{
		{
			name: "case-insensitive duplicate",
			models: `      - alias: preferred
        model: first
      - alias: PREFERRED
        model: second
`,
			wantErrSub: "configured more than once",
		},
		{
			name: "unicode case-fold duplicate",
			models: `      - alias: σ
        model: first
      - alias: ς
        model: second
`,
			wantErrSub: "configured more than once",
		},
		{
			name: "surrounding whitespace",
			models: `      - alias: " preferred "
        model: first
`,
			wantErrSub: "surrounding whitespace",
		},
		{
			name:       "provider surrounding whitespace",
			provider:   `" test "`,
			models:     "      - alias: preferred\n        model: first\n",
			wantErrSub: "provider name",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			configPath := filepath.Join(t.TempDir(), "gateway.yaml")
			provider := test.provider
			if provider == "" {
				provider = "test"
			}
			config := "providers:\n  - name: " + provider + "\n    base_url: http://127.0.0.1:1/v1\n    models:\n" + test.models
			if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
				t.Fatal(err)
			}

			if _, err := LoadConfig(configPath); err == nil || !strings.Contains(err.Error(), test.wantErrSub) {
				t.Fatalf("LoadConfig error = %v, want substring %q", err, test.wantErrSub)
			}
		})
	}
}
