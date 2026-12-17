package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	routeusagesummary "github.com/zhyzx35607/llm-router-gateway/gateway/route_usage_summary"
	"github.com/zhyzx35607/llm-router-gateway/internal/gateway"
)

func runRouteUsageSummary(args []string, output io.Writer) error {
	flags := flag.NewFlagSet("route-usage-summary", flag.ContinueOnError)
	flags.SetOutput(output)
	configPath := flags.String("config", "", "网关 YAML 配置文件")
	providerName := flags.String("provider", "", "可选的服务商名称；缺省时显示全部目标")
	modelAlias := flags.String("model", "", "可选的配置模型别名；缺省时显示全部目标")
	flags.Usage = func() {
		fmt.Fprintln(output, "用法：llm-router route-usage-summary --config 配置文件 [--provider 名称] [--model 别名]")
		fmt.Fprintln(output, "只读本地已保存的用量记录，汇总配置路由目标的请求次数和最近调用时间；无调用目标会显示“暂无调用记录”，不会请求上游服务。")
		printFlagDefaults(flags)
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("route-usage-summary 命令不接受位置参数")
	}
	if strings.TrimSpace(*configPath) == "" {
		return errors.New("route-usage-summary 命令需要 --config 配置文件")
	}

	config, err := gateway.LoadConfig(*configPath)
	if err != nil {
		return fmt.Errorf("配置问题：无法加载网关配置：%w", err)
	}
	if config.UsageCostsStore != nil {
		defer config.UsageCostsStore.Close()
	}
	if config.UsageCostsStore == nil {
		return errors.New("配置问题：用量记录存储不可用")
	}

	providerFilter := strings.TrimSpace(*providerName)
	modelFilter := strings.TrimSpace(*modelAlias)
	targets := make([]routeusagesummary.Target, 0)
	providerFound := providerFilter == ""
	modelFound := modelFilter == ""
	for _, provider := range config.Providers {
		if providerFilter != "" && !strings.EqualFold(provider.Name, providerFilter) {
			continue
		}
		providerFound = true
		for _, model := range provider.Models {
			if modelFilter != "" && !strings.EqualFold(model.Alias, modelFilter) {
				continue
			}
			modelFound = true
			targets = append(targets, routeusagesummary.Target{Provider: provider.Name, Model: model.Alias})
		}
	}
	if !providerFound {
		return fmt.Errorf("配置问题：配置中不存在服务商 %q", providerFilter)
	}
	if !modelFound {
		return fmt.Errorf("配置问题：配置中不存在模型别名 %q", modelFilter)
	}
	if len(targets) == 0 {
		return fmt.Errorf("配置问题：服务商 %q 未配置模型别名 %q", providerFilter, modelFilter)
	}

	rows := routeusagesummary.Summarize(config.UsageCostsStore.Snapshot(), targets)
	writer := tabwriter.NewWriter(output, 0, 4, 2, ' ', 0)
	fmt.Fprintln(writer, "服务商\t路由目标模型\t请求次数\t最近调用时间")
	for _, row := range rows {
		lastCalled := "暂无调用记录"
		if row.HasRecords {
			lastCalled = row.LastCalledAt
			if lastCalled == "" {
				lastCalled = "时间不可用"
			}
		}
		fmt.Fprintf(writer, "%s\t%s\t%d\t%s\n", row.Provider, row.Model, row.Requests, lastCalled)
	}
	return writer.Flush()
}
