package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	modelhealthsummary "github.com/zhyzx35607/llm-router-gateway/gateway/model_health_summary"
	"github.com/zhyzx35607/llm-router-gateway/internal/gateway"
)

func runModelHealth(args []string, output io.Writer) error {
	flags := flag.NewFlagSet("model-health", flag.ContinueOnError)
	flags.SetOutput(output)
	configPath := flags.String("config", "", "网关 YAML 配置文件")
	from := flags.String("from", "", "开始日期（UTC，YYYY-MM-DD；默认最近 7 天）")
	to := flags.String("to", "", "结束日期（UTC，YYYY-MM-DD；默认今天）")
	flags.Usage = func() {
		fmt.Fprintln(output, "用法：llm-router model-health --config 配置文件 [--from 日期] [--to 日期]")
		fmt.Fprintln(output, "只读本地已保存的上游调用记录，按服务商和上游模型统计请求次数、成功率、平均延迟和中位延迟。日期按 UTC 统计且包含首尾日期；未指定日期时默认最近 7 天（含今天）。")
		printFlagDefaults(flags)
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("model-health 命令不接受位置参数")
	}
	if strings.TrimSpace(*configPath) == "" {
		return errors.New("model-health 命令需要 --config 配置文件")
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

	now := time.Now().UTC()
	result, err := modelhealthsummary.Query(config.UsageCostsStore.Snapshot(), modelhealthsummary.Filter{
		From: *from,
		To:   *to,
	}, now)
	if err != nil {
		return fmt.Errorf("日期范围无效（请使用 YYYY-MM-DD，且 --from 不晚于 --to）：%w", err)
	}

	startDate, endDate := usageReportDateRange(*from, *to, now)
	writer := tabwriter.NewWriter(output, 0, 4, 2, ' ', 0)
	fmt.Fprintf(writer, "统计范围（UTC，含首尾日期）：%s 至 %s\n", startDate, endDate)
	fmt.Fprintln(writer, "服务商\t上游模型\t请求次数\t成功率\t平均延迟（毫秒）\t中位延迟（毫秒）")
	if len(result.Models) == 0 {
		fmt.Fprintln(writer, "所选日期范围内没有模型健康记录。")
		return writer.Flush()
	}
	models := append([]modelhealthsummary.ModelSummary(nil), result.Models...)
	sort.Slice(models, func(i, j int) bool {
		if models[i].Provider == models[j].Provider {
			return models[i].Model < models[j].Model
		}
		return models[i].Provider < models[j].Provider
	})
	for _, model := range models {
		averageLatency := modelHealthLatency(model.AverageLatencyMS)
		medianLatency := modelHealthLatency(model.MedianLatencyMS)
		fmt.Fprintf(writer, "%s\t%s\t%d\t%.2f%%\t%s\t%s\n",
			model.Provider, model.Model, model.Requests, model.SuccessRate*100, averageLatency, medianLatency)
	}
	return writer.Flush()
}

func modelHealthLatency(value *float64) string {
	if value == nil {
		return "未知"
	}
	return fmt.Sprintf("%.2f", *value)
}
