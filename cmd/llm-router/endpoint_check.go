package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/zhyzx35607/llm-router-gateway/gateway/endpoint_check"
	"github.com/zhyzx35607/llm-router-gateway/internal/gateway"
)

func runEndpointCheck(args []string, output io.Writer) error {
	flags := flag.NewFlagSet("endpoint-check", flag.ContinueOnError)
	flags.SetOutput(output)
	configPath := flags.String("config", "", "网关 YAML 配置文件")
	providerName := flags.String("provider", "", "可选的服务商名称；缺省时检查全部服务商")
	flags.Usage = func() {
		fmt.Fprintln(output, "用法：llm-router endpoint-check --config 配置 [--provider 名称]")
		fmt.Fprintln(output, "检查配置服务商的 /models 接口连通性，不会显示 API Key 或上游响应内容。")
		printFlagDefaults(flags)
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("endpoint-check 命令不接受位置参数")
	}
	if strings.TrimSpace(*configPath) == "" {
		return errors.New("endpoint-check 命令需要 --config 配置")
	}

	config, err := gateway.LoadConfig(*configPath)
	if err != nil {
		return fmt.Errorf("配置问题：无法加载网关配置：%w", err)
	}
	if config.UsageCostsStore != nil {
		defer config.UsageCostsStore.Close()
	}
	targets := make([]endpoint_check.Target, 0, len(config.Providers))
	providerFilter := strings.TrimSpace(*providerName)
	providerFound := providerFilter == ""
	for _, provider := range config.Providers {
		if providerFilter != "" && !strings.EqualFold(provider.Name, providerFilter) {
			continue
		}
		providerFound = true
		targets = append(targets, endpoint_check.Target{
			Name: provider.Name, BaseURL: provider.BaseURL, APIKey: provider.APIKey,
		})
	}
	if !providerFound {
		return fmt.Errorf("配置问题：配置中不存在服务商 %q", providerFilter)
	}

	failed := false
	for _, result := range endpoint_check.CheckAll(context.Background(), targets) {
		fmt.Fprintf(output, "目标：%s | 状态：%s（%s） | 耗时：%d ms | 提示：%s\n",
			result.Name, endpointCheckStatusLabel(result.Status), result.Status, result.DurationMS, result.Message)
		if result.Status != endpoint_check.StatusSuccess {
			failed = true
		}
	}
	if failed {
		return errors.New("一个或多个服务商端点检查未通过")
	}
	return nil
}

func endpointCheckStatusLabel(status string) string {
	switch status {
	case endpoint_check.StatusSuccess:
		return "成功"
	case endpoint_check.StatusUnreachable:
		return "不可达"
	case endpoint_check.StatusConfigError:
		return "配置错误"
	default:
		return "未知"
	}
}
