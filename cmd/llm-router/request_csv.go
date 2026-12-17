package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/gateway/usage_costs"
	"github.com/zhyzx35607/llm-router-gateway/internal/gateway"
)

func runRequestCSVWithDiagnostic(args []string, output, diagnostic io.Writer) error {
	flags := flag.NewFlagSet("request-csv", flag.ContinueOnError)
	flags.SetOutput(diagnostic)
	configPath := flags.String("config", "", "网关 YAML 配置文件")
	from := flags.String("from", "", "开始日期（UTC，YYYY-MM-DD；默认截至结束日期的最近 7 个 UTC 日期）")
	to := flags.String("to", "", "结束日期（UTC，YYYY-MM-DD；默认今天）")
	flags.Usage = func() {
		fmt.Fprintln(output, "用法：llm-router request-csv --config 配置文件 [--from 日期] [--to 日期]")
		fmt.Fprintln(output, "读取本地请求记录，将请求时间、服务商、模型、状态、延迟和令牌用量等脱敏明细以 CSV 写入标准输出。日期按 UTC 筛选且包含首尾日期；未指定日期时默认最近 7 个 UTC 日期（含今天）。不导出提示词、请求或响应正文、API 密钥及其他凭据，也不会向上游发送请求。")
		flags.SetOutput(output)
		printFlagDefaults(flags)
		flags.SetOutput(diagnostic)
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("request-csv 命令不接受位置参数")
	}
	if strings.TrimSpace(*configPath) == "" {
		return errors.New("request-csv 命令需要 --config 配置文件")
	}
	start, end, err := providerUsageDateRange(*from, *to, time.Now().UTC())
	if err != nil {
		return fmt.Errorf("日期范围无效（请使用 YYYY-MM-DD，且 --from 不晚于 --to）：%w", err)
	}

	config, err := gateway.LoadConfig(*configPath)
	if err != nil {
		return fmt.Errorf("配置问题：无法加载网关配置：%w", err)
	}
	if config.UsageCostsStore == nil {
		return errors.New("配置问题：用量记录存储不可用")
	}
	defer config.UsageCostsStore.Close()
	rows, err := config.UsageCostsStore.Requests(start.Format(providerUsageDateLayout), end.Format(providerUsageDateLayout), "")
	if err != nil {
		return fmt.Errorf("读取请求记录失败：%w", err)
	}
	if len(rows) == 0 {
		fmt.Fprintln(diagnostic, "所选日期范围内没有匹配的请求记录；CSV 仅包含表头。")
	}
	if err := usage_costs.WriteRequestCSV(output, rows); err != nil {
		return fmt.Errorf("写入请求 CSV 失败：%w", err)
	}
	return nil
}
