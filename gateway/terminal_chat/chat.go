package terminal_chat

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/user"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/internal/gateway"
)

// Options configures a terminal conversation with a running gateway.
type Options struct {
	BaseURL     string
	APIKey      string
	Model       string
	Session     string
	Export      string
	SessionsDir string
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
	Model   string `json:"model,omitempty"`
}

type Session struct {
	Name     string    `json:"name"`
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
}

type catalog struct {
	models  []string
	presets []string
}

// Run loads or creates a named session and exchanges turns with the running gateway.
func Run(ctx context.Context, config gateway.Config, input io.Reader, output, errorOutput io.Writer, options Options) error {
	baseURL, err := gatewayBaseURL(config.Address, options.BaseURL)
	if err != nil {
		return err
	}
	if options.Session == "" {
		options.Session = "default"
	}
	if err := validateSessionName(options.Session); err != nil {
		return err
	}
	if options.SessionsDir == "" {
		options.SessionsDir, err = defaultSessionsDir()
		if err != nil {
			return err
		}
	}

	client := &http.Client{}
	available, err := loadCatalog(ctx, client, baseURL, options.APIKey, config)
	if err != nil {
		return err
	}
	session, found, err := loadSession(options.SessionsDir, options.Session)
	if err != nil {
		return err
	}
	requestedModel := options.Model
	if requestedModel != "" {
		requestedModel = available.resolve(requestedModel)
		if requestedModel == "" {
			return fmt.Errorf("unknown model or preset %q", options.Model)
		}
	}
	if requestedModel == "" && found {
		requestedModel = session.Model
	}
	if requestedModel == "" {
		requestedModel = firstModel(available)
	}
	requestedModel = available.resolve(requestedModel)
	if requestedModel == "" {
		if found && session.Model != "" {
			fmt.Fprintf(errorOutput, "saved model %q is no longer available; using %s\n", session.Model, firstModel(available))
		}
		requestedModel = firstModel(available)
	}
	if requestedModel == "" {
		return errors.New("the gateway has no configured models or presets")
	}
	if !found {
		session = Session{Name: options.Session, Model: requestedModel, Messages: []Message{}}
	} else {
		session.Name = options.Session
		session.Model = requestedModel
	}
	if err := saveSession(options.SessionsDir, session); err != nil {
		return err
	}

	if found {
		fmt.Fprintf(output, "Resuming session %s\n", session.Name)
	} else {
		fmt.Fprintf(output, "Session %s\n", session.Name)
	}
	fmt.Fprintf(output, "Requested model: %s\n", session.Model)
	fmt.Fprintf(output, "Available models: %s\n", available.display())
	fmt.Fprintln(output, "Enter a message, using a blank line to send. Commands: /model NAME, /new [NAME], /export FILE, /exit, /help")

	reader := bufio.NewReader(input)
	var pending []string
	for {
		if len(pending) == 0 {
			_, _ = io.WriteString(output, "> ")
		} else {
			_, _ = io.WriteString(output, "... ")
		}
		line, readErr := reader.ReadString('\n')
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return fmt.Errorf("read chat input: %w", readErr)
		}
		eof := errors.Is(readErr, io.EOF)
		line = strings.TrimSuffix(line, "\n")
		line = strings.TrimSuffix(line, "\r")

		if len(pending) == 0 {
			exit, commandErr := runCommand(line, &session, &available, options, output, errorOutput)
			if commandErr != nil {
				return commandErr
			}
			if exit {
				break
			}
			if isCommand(line) {
				if eof {
					break
				}
				continue
			}
		}

		if strings.TrimSpace(line) == "" {
			if len(pending) > 0 {
				prompt := strings.Join(pending, "\n")
				if err := sendTurn(ctx, client, baseURL, options.APIKey, options.SessionsDir, &session, prompt, output); err != nil {
					fmt.Fprintf(errorOutput, "request failed: %v\n", err)
				}
				pending = nil
			}
		} else {
			pending = append(pending, line)
		}
		if eof {
			if len(pending) > 0 {
				if err := sendTurn(ctx, client, baseURL, options.APIKey, options.SessionsDir, &session, strings.Join(pending, "\n"), output); err != nil {
					fmt.Fprintf(errorOutput, "request failed: %v\n", err)
				}
			}
			break
		}
	}

	if err := saveSession(options.SessionsDir, session); err != nil {
		return err
	}
	if options.Export != "" {
		if err := exportMarkdown(options.Export, session); err != nil {
			return err
		}
		fmt.Fprintf(output, "Exported transcript to %s\n", options.Export)
	}
	return nil
}

