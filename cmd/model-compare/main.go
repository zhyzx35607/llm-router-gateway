// Command model-compare sends one prompt to several configured gateway models
// and prints the results as Markdown or JSON.
package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type imageInput struct {
	Name     string `json:"name"`
	MIMEType string `json:"mime_type"`
	Data     string `json:"data"`
}

type request struct {
	Models []string     `json:"models"`
	Prompt string       `json:"prompt"`
	Images []imageInput `json:"images,omitempty"`
}

type usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type result struct {
	Model            string  `json:"model"`
	Provider         string  `json:"provider"`
	Route            string  `json:"route"`
	LatencyMS        int64   `json:"latency_ms"`
	Usage            usage   `json:"usage"`
	EstimatedCostUSD float64 `json:"estimated_cost_usd"`
	Response         string  `json:"response"`
	Error            string  `json:"error,omitempty"`
}

type event struct {
	Type   string  `json:"type"`
	Result *result `json:"result,omitempty"`
	Error  string  `json:"error,omitempty"`
}

type output struct {
	Prompt  string   `json:"prompt"`
	Results []result `json:"results"`
}

type imagePaths []string

func (i *imagePaths) String() string { return strings.Join(*i, ",") }
func (i *imagePaths) Set(value string) error {
	*i = append(*i, value)
	return nil
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "模型对照：", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("model-compare", flag.ContinueOnError)
	flags.SetOutput(stderr)
	baseURL := flags.String("url", "http://127.0.0.1:8080", "网关地址")
	modelsText := flags.String("models", "", "逗号分隔的已配置模型名称")
	promptFlag := flags.String("prompt", "", "要对照的问题")
	format := flags.String("format", "markdown", "输出格式：markdown 或 json")
	var imageFiles imagePaths
	flags.Var(&imageFiles, "image", "附加图片文件，可重复指定")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "用法：model-compare --models 模型甲,模型乙 [--prompt 问题] [--format markdown|json] [--image 图片文件] [问题]")
		flags.VisitAll(func(item *flag.Flag) {
			defaultValue := ""
			if item.DefValue != "" {
				defaultValue = fmt.Sprintf("（默认值：%q）", item.DefValue)
			}
			fmt.Fprintf(stderr, "  -%s：%s %s\n", item.Name, item.Usage, defaultValue)
		})
	}
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		return nil
	} else if err != nil {
		return err
	}

	models := splitModels(*modelsText)
	if len(models) == 0 {
		return errors.New("provide at least one model with --models")
	}
	prompt := strings.TrimSpace(*promptFlag)
	if prompt == "" && flags.NArg() > 0 {
		prompt = strings.TrimSpace(strings.Join(flags.Args(), " "))
	}
	if prompt == "" {
		return errors.New("provide a prompt with --prompt or as a positional argument")
	}
	if *format != "markdown" && *format != "json" {
		return fmt.Errorf("unsupported format %q (use markdown or json)", *format)
	}

	images, err := readImages(imageFiles)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(request{Models: models, Prompt: prompt, Images: images})
	if err != nil {
		return err
	}
	endpoint := strings.TrimRight(*baseURL, "/") + "/api/model-compare"
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 10 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("contact gateway: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return fmt.Errorf("gateway returned %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}

	results, err := readEvents(resp.Body)
	if err != nil {
		return err
	}
	if len(results) == 0 {
		return errors.New("gateway completed without any model results")
	}
	if *format == "json" {
		encoder := json.NewEncoder(stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(output{Prompt: prompt, Results: results}); err != nil {
			return fmt.Errorf("write JSON: %w", err)
		}
	} else if err := writeMarkdown(stdout, prompt, results); err != nil {
		return fmt.Errorf("write Markdown: %w", err)
	}
	for _, item := range results {
		if item.Error != "" {
			return fmt.Errorf("model %s failed: %s", item.Model, item.Error)
		}
	}
	return nil
}

func splitModels(text string) []string {
	seen := make(map[string]bool)
	var models []string
	for _, name := range strings.Split(text, ",") {
		name = strings.TrimSpace(name)
		if name != "" && !seen[name] {
			models = append(models, name)
			seen[name] = true
		}
	}
	return models
}

func readImages(paths []string) ([]imageInput, error) {
	images := make([]imageInput, 0, len(paths))
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read image %q: %w", path, err)
		}
		ext := strings.ToLower(filepath.Ext(path))
		contentType := mime.TypeByExtension(ext)
		if !strings.HasPrefix(contentType, "image/") {
			contentType = "image/jpeg"
		}
		images = append(images, imageInput{
			Name:     filepath.Base(path),
			MIMEType: contentType,
			Data:     "data:" + contentType + ";base64," + base64.StdEncoding.EncodeToString(data),
		})
	}
	return images, nil
}

func readEvents(body io.Reader) ([]result, error) {
	reader := bufio.NewReader(body)
	var results []result
	gotDone := false
	for {
		line, err := reader.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			var item event
			if decodeErr := json.Unmarshal(line, &item); decodeErr != nil {
				return nil, fmt.Errorf("decode gateway event: %w", decodeErr)
			}
			switch item.Type {
			case "result":
				if item.Result == nil {
					return nil, errors.New("gateway sent an empty result event")
				}
				results = append(results, *item.Result)
			case "delta":
				// The dashboard uses per-token deltas; the CLI renders complete
				// comparable answers after all result events have arrived.
			case "done":
				gotDone = true
			case "error":
				if item.Error == "" {
					item.Error = "gateway comparison failed"
				}
				return nil, errors.New(item.Error)
			default:
				return nil, fmt.Errorf("unknown gateway event type %q", item.Type)
			}
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				return nil, fmt.Errorf("read gateway response: %w", err)
			}
			break
		}
	}
	if !gotDone {
		return nil, errors.New("gateway stream ended before the done event")
	}
	return results, nil
}

func writeMarkdown(w io.Writer, prompt string, results []result) error {
	if _, err := fmt.Fprintf(w, "# Model comparison\n\n**Prompt:** %s\n\n", prompt); err != nil {
		return err
	}
	for i, item := range results {
		if _, err := fmt.Fprintf(w, "## %s\n\n", item.Model); err != nil {
			return err
		}
		if _, err := fmt.Fprintf(w, "- Provider: %s\n- Route: %s\n- Latency: %d ms\n- Tokens: %d prompt + %d completion = %d total\n- Estimated cost: $%.8f\n\n", item.Provider, item.Route, item.LatencyMS, item.Usage.PromptTokens, item.Usage.CompletionTokens, item.Usage.TotalTokens, item.EstimatedCostUSD); err != nil {
			return err
		}
		if item.Error != "" {
			if _, err := fmt.Fprintf(w, "**Error:** %s\n\n", item.Error); err != nil {
				return err
			}
		} else if _, err := fmt.Fprintf(w, "%s\n\n", item.Response); err != nil {
			return err
		}
		if i < len(results)-1 {
			if _, err := io.WriteString(w, "---\n\n"); err != nil {
				return err
			}
		}
	}
	return nil
}
