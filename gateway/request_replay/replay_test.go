package request_replay

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSanitizeRequestPreservesOrdinaryFieldsAndHeaders(t *testing.T) {
	input := []byte(`{"model":"local","config":{"key":"ordinary","temperature":0.2},"api_key":"top-secret","headers":{"Authorization":"Bearer header-secret","Content-Type":"application/json","X-Trace":"trace-id","key":"header-secret"},"messages":[{"role":"user","content":"hello","metadata":{"client_secret":"nested-secret","label":"keep"}}],"endpoint":"https://user:pass@example.test/v1?api_key=url-secret&ok=1"}`)
	clean, err := SanitizeRequestJSON(input)
	if err != nil {
		t.Fatalf("sanitize request: %v", err)
	}
	text := string(clean)
	for _, secret := range []string{"top-secret", "header-secret", "nested-secret", "url-secret", "user:pass"} {
		if strings.Contains(text, secret) {
			t.Fatalf("sanitized request contains %q: %s", secret, text)
		}
	}
	var decoded map[string]any
	if err := json.Unmarshal(clean, &decoded); err != nil {
		t.Fatalf("decode sanitized request: %v", err)
	}
	if got := decoded["config"].(map[string]any)["key"]; got != "ordinary" {
		t.Fatalf("ordinary config key = %#v", got)
	}
	headers := decoded["headers"].(map[string]any)
	if headers["Content-Type"] != "application/json" || headers["X-Trace"] != "trace-id" {
		t.Fatalf("ordinary headers were not preserved: %#v", headers)
	}
	if _, ok := headers["Authorization"]; ok {
		t.Fatal("authorization header was preserved")
	}
	if _, ok := headers["key"]; ok {
		t.Fatal("generic key header was preserved")
	}
	if endpoint := decoded["endpoint"].(string); endpoint != "https://example.test/v1?ok=1" {
		t.Fatalf("sanitized endpoint = %q", endpoint)
	}
}

func TestSanitizeRequestRemovesEncodedAndLegacyURLCredentials(t *testing.T) {
	input := []byte(`{"endpoint":"https://user:pass@example.test/v1?api_key=url-secret;ok=1&%61ccess_token=token-secret&client_secret=client-secret"}`)
	clean, err := SanitizeRequestJSON(input)
	if err != nil {
		t.Fatalf("sanitize request: %v", err)
	}
	text := string(clean)
	for _, secret := range []string{"user:pass", "url-secret", "token-secret", "client-secret"} {
		if strings.Contains(text, secret) {
			t.Fatalf("sanitized request contains %q: %s", secret, text)
		}
	}
	if !strings.Contains(text, "ok=1") {
		t.Fatalf("sanitized request lost ordinary URL parameter: %s", text)
	}
}

func TestCaptureSanitizesCopiedFields(t *testing.T) {
	input := map[string]json.RawMessage{
		"messages": json.RawMessage(`[{"role":"user","content":"hello","api_key":"capture-secret"}]`),
		"headers":  json.RawMessage(`{"Content-Type":"application/json","Authorization":"Bearer capture-header-secret"}`),
		"stream":   json.RawMessage(`true`),
	}
	got := Capture(input, "local", "balanced", "provider-a")
	if len(got) == 0 {
		t.Fatal("Capture returned no snapshot")
	}
	text := string(got)
	for _, secret := range []string{"capture-secret", "capture-header-secret"} {
		if strings.Contains(text, secret) {
			t.Fatalf("capture contains %q: %s", secret, text)
		}
	}
	var decoded map[string]any
	if err := json.Unmarshal(got, &decoded); err != nil {
		t.Fatalf("decode capture: %v", err)
	}
	if decoded["model"] != "local" || decoded["router_provider"] != "provider-a" {
		t.Fatalf("capture route fields = %#v", decoded)
	}
	if _, ok := decoded["router_profile"]; ok {
		t.Fatal("capture included profile when provider was selected")
	}
}

func TestSanitizeCurlRemovesCredentials(t *testing.T) {
	command := `curl -H 'Authorization: Bearer curl-secret' -H 'Content-Type: application/json' 'https://user:pass@example.test/v1?api_key=query-secret&ok=1' --data '{"api_key":"body-secret","value":"keep"}'`
	clean := SanitizeCurl(command)
	for _, secret := range []string{"curl-secret", "pass@example", "query-secret", "body-secret"} {
		if strings.Contains(clean, secret) {
			t.Fatalf("sanitized cURL contains %q: %s", secret, clean)
		}
	}
	for _, expected := range []string{"Content-Type: application/json", "ok=1", `"value":"keep"`} {
		if !strings.Contains(clean, expected) {
			t.Fatalf("sanitized cURL lost %q: %s", expected, clean)
		}
	}
}