func runCommand(line string, session *Session, available *catalog, options Options, output, errorOutput io.Writer) (bool, error) {
	command, argument, ok := splitCommand(line)
	if !ok {
		return false, nil
	}
	switch command {
	case "/exit":
		return true, nil
	case "/help":
		fmt.Fprintln(output, "Enter a message across one or more lines, then send it with a blank line.")
		fmt.Fprintln(output, "/model NAME changes the requested model for the next turn and later turns.")
		fmt.Fprintln(output, "/new [NAME] starts a new named conversation.")
		fmt.Fprintln(output, "/export FILE writes this conversation as Markdown.")
		fmt.Fprintln(output, "/exit saves and exits.")
		return false, nil
	case "/model":
		if argument == "" {
			fmt.Fprintf(output, "Requested model: %s\nAvailable models: %s\n", session.Model, available.display())
			return false, nil
		}
		model := available.resolve(argument)
		if model == "" {
			fmt.Fprintf(errorOutput, "unknown model or preset %q\n", argument)
			return false, nil
		}
		session.Model = model
		if err := saveSession(options.SessionsDir, *session); err != nil {
			return false, err
		}
		fmt.Fprintf(output, "Next turn will use %s\n", session.Model)
		return false, nil
	case "/new":
		name := argument
		if name == "" {
			var err error
			name, err = newSessionName(options.SessionsDir)
			if err != nil {
				return false, err
			}
		}
		if err := validateSessionName(name); err != nil {
			fmt.Fprintln(errorOutput, err)
			return false, nil
		}
		if _, err := os.Stat(sessionPath(options.SessionsDir, name)); err == nil {
			fmt.Fprintf(errorOutput, "session %q already exists; choose another name\n", name)
			return false, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return false, fmt.Errorf("check session %q: %w", name, err)
		}
		*session = Session{Name: name, Model: session.Model, Messages: []Message{}}
		if err := saveSession(options.SessionsDir, *session); err != nil {
			return false, err
		}
		fmt.Fprintf(output, "Started new session %s with model %s\n", session.Name, session.Model)
		return false, nil
	case "/export":
		if argument == "" {
			fmt.Fprintln(errorOutput, "usage: /export <file.md>")
			return false, nil
		}
		if err := exportMarkdown(argument, *session); err != nil {
			return false, err
		}
		fmt.Fprintf(output, "Exported transcript to %s\n", argument)
		return false, nil
	default:
		return false, nil
	}
}

func isCommand(line string) bool {
	command, _, ok := splitCommand(line)
	if !ok {
		return false
	}
	switch command {
	case "/exit", "/help", "/model", "/new", "/export":
		return true
	default:
		return false
	}
}

func splitCommand(line string) (string, string, bool) {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "/") {
		return "", "", false
	}
	command, argument, found := strings.Cut(trimmed, " ")
	if !found {
		return command, "", true
	}
	return command, strings.TrimSpace(argument), true
}

