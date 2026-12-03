package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/zhyzx35607/llm-router-gateway/gateway/provider_health"
	"github.com/zhyzx35607/llm-router-gateway/internal/gateway"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) < 2 || args[0] != "providers" || args[1] != "check" {
		fmt.Fprintln(stderr, "usage: gateway providers check --config <file>")
		return 2
	}

	flags := flag.NewFlagSet("providers check", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "examples/config.json", "path to gateway YAML or JSON configuration")
	if err := flags.Parse(args[2:]); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintf(stderr, "unexpected argument %q\nusage: gateway providers check --config <file>\n", flags.Arg(0))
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
