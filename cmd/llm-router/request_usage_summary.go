package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	requestusagesummary "github.com/zhyzx35607/llm-router-gateway/gateway/request_usage_summary"
	"github.com/zhyzx35607/llm-router-gateway/internal/gateway"
)

func runRequestUsageSummary(args []string, output io.Writer) error {
	flags := flag.NewFlagSet("request-usage-summary", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	configPath := flags.String("config", "", "网关 YAML 配置文件")
	from := flags.String("from", "", "开始日期（UTC，YYYY-MM-DD；默认最近 7 个 UTC 日期）")
	to := flags.String("to", "", "结束日期（UTC，YYYY-MM-DD；默认今天）")
	model := flags.String("model", "", "可选的网关模型别名，按别名精确筛选")
	flags.Usage = func() {}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(output, "用法：llm-router request-usage-summary --config 配置文件 [--from 日期] [--to 日期] [--model 别名]")
			fmt.Fprintln(output, "只读本地请求记录，按网关模型别名汇总顶层请求数、成功率、平均/最小/最大延迟和有效令牌用量；日期按 UTC 统计且包含首尾日期，未指定日期时默认最近 7 个 UTC 日期（含今天）。令牌合计同时显示有记录的请求数，不输出请求标识、密钥标识、服务商或请求正文。")
			flags.SetOutput(output)
			printFlagDefaults(flags)
			return nil
		}
		return errors.New("request-usage-summary 参数无效，请检查选项及其取值，使用 --help 查看用法")
	}
	if flags.NArg() != 0 {
		return errors.New("request-usage-summary 命令不接受位置参数")
	}
	if strings.TrimSpace(*configPath) == "" {
		return errors.New("request-usage-summary 命令需要 --config 配置文件")
	}

	records, err := gateway.ReadUsageRecords(*configPath)
	if err != nil {
		return fmt.Errorf("配置问题：无法读取网关用量记录：%w", err)
	}

	result, err := requestusagesummary.Query(records, requestusagesummary.Filter{
		From:  *from,
		To:    *to,
		Model: *model,
	}, time.Now().UTC())
	if err != nil {
		return fmt.Errorf("日期范围无效（请使用 YYYY-MM-DD，且 --from 不晚于 --to）：%w", err)
	}

	writer := tabwriter.NewWriter(output, 0, 4, 2, ' ', 0)
	fmt.Fprintf(writer, "统计范围（UTC，含首尾日期）：%s 至 %s\n", result.From, result.To)
	if len(result.Models) == 0 {
		fmt.Fprintln(writer, "所选日期范围内没有匹配的请求记录。")
		return writer.Flush()
	}

	fmt.Fprintln(writer, "模型别名\t请求数\t成功数\t失败数\t成功率\t平均延迟（毫秒）\t最小延迟（毫秒）\t最大延迟（毫秒）\t延迟样本数\t输入令牌合计\t输入覆盖请求数\t输出令牌合计\t输出覆盖请求数\t总令牌合计\t总量覆盖请求数\t缓存输入令牌合计\t缓存输入覆盖请求数\t有效用量请求数\t用量未知请求数")
	writeRequestUsageSummaryRow(writer, "合计", result.Summary)
	for _, modelSummary := range result.Models {
		writeRequestUsageSummaryRow(writer, modelSummary.Model, modelSummary.Summary)
	}
	return writer.Flush()
}

func writeRequestUsageSummaryRow(writer io.Writer, model string, summary requestusagesummary.Summary) {
	fmt.Fprintf(writer, "%s\t%d\t%d\t%d\t%.2f%%\t%s\t%s\t%s\t%d\t%s\t%d\t%s\t%d\t%s\t%d\t%s\t%d\t%d\t%d\n",
		model,
		summary.Requests,
		summary.Successes,
		summary.Failures,
		summary.SuccessRate*100,
		requestUsageSummaryAverage(summary.AverageLatencyMS),
		requestUsageSummaryInteger(summary.MinLatencyMS),
		requestUsageSummaryInteger(summary.MaxLatencyMS),
		summary.LatencySamples,
		requestUsageSummaryInteger(summary.InputTokens),
		summary.InputTokenRequests,
		requestUsageSummaryInteger(summary.OutputTokens),
		summary.OutputTokenRequests,
		requestUsageSummaryInteger(summary.TotalTokens),
		summary.TotalTokenRequests,
		requestUsageSummaryInteger(summary.CachedInputTokens),
		summary.CachedTokenRequests,
		summary.UsageRequests,
		summary.UnknownUsageRequests,
	)
}

func requestUsageSummaryAverage(value *float64) string {
	if value == nil {
		return "未知"
	}
	return fmt.Sprintf("%.2f", *value)
}

func requestUsageSummaryInteger(value *int64) string {
	if value == nil {
		return "未知"
	}
	return fmt.Sprintf("%d", *value)
}
