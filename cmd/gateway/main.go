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
	flags.SetOutput(os.Stderr)
	messagesPath := flags.String("messages", "", "OpenAI 格式消息数组的 JSON 文件")
	maxOutput := flags.Int("max-output", 500, "预估的最大输出令牌数")
	configPath := flags.String("config", demoConfig, "模型与价格 JSON 配置文件")
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "用法：gateway estimate --messages 对话.json [--max-output 令牌数] [--config 配置.json]")
		flags.VisitAll(func(item *flag.Flag) {
			defaultValue := ""
			if item.DefValue != "" {
				defaultValue = fmt.Sprintf("（默认值：%q）", item.DefValue)
			}
			fmt.Fprintf(flags.Output(), "  --%s：%s %s\n", item.Name, item.Usage, defaultValue)
		})
	}
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		return nil
	} else if err != nil {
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
	flags.SetOutput(os.Stderr)
	configPath := flags.String("config", "gateway/model_compare/config.json", "JSON 模型配置文件")
	addr := flags.String("addr", "127.0.0.1:8080", "HTTP 监听地址")
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "用法：gateway [--config 配置.json] [--addr 主机:端口]")
		flags.VisitAll(func(item *flag.Flag) {
			defaultValue := ""
			if item.DefValue != "" {
				defaultValue = fmt.Sprintf("（默认值：%q）", item.DefValue)
			}
			fmt.Fprintf(flags.Output(), "  --%s：%s %s\n", item.Name, item.Usage, defaultValue)
		})
	}
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		return nil
	} else if err != nil {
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
