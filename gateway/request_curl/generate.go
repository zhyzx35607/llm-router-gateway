// Package request_curl generates request examples for the local gateway.
package request_curl

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode"
)

const (
	authorizationEnvironmentVariable = "GATEWAY_API_KEY"
	missingKeyMessage                = "请先设置环境变量 " + authorizationEnvironmentVariable
)

// Message is one chat-completion message.
type Message struct {
	Role             string                     `json:"role"`
	Content          any                        `json:"content"`
	AdditionalFields map[string]json.RawMessage `json:"-"`
}

func (message *Message) UnmarshalJSON(data []byte) error {
	type messageFields Message
	var decoded messageFields
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	for key := range fields {
		if isMessageField(key) {
			delete(fields, key)
		}
	}
	if len(fields) == 0 {
		fields = nil
	}
	decoded.AdditionalFields = fields
	*message = Message(decoded)
	return nil
}

func (message Message) MarshalJSON() ([]byte, error) {
	type messageFields Message
	data, err := json.Marshal(messageFields(message))
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, err
	}
	for key, value := range message.AdditionalFields {
		if !isMessageField(key) {
			fields[key] = value
		}
	}
	return json.Marshal(fields)
}

func isMessageField(key string) bool {
	switch strings.ToLower(key) {
	case "role", "content":
		return true
	default:
		return false
	}
}

// Request contains the chat-completion fields used by the generated examples.
type Request struct {
	Model            string                     `json:"model"`
	Messages         []Message                  `json:"messages"`
	Temperature      *float64                   `json:"temperature,omitempty"`
	MaxTokens        *int                       `json:"max_tokens,omitempty"`
	Stream           bool                       `json:"stream"`
	AdditionalFields map[string]json.RawMessage `json:"-"`
}

func (req *Request) UnmarshalJSON(data []byte) error {
	type requestFields Request
	var decoded requestFields
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	for key := range fields {
		if isRequestField(key) {
			delete(fields, key)
		}
	}
	if len(fields) == 0 {
		fields = nil
	}
	decoded.AdditionalFields = fields
	*req = Request(decoded)
	return nil
}

func (req Request) MarshalJSON() ([]byte, error) {
	type requestFields Request
	data, err := json.Marshal(requestFields(req))
	if err != nil {
		return nil, err
	}
	fields := make(map[string]json.RawMessage)
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, err
	}
	for key, value := range req.AdditionalFields {
		if !isRequestField(key) {
			fields[key] = value
		}
	}
	return json.Marshal(fields)
}

func isRequestField(key string) bool {
	switch strings.ToLower(key) {
	case "model", "messages", "temperature", "max_tokens", "stream":
		return true
	default:
		return false
	}
}

// Examples contains equivalent requests in three commonly used languages.
type Examples struct {
	Curl       string `json:"curl"`
	Python     string `json:"python"`
	JavaScript string `json:"javascript"`
}

// Generate builds equivalent requests to the gateway's chat-completions endpoint.
// The generated examples use GATEWAY_API_KEY to label client usage.
func Generate(baseURL string, req Request) (Examples, error) {
	endpoint, err := chatCompletionsURL(baseURL)
	if err != nil {
		return Examples{}, err
	}
	if strings.TrimSpace(req.Model) == "" {
		return Examples{}, errors.New("model is required")
	}
	if len(req.Messages) == 0 {
		return Examples{}, errors.New("at least one message is required")
	}
	for index, message := range req.Messages {
		if strings.TrimSpace(message.Role) == "" {
			return Examples{}, fmt.Errorf("message %d role is required", index)
		}
	}

	body, err := json.Marshal(req)
	if err != nil {
		return Examples{}, fmt.Errorf("encode request body: %w", err)
	}
	var decodedBody any
	if err := json.Unmarshal(body, &decodedBody); err != nil {
		return Examples{}, fmt.Errorf("decode request body: %w", err)
	}
	if containsCredentialFields(decodedBody) {
		return Examples{}, errors.New("request must not contain credential fields")
	}
	urlLiteral, err := json.Marshal(endpoint)
	if err != nil {
		return Examples{}, fmt.Errorf("encode endpoint: %w", err)
	}
	bodyLiteral, err := json.Marshal(string(body))
	if err != nil {
		return Examples{}, fmt.Errorf("encode request body literal: %w", err)
	}

	return Examples{
		Curl:       curlExample(endpoint, string(body), req.Stream),
		Python:     pythonExample(string(urlLiteral), string(bodyLiteral), req.Stream),
		JavaScript: javascriptExample(string(urlLiteral), string(bodyLiteral), req.Stream),
	}, nil
}

func containsCredentialFields(value any) bool {
	switch nested := value.(type) {
	case map[string]any:
		for key, child := range nested {
			if isCredentialField(key) || containsCredentialFields(child) {
				return true
			}
		}
	case []any:
		for _, child := range nested {
			if containsCredentialFields(child) {
				return true
			}
		}
	}
	return false
}

func isCredentialField(key string) bool {
	var normalized strings.Builder
	for _, character := range strings.ToLower(key) {
		if unicode.IsLetter(character) || unicode.IsDigit(character) {
			normalized.WriteRune(character)
		}
	}
	key = normalized.String()
	for _, marker := range []string{
		"apikey", "apitoken", "authorization", "accesstoken", "refreshtoken",
		"clienttoken", "bearertoken", "idtoken", "secret", "password",
		"credential", "privatekey", "accesskey", "cookie", "oauthtoken",
	} {
		if strings.Contains(key, marker) {
			return true
		}
	}
	switch key {
	case "auth", "authentication", "token", "bearer":
		return true
	}
	if strings.HasPrefix(key, "auth") {
		for _, suffix := range []string{"token", "key", "header", "secret", "credential"} {
			if strings.Contains(strings.TrimPrefix(key, "auth"), suffix) {
				return true
			}
		}
	}
	return false
}

