package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/zhyzx35607/llm-router-gateway/gateway/provider_health"
	"github.com/zhyzx35607/llm-router-gateway/gateway/terminal_chat"
	"github.com/zhyzx35607/llm-router-gateway/internal/gateway"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}
	switch args[0] {
	case "providers":
		if len(args) < 2 || args[1] != "check" {
			printUsage(stderr)
			return 2
		}
		return runProviderCheck(args[2:], stdout, stderr)
	case "route-preview":
		return runRoutePreview(args[1:], stdout, stderr)
	case "chat":
		return runChat(args[1:], os.Stdin, stdout, stderr)
	default:
		printUsage(stderr)
		return 2
	}
}

func printUsage(output io.Writer) {
	fmt.Fprintln(output, "usage:")
	fmt.Fprintln(output, "  gateway providers check --config <file>")
	fmt.Fprintln(output, "  gateway route-preview --config <file> --model <alias> [--profile <name>] [--message <text>]")
	fmt.Fprintln(output, "  gateway chat --config <file> [--model <alias>] [--session <name>] [--export <file>] [--base-url <url>] [--api-key <key>]")
}

func runChat(args []string, input io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("chat", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "examples/config.json", "path to gateway YAML or JSON configuration")
	modelName := flags.String("model", "", "configured model alias or shipped preset name")
	sessionName := flags.String("session", "", "name for a local conversation to save or resume")
	exportPath := flags.String("export", "", "write the conversation as a Markdown transcript on exit")
	sessionsDir := flags.String("sessions-dir", "", "directory for local session files")
	baseURL := flags.String("base-url", "", "running gateway URL, defaulting to the configured server address")
	apiKey := flags.String("api-key", "", "API key for the running gateway, if required")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintf(stderr, "unexpected argument %q\n", flags.Arg(0))
		printUsage(stderr)
		return 2
	}

	config, err := gateway.LoadConfig(*configPath)
	if err != nil {
		fmt.Fprintf(stderr, "load config: %v\n", err)
		return 1
	}
	options := terminal_chat.Options{
		Session:     *sessionName,
		Export:      *exportPath,
		SessionsDir: *sessionsDir,
		BaseURL:     *baseURL,
		APIKey:      *apiKey,
		Model:       *modelName,
	}
	if err := terminal_chat.Run(context.Background(), config, input, stdout, stderr, options); err != nil {
		fmt.Fprintf(stderr, "chat: %v\n", err)
		return 1
	}
	return 0
}

func runProviderCheck(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("providers check", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "examples/config.json", "path to gateway YAML or JSON configuration")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintf(stderr, "unexpected argument %q\n", flags.Arg(0))
		printUsage(stderr)
		return 2
	}

	config, err := gateway.LoadConfig(*configPath)
	if err != nil {
		fmt.Fprintf(stderr, "load config: %v\n", err)
		return 1
	}
	providers := make([]provider_health.Provider, 0, len(config.Providers))
	for _, configured := range config.Providers {
		provider := provider_health.Provider{
			Name: configured.Name, BaseURL: configured.BaseURL, APIKey: configured.APIKey,
			Models: make([]provider_health.Model, 0, len(configured.Models)),
		}
		for _, model := range configured.Models {
			provider.Models = append(provider.Models, provider_health.Model{
				Alias: model.Alias, ID: model.Model, Capabilities: model.Capabilities,
			})
		}
		providers = append(providers, provider)
	}

	report := provider_health.Check(context.Background(), providers)
	fmt.Fprintf(stdout, "Provider health check — %s\n", report.CheckedAt)
	failed := false
	for _, provider := range report.Providers {
		fmt.Fprintf(stdout, "\n%s: %s (%d ms)\n", provider.Name, provider.Status, provider.LatencyMS)
		if provider.Status == "unavailable" {
			failed = true
		}
		if provider.Error != "" {
			fmt.Fprintf(stdout, "  %s\n", provider.Error)
		}
		for _, model := range provider.Models {
			fmt.Fprintf(stdout, "  %s (%s): %s (%d ms) — %s\n", model.Alias, model.ID, model.Status, model.LatencyMS, capabilityNames(model.Capabilities))
			if model.Error != "" {
				fmt.Fprintf(stdout, "    %s\n", model.Error)
			}
			if model.Status == "unavailable" {
				failed = true
			}
		}
	}
	if failed {
		return 1
	}
	return 0
}

func runRoutePreview(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("route-preview", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "examples/demo.yaml", "path to gateway YAML configuration")
	modelName := flags.String("model", "", "requested configured model alias")
	profileName := flags.String("profile", "", "routing profile to evaluate")
	message := flags.String("message", "Hello!", "representative user message to include in the request body")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintf(stderr, "unexpected argument %q\n", flags.Arg(0))
		printUsage(stderr)
		return 2
	}
	if strings.TrimSpace(*modelName) == "" {
		fmt.Fprintln(stderr, "route-preview requires --model <alias>")
		return 2
	}

	config, err := gateway.LoadConfig(*configPath)
	if err != nil {
		fmt.Fprintf(stderr, "load config: %v\n", err)
		return 1
	}
	preview, err := gateway.New(config).PreviewRoute(strings.TrimSpace(*profileName), strings.TrimSpace(*modelName))
	if err != nil {
		fmt.Fprintf(stderr, "preview route: %v\n", err)
		return 1
	}

	request := struct {
		Model         string `json:"model"`
		RouterProfile string `json:"router_profile,omitempty"`
		Messages      []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}{Model: strings.TrimSpace(*modelName), RouterProfile: strings.TrimSpace(*profileName)}
	request.Messages = append(request.Messages, struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}{Role: "user", Content: *message})

	fmt.Fprintln(stdout, "Route preview (no provider called)")
	fmt.Fprintln(stdout, "\nCopyable request body")
	encoder := json.NewEncoder(stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(request); err != nil {
		fmt.Fprintf(stderr, "write request body: %v\n", err)
		return 1
	}

	fmt.Fprintf(stdout, "Matched rule: %s\n", preview.MatchedRule)
	fmt.Fprintf(stdout, "Selected: %s / %s (upstream: %s)\n", preview.Selected.Provider, preview.Selected.Model, preview.Selected.UpstreamModel)
	if len(preview.Fallback) == 0 {
		fmt.Fprintln(stdout, "Fallback: none")
	} else {
		for _, hop := range preview.Fallback {
			fmt.Fprintf(stdout, "Fallback: %s / %s (upstream: %s)\n", hop.Provider, hop.Model, hop.UpstreamModel)
		}
	}
	return 0
}

func capabilityNames(capabilities provider_health.Capabilities) string {
	var names []string
	if capabilities.Text {
		names = append(names, "text")
	}
	if capabilities.Vision {
		names = append(names, "vision")
	}
	if capabilities.Tools {
		names = append(names, "tools")
	}
	if len(names) == 0 {
		return "no declared capabilities"
	}
	return strings.Join(names, ", ")
}