func TestSanitizeCurlRemovesCredentialVariants(t *testing.T) {
	command := `curl -H 'Cookie: session=cookie-secret' -H 'X-Client-Secret: header-secret' 'https://example.test/v1?access_token=url-token&client_secret=url-secret&ok=1' --data '{"access_token":"body-token","client_secret":"body-secret","value":"keep"}'`
	clean := SanitizeCurl(command)
	for _, secret := range []string{"cookie-secret", "header-secret", "url-token", "url-secret", "body-token", "body-secret"} {
		if strings.Contains(clean, secret) {
			t.Fatalf("sanitized cURL contains %q: %s", secret, clean)
		}
	}
	for _, expected := range []string{"ok=1", `"value":"keep"`} {
		if !strings.Contains(clean, expected) {
			t.Fatalf("sanitized cURL lost %q: %s", expected, clean)
		}
	}
}

func TestSanitizeCurlRemovesEscapedQuotedJSONCredential(t *testing.T) {
	command := `curl --data '{"access_token":"part\"tail-secret","value":"keep"}'`
	clean := SanitizeCurl(command)
	for _, secret := range []string{"part", "tail-secret"} {
		if strings.Contains(clean, secret) {
			t.Fatalf("sanitized cURL contains %q: %s", secret, clean)
		}
	}
	if !strings.Contains(clean, `"access_token":"[REDACTED]"`) || !strings.Contains(clean, `"value":"keep"`) {
		t.Fatalf("sanitized cURL did not preserve expected JSON fields: %s", clean)
	}
}

func TestBundleRoundTripAndImportRejectsCredentials(t *testing.T) {
	request := json.RawMessage(`{"model":"local","messages":[{"role":"user","content":"hello"}]}`)
	data, err := ExportBundleWithDetails(request, Metadata{Model: "local", RouterProvider: "public"}, `curl --header 'Content-Type: application/json' https://example.test`, ResponseSummary{Status: 200, Content: "ok"})
	if err != nil {
		t.Fatalf("export bundle: %v", err)
	}
	bundle, err := ImportBundle(data)
	if err != nil {
		t.Fatalf("import bundle: %v", err)
	}
	if bundle.Metadata.RouterProvider != "public" {
		t.Fatalf("round trip bundle = %+v", bundle)
	}
	var gotRequest, wantRequest any
	if err := json.Unmarshal(bundle.Request, &gotRequest); err != nil {
		t.Fatalf("decode imported request: %v", err)
	}
	if err := json.Unmarshal(request, &wantRequest); err != nil {
		t.Fatalf("decode original request: %v", err)
	}
	if !jsonEqual(gotRequest, wantRequest) {
		t.Fatalf("round trip request = %s, want %s", bundle.Request, request)
	}

	var envelope map[string]any
	if err := json.Unmarshal(data, &envelope); err != nil {
		t.Fatalf("decode exported bundle: %v", err)
	}
	envelope["request"] = map[string]any{"model": "local", "api_key": "import-secret"}
	bad, _ := json.Marshal(envelope)
	if _, err := ImportBundle(bad); err == nil || !strings.Contains(err.Error(), "认证信息") {
		t.Fatalf("credential import error = %v", err)
	}
}

func jsonEqual(left, right any) bool {
	leftJSON, _ := json.Marshal(left)
	rightJSON, _ := json.Marshal(right)
	return string(leftJSON) == string(rightJSON)
}

func TestImportBundleRejectsMalformedAndTrailingData(t *testing.T) {
	for _, input := range []string{"{", `{"version":1}{}`} {
		if _, err := ImportBundle([]byte(input)); err == nil {
			t.Fatalf("ImportBundle(%q) succeeded", input)
		}
	}
}

func TestImportBundleRejectsNullCurlWithActionableChineseError(t *testing.T) {
	data, err := ExportBundle(json.RawMessage(`{"model":"local"}`), Metadata{})
	if err != nil {
		t.Fatalf("export bundle: %v", err)
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(data, &envelope); err != nil {
		t.Fatalf("decode exported bundle: %v", err)
	}
	envelope["curl"] = json.RawMessage(`null`)
	data, err = json.Marshal(envelope)
	if err != nil {
		t.Fatalf("encode bundle: %v", err)
	}
	if _, err := ImportBundle(data); err == nil || !strings.Contains(err.Error(), "导入失败") || !strings.Contains(err.Error(), "cURL 字段格式无效") || !strings.Contains(err.Error(), "重新导出") {
		t.Fatalf("invalid cURL error = %v", err)
	}
}

func TestResponseSummaryTruncatesUTF8(t *testing.T) {
	long := strings.Repeat("界", MaxResponseContentBytes)
	data, err := ExportBundleWithDetails(json.RawMessage(`{"model":"local"}`), Metadata{}, "", ResponseSummary{Content: long})
	if err != nil {
		t.Fatalf("export bundle: %v", err)
	}
	bundle, err := ImportBundle(data)
	if err != nil {
		t.Fatalf("import bundle: %v", err)
	}
	if len(bundle.ResponseSummary.Content) > MaxResponseContentBytes || !json.Valid([]byte(`"`+bundle.ResponseSummary.Content+`"`)) {
		t.Fatalf("response content was not bounded valid UTF-8: %d", len(bundle.ResponseSummary.Content))
	}
}