func chatCompletionsURL(baseURL string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return "", fmt.Errorf("invalid gateway base URL: %w", err)
	}
	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", errors.New("gateway base URL must be an absolute HTTP or HTTPS URL")
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", errors.New("gateway base URL cannot include credentials, a query, or a fragment")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/") + "/v1/chat/completions"
	parsed.RawPath = ""
	return parsed.String(), nil
}

func curlExample(endpoint, body string, stream bool) string {
	curlFlags := "--request POST"
	if stream {
		curlFlags = "-N " + curlFlags
	}
	return ": \"${" + authorizationEnvironmentVariable + ":?" + missingKeyMessage + "}\"\n" +
		"curl " + curlFlags + " \\\n" +
		"  --fail-with-body \\\n" +
		"  --url " + shellQuote(endpoint) + " \\\n" +
		"  --header \"Authorization: Bearer ${" + authorizationEnvironmentVariable + "}\" \\\n" +
		"  --header 'Content-Type: application/json' \\\n" +
		"  --data-raw " + shellQuote(body)
}

func pythonExample(urlLiteral, bodyLiteral string, stream bool) string {
	example := "import json\nimport os\nimport requests\n\n" +
		"api_key = os.environ.get(\"" + authorizationEnvironmentVariable + "\")\n" +
		"if not api_key:\n" +
		"    raise SystemExit(\"" + missingKeyMessage + "\")\n\n" +
		"url = " + urlLiteral + "\n" +
		"payload = json.loads(" + bodyLiteral + ")\n" +
		"headers = {\n" +
		"    \"Authorization\": f\"Bearer {api_key}\",\n" +
		"    \"Content-Type\": \"application/json\",\n" +
		"}\n\n"
	if stream {
		return example +
			"with requests.post(url, headers=headers, json=payload, stream=True) as response:\n" +
			"    response.raise_for_status()\n" +
			"    for line in response.iter_lines():\n" +
			"        if not line.startswith(b\"data:\"):\n" +
			"            continue\n" +
			"        data = line[5:].strip().decode(\"utf-8\")\n" +
			"        if not data:\n" +
			"            continue\n" +
			"        if data == \"[DONE]\":\n" +
			"            break\n" +
			"        choices = json.loads(data).get(\"choices\")\n" +
			"        if not choices:\n" +
			"            continue\n" +
			"        content = choices[0].get(\"delta\", {}).get(\"content\")\n" +
			"        if isinstance(content, str):\n" +
			"            print(content, end=\"\", flush=True)\n" +
			"print()"
	}
	return example +
		"response = requests.post(url, headers=headers, json=payload)\n" +
		"response.raise_for_status()\n" +
		"print(response.json())"
}

func javascriptExample(urlLiteral, bodyLiteral string, stream bool) string {
	example := "async function main() {\n" +
		"  const apiKey = process.env." + authorizationEnvironmentVariable + ";\n" +
		"  if (!apiKey) {\n" +
		"    throw new Error(\"" + missingKeyMessage + "\");\n" +
		"  }\n\n" +
		"  const response = await fetch(" + urlLiteral + ", {\n" +
		"    method: \"POST\",\n" +
		"    headers: {\n" +
		"      \"Authorization\": `Bearer ${apiKey}`,\n" +
		"      \"Content-Type\": \"application/json\",\n" +
		"    },\n" +
		"    body: " + bodyLiteral + ",\n" +
		"  });\n" +
		"  if (!response.ok) {\n" +
		"    throw new Error(`网关请求失败，HTTP 状态码：${response.status}`);\n" +
		"  }\n"
	if stream {
		example +=
			"  if (!response.body) {\n" +
				"    throw new Error(\"网关返回的流式响应为空。\");\n" +
				"  }\n" +
				"  const reader = response.body.getReader();\n" +
				"  const decoder = new TextDecoder();\n" +
				"  let buffer = \"\";\n" +
				"  let finished = false;\n" +
				"  while (!finished) {\n" +
				"    const { value, done } = await reader.read();\n" +
				"    buffer += decoder.decode(value, { stream: !done });\n" +
				"    if (done) buffer += \"\\n\";\n" +
				"    const lines = buffer.split(/\\r?\\n/);\n" +
				"    buffer = lines.pop() ?? \"\";\n" +
				"    for (const line of lines) {\n" +
				"      if (!line.startsWith(\"data:\")) continue;\n" +
				"      const data = line.slice(5).trim();\n" +
				"      if (!data) continue;\n" +
				"      if (data === \"[DONE]\") {\n" +
				"        finished = true;\n" +
				"        break;\n" +
				"      }\n" +
				"      const chunk = JSON.parse(data);\n" +
				"      const content = chunk.choices?.[0]?.delta?.content;\n" +
				"      if (typeof content === \"string\") process.stdout.write(content);\n" +
				"    }\n" +
				"    if (done) finished = true;\n" +
				"  }\n" +
				"  process.stdout.write(\"\\n\");\n"
	} else {
		example += "  console.log(await response.json());\n"
	}
	example +=
		"}\n\n" +
			"main().catch((error) => {\n" +
			"  console.error(error);\n" +
			"  process.exitCode = 1;\n" +
			"});"
	return example
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}
