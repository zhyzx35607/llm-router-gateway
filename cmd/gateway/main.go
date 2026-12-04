package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"

	modelcompare "github.com/zhyzx35607/llm-router-gateway/gateway/model_compare"
	requestpreview "github.com/zhyzx35607/llm-router-gateway/gateway/request_preview"
)

const demoConfig = "gateway/model_compare/fixtures/config.json"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}

func run(args []string) error {
	if len(args) > 0 && args[0] == "estimate" {
		return runEstimate(args[1:])
	}
	return runServer(args)
}

func runEstimate(args []string) error {
	flags := flag.NewFlagSet("estimate", flag.ContinueOnError)
	messagesPath := flags.String("messages", "", "JSON file containing an OpenAI-style message array")
	maxOutput := flags.Int("max-output", 500, "maximum requested output tokens")
	configPath := flags.String("config", demoConfig, "JSON model and pricing configuration")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if len(flags.Args()) != 0 {
		return errors.New("estimate does not accept positional arguments")
	}
	if *messagesPath == "" {
		return errors.New("estimate requires --messages conversation.json")
	}
	data, err := os.ReadFile(*messagesPath)
	if err != nil {
		return fmt.Errorf("read messages: %w", err)
	}
	var messages []requestpreview.Message
	if err := json.Unmarshal(data, &messages); err != nil {
		return fmt.Errorf("parse messages as an OpenAI-style message array: %w", err)
	}
	config, err := modelcompare.LoadConfig(*configPath)
	if err != nil {
		return err
	}
	models := make([]requestpreview.Model, 0, len(config.Models))
	for _, model := range config.Models {
		models = append(models, requestpreview.Model{
			ID: model.ID, Name: model.Name, Provider: model.Provider, Route: model.Route,
			InputCostPerMillion: model.InputCostPerMillion, OutputCostPerMillion: model.OutputCostPerMillion,
		})
	}
	preview, err := requestpreview.Estimate(messages, *maxOutput, models)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(preview)
}

func runServer(args []string) error {
	flags := flag.NewFlagSet("gateway", flag.ContinueOnError)
	configPath := flags.String("config", "gateway/model_compare/config.json", "JSON model configuration")
	addr := flags.String("addr", "127.0.0.1:8080", "HTTP listen address")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if len(flags.Args()) != 0 {
		return fmt.Errorf("unknown command %q", flags.Args()[0])
	}
	config, err := modelcompare.LoadConfig(*configPath)
	if err != nil {
		return err
	}
	server := &http.Server{Addr: *addr, Handler: modelcompare.NewServer(config).Handler()}
	fmt.Fprintf(os.Stderr, "model comparison gateway listening at http://%s\n", *addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}