func sendTurn(ctx context.Context, client *http.Client, baseURL, apiKey, sessionsDir string, session *Session, prompt string, output io.Writer) error {
	originalLength := len(session.Messages)
	session.Messages = append(session.Messages, Message{Role: "user", Content: prompt})
	if err := saveSession(sessionsDir, *session); err != nil {
		session.Messages = session.Messages[:originalLength]
		return err
	}
	completed := false
	defer func() {
		if !completed {
			session.Messages = session.Messages[:originalLength]
			_ = saveSession(sessionsDir, *session)
		}
	}()
	messages := make([]Message, len(session.Messages))
	copy(messages, session.Messages)
	for index := range messages {
		messages[index].Model = ""
	}
	requestBody := struct {
		Model         string    `json:"model"`
		Messages      []Message `json:"messages"`
		Stream        bool      `json:"stream"`
		StreamOptions struct {
			IncludeUsage bool `json:"include_usage"`
		} `json:"stream_options"`
	}{Model: session.Model, Messages: messages, Stream: true}
	requestBody.StreamOptions.IncludeUsage = true
	encoded, err := json.Marshal(requestBody)
	if err != nil {
		return fmt.Errorf("encode chat request: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint(baseURL, "/chat/completions"), bytes.NewReader(encoded))
	if err != nil {
		return fmt.Errorf("create chat request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "text/event-stream, application/json")
	if apiKey != "" {
		request.Header.Set("Authorization", "Bearer "+apiKey)
	}
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("connect to gateway: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
		return fmt.Errorf("gateway returned HTTP %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
	}
	answer, usage, err := readCompletion(response.Body, output)
	if err != nil {
		return err
	}
	if answer == "" {
		return errors.New("gateway returned no assistant text")
	}
	if _, err := io.WriteString(output, "\n"); err != nil {
		return err
	}
	session.Messages = append(session.Messages, Message{Role: "assistant", Content: answer, Model: session.Model})
	if err := saveSession(sessionsDir, *session); err != nil {
		return err
	}
	completed = true
	fmt.Fprintf(output, "Model: %s\n", session.Model)
	if usage == nil {
		fmt.Fprintln(output, "Usage: unavailable")
	} else {
		fmt.Fprintf(output, "Usage: %d prompt, %d completion, %d total tokens\n", usage.PromptTokens, usage.CompletionTokens, usage.TotalTokens)
	}
	return nil
}

type usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

func readCompletion(response io.Reader, output io.Writer) (string, *usage, error) {
	reader := bufio.NewReader(response)
	var raw bytes.Buffer
	var answer strings.Builder
	var reportedUsage *usage
	streaming := false
	for {
		line, err := reader.ReadString('\n')
		trimmed := strings.TrimSpace(line)
		if !streaming && (strings.HasPrefix(trimmed, "data:") || strings.HasPrefix(trimmed, "event:") || strings.HasPrefix(trimmed, ":")) {
			streaming = true
		}
		if streaming {
			if strings.HasPrefix(trimmed, "data:") {
				data := strings.TrimSpace(strings.TrimPrefix(trimmed, "data:"))
				if data != "[DONE]" && data != "" {
					chunkText, chunkUsage, chunkErr := parseStreamChunk(data)
					if chunkErr != nil {
						return "", reportedUsage, chunkErr
					}
					if chunkUsage != nil {
						reportedUsage = chunkUsage
					}
					if chunkText != "" {
						if _, writeErr := io.WriteString(output, chunkText); writeErr != nil {
							return "", reportedUsage, writeErr
						}
						answer.WriteString(chunkText)
					}
				}
			}
		} else {
			_, _ = raw.WriteString(line)
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				return "", reportedUsage, fmt.Errorf("read gateway response: %w", err)
			}
			break
		}
	}
	if streaming {
		return answer.String(), reportedUsage, nil
	}
	var completion struct {
		Usage   *usage `json:"usage"`
		Choices []struct {
			Message struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw.Bytes(), &completion); err != nil {
		return "", nil, fmt.Errorf("decode gateway response: %w", err)
	}
	if len(completion.Choices) > 0 {
		text, err := decodeContent(completion.Choices[0].Message.Content)
		if err != nil {
			return "", completion.Usage, err
		}
		if _, err := io.WriteString(output, text); err != nil {
			return "", completion.Usage, err
		}
		return text, completion.Usage, nil
	}
	return "", completion.Usage, nil
}

func parseStreamChunk(data string) (string, *usage, error) {
	var chunk struct {
		Error   json.RawMessage `json:"error"`
		Usage   *usage          `json:"usage"`
		Choices []struct {
			Delta struct {
				Content json.RawMessage `json:"content"`
			} `json:"delta"`
			Text string `json:"text"`
		} `json:"choices"`
	}
	if err := json.Unmarshal([]byte(data), &chunk); err != nil {
		return "", nil, nil
	}
	if len(chunk.Error) > 0 && string(chunk.Error) != "null" {
		return "", chunk.Usage, errors.New("gateway streamed an error response")
	}
	var text strings.Builder
	for _, choice := range chunk.Choices {
		content, err := decodeContent(choice.Delta.Content)
		if err != nil {
			return "", chunk.Usage, err
		}
		text.WriteString(content)
		text.WriteString(choice.Text)
	}
	return text.String(), chunk.Usage, nil
}

func decodeContent(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return text, nil
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &parts); err != nil {
		return "", fmt.Errorf("decode assistant content: %w", err)
	}
	var result strings.Builder
	for _, part := range parts {
		if part.Type == "text" || part.Type == "" {
			result.WriteString(part.Text)
		}
	}
	return result.String(), nil
}

func loadCatalog(ctx context.Context, client *http.Client, baseURL, apiKey string, config gateway.Config) (catalog, error) {
	var result catalog
	modelsURL := endpoint(baseURL, "/models")
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, modelsURL, nil)
	if err != nil {
		return result, err
	}
	setAPIKey(request, apiKey)
	response, err := client.Do(request)
	if err != nil {
		return result, fmt.Errorf("connect to gateway at %s: %w", modelsURL, err)
	}
	var modelResponse struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	err = decodeHTTPJSON(response, &modelResponse)
	_ = response.Body.Close()
	if err != nil {
		return result, fmt.Errorf("load gateway models: %w", err)
	}
	for _, model := range modelResponse.Data {
		if name := strings.TrimSpace(model.ID); name != "" {
			result.models = append(result.models, name)
		}
	}

	presetsURL := endpoint(baseURL, "/dashboard/api/model-presets")
	request, err = http.NewRequestWithContext(ctx, http.MethodGet, presetsURL, nil)
	presetsLoaded := false
	if err == nil {
		setAPIKey(request, apiKey)
		if response, requestErr := client.Do(request); requestErr == nil {
			var presetResponse struct {
				Presets []struct {
					Name string `json:"name"`
				} `json:"presets"`
			}
			if decodeHTTPJSON(response, &presetResponse) == nil {
				presetsLoaded = true
				for _, preset := range presetResponse.Presets {
					if name := strings.TrimSpace(preset.Name); name != "" {
						result.presets = append(result.presets, name)
					}
				}
			}
			_ = response.Body.Close()
		}
	}
	if !presetsLoaded && config.PresetStore != nil {
		for _, preset := range config.PresetStore.List() {
			result.presets = append(result.presets, preset.Name)
		}
	}
	result.models = uniqueSorted(result.models)
	result.presets = uniqueSorted(result.presets)
	return result, nil
}

func decodeHTTPJSON(response *http.Response, target any) error {
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
		return fmt.Errorf("HTTP %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(target); err != nil {
		return err
	}
	return nil
}

func setAPIKey(request *http.Request, apiKey string) {
	if apiKey != "" {
		request.Header.Set("Authorization", "Bearer "+apiKey)
	}
}

func gatewayBaseURL(configAddress, override string) (string, error) {
	value := strings.TrimSpace(override)
	if value == "" {
		value = strings.TrimSpace(configAddress)
		if value == "" {
			value = ":8080"
		}
		if strings.HasPrefix(value, ":") {
			value = "127.0.0.1" + value
		}
		if !strings.Contains(value, "://") {
			value = "http://" + value
		}
	}
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", fmt.Errorf("gateway URL must be an HTTP(S) base URL without credentials, query, or fragment")
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	return strings.TrimRight(parsed.String(), "/"), nil
}

func endpoint(baseURL, path string) string {
	parsed, _ := url.Parse(baseURL)
	basePath := strings.TrimRight(parsed.Path, "/")
	if strings.HasPrefix(path, "/dashboard/") {
		parsed.Path = strings.TrimSuffix(basePath, "/v1") + path
	} else if strings.HasSuffix(basePath, "/v1") && strings.HasPrefix(path, "/") {
		parsed.Path = basePath + path
	} else {
		parsed.Path = basePath + "/v1" + path
	}
	return parsed.String()
}

func defaultSessionsDir() (string, error) {
	if stateDir := os.Getenv("XDG_STATE_HOME"); stateDir != "" {
		return filepath.Join(stateDir, "llm-router-gateway", "sessions"), nil
	}
	currentUser, err := user.Current()
	if err != nil {
		return "", fmt.Errorf("find home directory for sessions: %w", err)
	}
	return filepath.Join(currentUser.HomeDir, ".local", "state", "llm-router-gateway", "sessions"), nil
}

func sessionPath(directory, name string) string { return filepath.Join(directory, name+".json") }

func validateSessionName(name string) error {
	if name == "" || len(name) > 64 {
		return errors.New("session name must be 1 to 64 letters, numbers, dots, underscores, or hyphens and start with a letter or number")
	}
	for index, character := range name {
		valid := character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' || character >= '0' && character <= '9'
		if index > 0 {
			valid = valid || character == '.' || character == '_' || character == '-'
		}
		if !valid {
			return errors.New("session name must be 1 to 64 letters, numbers, dots, underscores, or hyphens and start with a letter or number")
		}
	}
	return nil
}

func loadSession(directory, name string) (Session, bool, error) {
	path := sessionPath(directory, name)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Session{}, false, nil
	}
	if err != nil {
		return Session{}, false, fmt.Errorf("read session %q: %w", name, err)
	}
	var session Session
	if err := json.Unmarshal(data, &session); err != nil {
		return Session{}, false, fmt.Errorf("decode session %q: %w", name, err)
	}
	if session.Name != name {
		return Session{}, false, fmt.Errorf("session file %q contains a different session name", name)
	}
	for _, message := range session.Messages {
		if message.Role != "user" && message.Role != "assistant" {
			return Session{}, false, fmt.Errorf("session %q contains unsupported role %q", name, message.Role)
		}
	}
	return session, true, nil
}

func saveSession(directory string, session Session) error {
	if err := os.MkdirAll(directory, 0700); err != nil {
		return fmt.Errorf("create session directory: %w", err)
	}
	data, err := json.MarshalIndent(session, "", "  ")
	if err != nil {
		return fmt.Errorf("encode session: %w", err)
	}
	if err := atomicWrite(sessionPath(directory, session.Name), data, 0700); err != nil {
		return fmt.Errorf("save session %q: %w", session.Name, err)
	}
	return nil
}

func exportMarkdown(path string, session Session) error {
	var transcript strings.Builder
	fmt.Fprintf(&transcript, "# Chat session: %s\n\n", session.Name)
	for _, message := range session.Messages {
		switch message.Role {
		case "user":
			transcript.WriteString("## User\n\n")
		case "assistant":
			if message.Model == "" {
				transcript.WriteString("## Assistant\n\n")
			} else {
				fmt.Fprintf(&transcript, "## Assistant — %s\n\n", message.Model)
			}
		default:
			continue
		}
		transcript.WriteString(message.Content)
		transcript.WriteString("\n\n")
	}
	if err := atomicWrite(path, []byte(transcript.String()), 0755); err != nil {
		return fmt.Errorf("write Markdown transcript: %w", err)
	}
	return nil
}

func atomicWrite(path string, data []byte, directoryMode os.FileMode) error {
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, directoryMode); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(directory, ".terminal-chat-*.tmp")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0600); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := temporary.Write(data); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryPath, path)
}

