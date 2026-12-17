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

	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
	"github.com/zhyzx35607/llm-router-gateway/internal/gateway"
)

const providerUsageDateLayout = "2006-01-02"

type providerUsageKey struct {
	provider string
	model    string
}

type providerUsageSummary struct {
	provider              string
	model                 string
	requests              int
	successes             int
	usageReported         int
	inputTokens           int64
	knownInputRequests    int
	unknownInputRequests  int
	outputTokens          int64
	knownOutputRequests   int
	unknownOutputRequests int
	totalTokens           int64
	knownTotalRequests    int
	unknownTotalRequests  int
	usageMissing          int
}

func runProviderUsage(args []string, output io.Writer) error {
	flags := flag.NewFlagSet("provider-usage", flag.ContinueOnError)
	flags.SetOutput(output)
	configPath := flags.String("config", "", "网关 YAML 配置文件")
	from := flags.String("from", "", "开始日期（UTC，YYYY-MM-DD；默认最近 7 个 UTC 日期）")
	to := flags.String("to", "", "结束日期（UTC，YYYY-MM-DD；默认今天）")
	flags.Usage = func() {
		fmt.Fprintln(output, "用法：llm-router provider-usage --config 配置文件 [--from 日期] [--to 日期]")
		fmt.Fprintln(output, "只读本地已保存的请求用量，按最终服务商和网关模型统计请求数、成功率及上游报告的输入、输出和总令牌数。日期按 UTC 统计且包含首尾日期；未指定日期时默认最近 7 个 UTC 日期（含今天）。缺失令牌字段显示为未知，不会互相推算；未报告用量的请求单独计数。")
		printFlagDefaults(flags)
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("provider-usage 命令不接受位置参数")
	}
	if strings.TrimSpace(*configPath) == "" {
		return errors.New("provider-usage 命令需要 --config 配置文件")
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
	start, end, err := providerUsageDateRange(*from, *to, now)
	if err != nil {
		return fmt.Errorf("日期范围无效（请使用 YYYY-MM-DD，且 --from 不晚于 --to）：%w", err)
	}

	rows := summarizeProviderUsage(config.UsageCostsStore.Snapshot(), start, end)
	writer := tabwriter.NewWriter(output, 0, 4, 2, ' ', 0)
	fmt.Fprintf(writer, "统计范围（UTC，含首尾日期）：%s 至 %s\n", start.Format(providerUsageDateLayout), end.Format(providerUsageDateLayout))
	fmt.Fprintln(writer, "服务商\t模型\t请求次数\t成功率\t已报告用量请求数\t输入令牌数（已知合计）\t未知输入令牌请求数\t输出令牌数（已知合计）\t未知输出令牌请求数\t总令牌数（已知合计）\t未知总令牌请求数\t未报告用量请求数")
	if len(rows) == 0 {
		fmt.Fprintln(writer, "所选日期范围内没有服务商和模型用量记录。")
		return writer.Flush()
	}
	for _, row := range rows {
		inputTokens := providerUsageTokenSummary(row.inputTokens, row.knownInputRequests)
		outputTokens := providerUsageTokenSummary(row.outputTokens, row.knownOutputRequests)
		totalTokens := providerUsageTokenSummary(row.totalTokens, row.knownTotalRequests)
		fmt.Fprintf(writer, "%s\t%s\t%d\t%.2f%%\t%d\t%s\t%d\t%s\t%d\t%s\t%d\t%d\n",
			row.provider, row.model, row.requests, float64(row.successes)/float64(row.requests)*100,
			row.usageReported, inputTokens, row.unknownInputRequests, outputTokens, row.unknownOutputRequests,
			totalTokens, row.unknownTotalRequests, row.usageMissing)
	}
	return writer.Flush()
}

func providerUsageDateRange(from, to string, now time.Time) (time.Time, time.Time, error) {
	end, err := parseProviderUsageDate(to)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	if to == "" {
		end = providerUsageDateAt(now.UTC())
	}
	start, err := parseProviderUsageDate(from)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	if from == "" {
		start = end.AddDate(0, 0, -6)
	}
	if start.After(end) {
		return time.Time{}, time.Time{}, errors.New("from date must not be after to date")
	}
	return start, end, nil
}

func parseProviderUsageDate(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}
	date, err := time.Parse(providerUsageDateLayout, value)
	if err != nil || date.Format(providerUsageDateLayout) != value {
		return time.Time{}, errors.New("日期必须使用 YYYY-MM-DD")
	}
	return date.UTC(), nil
}

func providerUsageDateAt(value time.Time) time.Time {
	return time.Date(value.Year(), value.Month(), value.Day(), 0, 0, 0, 0, time.UTC)
}

func summarizeProviderUsage(records []usage_costs.Record, start, end time.Time) []providerUsageSummary {
	groups := make(map[providerUsageKey]*providerUsageSummary)
	endExclusive := end.AddDate(0, 0, 1)
	for _, record := range records {
		createdAt, err := time.Parse(time.RFC3339Nano, record.CreatedAt)
		if err != nil {
			continue
		}
		createdAt = createdAt.UTC()
		if createdAt.Before(start) || !createdAt.Before(endExclusive) {
			continue
		}

		provider := strings.TrimSpace(record.Provider)
		if provider == "" {
			provider = "（未知服务商）"
		}
		model := strings.TrimSpace(record.Model)
		if model == "" {
			model = "（未知模型）"
		}
		key := providerUsageKey{provider: provider, model: model}
		row := groups[key]
		if row == nil {
			row = &providerUsageSummary{provider: provider, model: model}
			groups[key] = row
		}
		row.requests++
		if strings.EqualFold(strings.TrimSpace(record.Status), "completed") && record.StatusCode < 400 {
			row.successes++
		}
		if record.Usage == nil {
			row.usageMissing++
			continue
		}
		row.usageReported++
		input := knownProviderUsageToken(record.Usage.InputTokens)
		if input == nil {
			row.unknownInputRequests++
		} else {
			row.inputTokens += *input
			row.knownInputRequests++
		}
		output := knownProviderUsageToken(record.Usage.OutputTokens)
		if output == nil {
			row.unknownOutputRequests++
		} else {
			row.outputTokens += *output
			row.knownOutputRequests++
		}
		total := knownProviderUsageToken(record.Usage.TotalTokens)
		if total == nil {
			row.unknownTotalRequests++
			continue
		}
		row.totalTokens += *total
		row.knownTotalRequests++
	}

	rows := make([]providerUsageSummary, 0, len(groups))
	for _, row := range groups {
		rows = append(rows, *row)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].provider == rows[j].provider {
			return rows[i].model < rows[j].model
		}
		return rows[i].provider < rows[j].provider
	})
	return rows
}

func providerUsageTokenSummary(total int64, knownRequests int) string {
	if knownRequests == 0 {
		return "未知"
	}
	return fmt.Sprintf("%d", total)
}

func knownProviderUsageToken(value *int64) *int64 {
	if value == nil || *value < 0 {
		return nil
	}
	return value
}
