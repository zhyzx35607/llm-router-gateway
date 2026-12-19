package request_curl

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func TestGenerateCreatesEquivalentEscapedRequests(t *testing.T) {
	temperature := 0.0
	maxTokens := 0
	request := Request{
		Model:       "model' $(touch /tmp/should-not-run)\n東京",
		Messages:    []Message{{Role: "user", Content: "Hello 'world'\n\"quoted\" <tag>"}},
		Temperature: &temperature,
		MaxTokens:   &maxTokens,
		Stream:      true,
	}

	examples, err := Generate("https://gateway.example/proxy/", request)
	if err != nil {
		t.Fatal(err)
	}
	endpoint := "https://gateway.example/proxy/v1/chat/completions"
	if !strings.Contains(examples.Curl, "--request POST") || !strings.Contains(examples.Curl, shellQuote(endpoint)) {
		t.Fatalf("curl example does not post to the gateway endpoint:\n%s", examples.Curl)
	}
	if !strings.Contains(examples.Python, "requests.post(url") || !strings.Contains(examples.Python, endpoint) {
		t.Fatalf("Python example does not post to the gateway endpoint:\n%s", examples.Python)
	}
	if !strings.Contains(examples.JavaScript, `method: "POST"`) || !strings.Contains(examples.JavaScript, endpoint) {
		t.Fatalf("JavaScript example does not post to the gateway endpoint:\n%s", examples.JavaScript)
	}
	if !strings.Contains(examples.Curl, "curl -N --request POST") {
		t.Errorf("streaming cURL example is missing -N:\n%s", examples.Curl)
	}
	if !strings.Contains(examples.Curl, "--fail-with-body") {
		t.Errorf("cURL example does not return failure for HTTP error responses:\n%s", examples.Curl)
	}
	for _, expected := range []string{"stream=True", "response.iter_lines()", "if not data:", "[DONE]", "if not choices:"} {
		if !strings.Contains(examples.Python, expected) {
			t.Errorf("streaming Python example is missing %q", expected)
		}
	}
	if strings.Contains(examples.Python, "response.json()") {
		t.Error("streaming Python example should not parse the entire response as JSON")
	}
	if !strings.Contains(examples.JavaScript, "response.body.getReader()") || !strings.Contains(examples.JavaScript, `line.startsWith("data:")`) || !strings.Contains(examples.JavaScript, `data === "[DONE]"`) || strings.Contains(examples.JavaScript, "response.json()") {
		t.Errorf("streaming JavaScript example does not consume SSE chunks:\n%s", examples.JavaScript)
	}
	for language, example := range map[string]string{
		"cURL": examples.Curl, "Python": examples.Python, "JavaScript": examples.JavaScript,
	} {
		if !strings.Contains(example, "请先设置环境变量 GATEWAY_API_KEY") || !strings.Contains(example, "Authorization") {
			t.Errorf("%s example is missing the key prompt or authorization header:\n%s", language, example)
		}
		if strings.Contains(example, "provider-secret") {
			t.Errorf("%s example contains a provider secret", language)
		}
	}

	wantBody, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(examples.Curl, "--data-raw "+shellQuote(string(wantBody))) {
		t.Error("cURL example does not contain the safely quoted JSON request body")
	}
	for language, body := range map[string]string{
		"Python":     decodedStringLiteral(t, examples.Python, "payload = json.loads(", ")"),
		"JavaScript": decodedStringLiteral(t, examples.JavaScript, "    body: ", ","),
	} {
		if body != string(wantBody) {
			t.Errorf("%s body mismatch\n got: %s\nwant: %s", language, body, wantBody)
		}
	}

	var decoded Request
	if err := json.Unmarshal(wantBody, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Temperature == nil || *decoded.Temperature != 0 || decoded.MaxTokens == nil || *decoded.MaxTokens != 0 || !decoded.Stream {
		t.Fatalf("optional values or stream flag were not preserved: %+v", decoded)
	}
}

func TestGenerateRejectsCredentialFieldsWithoutRejectingSimilarNames(t *testing.T) {
	for _, field := range []string{"api_key", "Authorization", "auth_token", "session_cookie"} {
		t.Run(field, func(t *testing.T) {
			request := Request{
				Model:            "local",
				Messages:         []Message{{Role: "user", Content: "hello"}},
				AdditionalFields: map[string]json.RawMessage{field: json.RawMessage(`"do-not-export"`)},
			}
			if _, err := Generate("https://gateway.example", request); err == nil {
				t.Fatalf("Generate accepted credential field %q", field)
			}
		})
	}

	request := Request{
		Model:    "local",
		Messages: []Message{{Role: "user", Content: "hello", AdditionalFields: map[string]json.RawMessage{"author": json.RawMessage(`"Ada"`)}}},
		AdditionalFields: map[string]json.RawMessage{
			"tool": json.RawMessage(`{"name":"lookup","author":"Ada"}`),
		},
	}
	examples, err := Generate("https://gateway.example", request)
	if err != nil {
		t.Fatalf("Generate rejected non-credential author fields: %v", err)
	}
	if !strings.Contains(examples.Curl, `"author":"Ada"`) {
		t.Fatalf("generated request omitted author fields:\n%s", examples.Curl)
	}
}

func TestGenerateNonStreamingUsesJSONResponses(t *testing.T) {
	examples, err := Generate("http://gateway.example", Request{
		Model: "example", Messages: []Message{{Role: "user", Content: "hello"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(examples.Curl, "curl -N") {
		t.Errorf("non-streaming cURL example unexpectedly disables buffering:\n%s", examples.Curl)
	}
	if !strings.Contains(examples.Python, "response = requests.post(url, headers=headers, json=payload)") || !strings.Contains(examples.Python, "response.json()") || strings.Contains(examples.Python, "iter_lines") {
		t.Errorf("non-streaming Python example does not use a JSON response:\n%s", examples.Python)
	}
	if !strings.Contains(examples.JavaScript, "response.json()") || strings.Contains(examples.JavaScript, "getReader()") {
		t.Errorf("non-streaming JavaScript example does not use a JSON response:\n%s", examples.JavaScript)
	}
}

func TestGeneratePreservesAdditionalRequestFields(t *testing.T) {
	requestJSON := []byte(`{"model":"example","messages":[{"role":"user","content":"hello"}],"tools":[{"type":"function","function":{"name":"lookup","parameters":{"type":"object"}}}],"tool_choice":{"type":"function","function":{"name":"lookup"}},"response_format":{"type":"json_schema","json_schema":{"name":"answer","strict":true}},"vendor_options":{"reasoning_effort":"high","metadata":{"trace":true}}}`)
	var request Request
	if err := json.Unmarshal(requestJSON, &request); err != nil {
		t.Fatalf("decode request: %v", err)
	}

	examples, err := Generate("https://gateway.example", request)
	if err != nil {
		t.Fatal(err)
	}
	wantBody, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(examples.Curl, "--data-raw "+shellQuote(string(wantBody))) {
		t.Errorf("cURL example dropped additional request fields:\n%s", examples.Curl)
	}
	for language, body := range map[string]string{
		"Python":     decodedStringLiteral(t, examples.Python, "payload = json.loads(", ")"),
		"JavaScript": decodedStringLiteral(t, examples.JavaScript, "    body: ", ","),
	} {
		if body != string(wantBody) {
			t.Errorf("%s body dropped additional request fields\n got: %s\nwant: %s", language, body, wantBody)
		}
	}
	for _, expected := range []string{
		`"tools":[{"type":"function","function":{"name":"lookup","parameters":{"type":"object"}}}]`,
		`"tool_choice":{"type":"function","function":{"name":"lookup"}}`,
		`"response_format":{"type":"json_schema","json_schema":{"name":"answer","strict":true}}`,
		`"vendor_options":{"reasoning_effort":"high","metadata":{"trace":true}}`,
	} {
		if !strings.Contains(string(wantBody), expected) {
			t.Errorf("generated request body does not contain preserved field %s: %s", expected, wantBody)
		}
	}
}

func TestGeneratePreservesStructuredMessageContentAndFields(t *testing.T) {
	requestJSON := []byte(`{"model":"example","messages":[{"role":"user","content":[{"type":"text","text":"你好：'单引号' 和 \"双引号\"\n第二行"},{"type":"image_url","image_url":{"url":"https://example.test/image.png","detail":"high"}}],"name":"caller","tool_call_id":"call-1","metadata":{"source":"dashboard"}}]}`)
	var request Request
	if err := json.Unmarshal(requestJSON, &request); err != nil {
		t.Fatalf("decode request: %v", err)
	}

	examples, err := Generate("https://gateway.example", request)
	if err != nil {
		t.Fatal(err)
	}
	wantBody, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(examples.Curl, "--data-raw "+shellQuote(string(wantBody))) {
		t.Errorf("cURL example dropped structured content or message fields:\n%s", examples.Curl)
	}
	if strings.Contains(string(wantBody), `"Role"`) || strings.Contains(string(wantBody), `"Content"`) {
		t.Errorf("message field aliases were duplicated: %s", wantBody)
	}
}

func TestGenerateRejectsInvalidBaseURLsAndIncompleteRequests(t *testing.T) {
	request := Request{Model: "example", Messages: []Message{{Role: "user", Content: "hello"}}}
	for _, baseURL := range []string{
		"", "//gateway.example", "ftp://gateway.example", "http://user:password@gateway.example",
		"https://gateway.example?key=secret", "https://gateway.example/path#fragment",
	} {
		if _, err := Generate(baseURL, request); err == nil {
			t.Errorf("Generate(%q, valid request) returned no error", baseURL)
		}
	}

	incompleteRequests := []Request{
		{Messages: request.Messages},
		{Model: request.Model},
		{Model: request.Model, Messages: []Message{{Content: "hello"}}},
	}
	for _, incomplete := range incompleteRequests {
		if _, err := Generate("http://gateway.example", incomplete); err == nil {
			t.Errorf("Generate with incomplete request %+v returned no error", incomplete)
		}
	}

	notJSONNumber := math.NaN()
	request.Temperature = &notJSONNumber
	if _, err := Generate("http://gateway.example", request); err == nil {
		t.Fatal("Generate with a non-finite temperature returned no error")
	}
}

func decodedStringLiteral(t *testing.T, source, prefix, suffix string) string {
	t.Helper()
	start := strings.Index(source, prefix)
	if start < 0 {
		t.Fatalf("source does not contain %q:\n%s", prefix, source)
	}
	start += len(prefix)
	rest := source[start:]
	end := strings.Index(rest, "\n")
	if end < 0 {
		t.Fatalf("source does not contain a line ending after %q:\n%s", prefix, source)
	}
	literal := strings.TrimSuffix(rest[:end], suffix)
	if literal == rest[:end] {
		t.Fatalf("source line does not end with %q after %q:\n%s", suffix, prefix, source)
	}
	var decoded string
	if err := json.Unmarshal([]byte(literal), &decoded); err != nil {
		t.Fatalf("decode generated string literal %q: %v", literal, err)
	}
	return decoded
}