func newSessionName(directory string) (string, error) {
	base := "chat-" + time.Now().Format("20060102-150405")
	for suffix := 0; ; suffix++ {
		name := base
		if suffix > 0 {
			name = fmt.Sprintf("%s-%d", base, suffix)
		}
		if _, err := os.Stat(sessionPath(directory, name)); errors.Is(err, os.ErrNotExist) {
			return name, nil
		} else if err != nil {
			return "", fmt.Errorf("check session %q: %w", name, err)
		}
	}
}

func (available catalog) resolve(name string) string {
	for _, candidate := range available.models {
		if strings.EqualFold(candidate, name) {
			return candidate
		}
	}
	for _, candidate := range available.presets {
		if strings.EqualFold(candidate, name) {
			return candidate
		}
	}
	return ""
}

func (available catalog) display() string {
	var names []string
	for _, model := range available.models {
		names = append(names, model)
	}
	for _, preset := range available.presets {
		names = append(names, preset+" (preset)")
	}
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

func firstModel(available catalog) string {
	if len(available.models) > 0 {
		return available.models[0]
	}
	if len(available.presets) > 0 {
		return available.presets[0]
	}
	return ""
}

func uniqueSorted(names []string) []string {
	seen := make(map[string]bool, len(names))
	result := make([]string, 0, len(names))
	for _, name := range names {
		key := strings.ToLower(name)
		if !seen[key] {
			seen[key] = true
			result = append(result, name)
		}
	}
	sort.Slice(result, func(i, j int) bool { return strings.ToLower(result[i]) < strings.ToLower(result[j]) })
	return result
}
