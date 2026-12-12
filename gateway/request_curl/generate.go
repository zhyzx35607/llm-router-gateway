// Package request_curl generates request examples for the local gateway.
package request_curl

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

const authorizationEnvironmentVariable = "GATEWAY_API_KEY"

// Message is one chat-completion message.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Request contains the chat-completion fields used by the generated examples.
type Request struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	Temperature *float64  `json:"temperature,omitempty"`
	MaxTokens   *int      `json:"max_tokens,omitempty"`
	Stream      bool      `json:"stream"`
}

// Examples contains equivalent requests in three commonly used languages.
type Examples struct {
	Curl       string `json:"curl"`
	Python     string `json:"python"`
	JavaScript string `json:"javascript"`
}

type chatCompletionRequest struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	Temperature *float64  `json:"temperature,omitempty"`
	MaxTokens   *int      `json:"max_tokens,omitempty"`
	Stream      bool      `json:"stream"`
}

// Generate builds equivalent requests to the gateway's chat-completions endpoint.
// The generated examples read gateway authentication from GATEWAY_API_KEY.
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

	body, err := json.Marshal(chatCompletionRequest{
		Model: req.Model, Messages: req.Messages, Temperature: req.Temperature,
		MaxTokens: req.MaxTokens, Stream: req.Stream,
	})
	if err != nil {
		return Examples{}, fmt.Errorf("encode request body: %w", err)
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
	return ": \"${" + authorizationEnvironmentVariable + ":?Set " + authorizationEnvironmentVariable + " before running this example}\"\n" +
		"curl " + curlFlags + " \\\n" +
		"  --url " + shellQuote(endpoint) + " \\\n" +
		"  --header \"Authorization: Bearer ${" + authorizationEnvironmentVariable + "}\" \\\n" +
		"  --header 'Content-Type: application/json' \\\n" +
		"  --data-raw " + shellQuote(body)
}

func pythonExample(urlLiteral, bodyLiteral string, stream bool) string {
	example := "import json\nimport os\nimport requests\n\n" +
		"url = " + urlLiteral + "\n" +
		"payload = json.loads(" + bodyLiteral + ")\n" +
		"headers = {\n" +
		"    \"Authorization\": f\"Bearer {os.environ['" + authorizationEnvironmentVariable + "']}\",\n" +
		"    \"Content-Type\": \"application/json\",\n" +
		"}\n\n"
	if stream {
		return example +
			"with requests.post(url, headers=headers, json=payload, stream=True) as response:\n" +
			"    response.raise_for_status()\n" +
			"    for line in response.iter_lines():\n" +
			"        if not line or not line.startswith(b\"data:\"):\n" +
			"            continue\n" +
			"        data = line[5:].strip().decode(\"utf-8\")\n" +
			"        if data == \"[DONE]\":\n" +
			"            break\n" +
			"        chunk = json.loads(data)\n" +
			"        content = chunk.get(\"choices\", [{}])[0].get(\"delta\", {}).get(\"content\")\n" +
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
		"    throw new Error(\"Set " + authorizationEnvironmentVariable + " before running this example.\");\n" +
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
		"    throw new Error(`Gateway request failed with status ${response.status}`);\n" +
		"  }\n"
	if stream {
		example +=
			"  if (!response.body) {\n" +
				"    throw new Error(\"Gateway returned an empty streaming response.\");\n" +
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
