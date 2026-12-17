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

func runUsageCSV(args []string, output io.Writer) error {
	return runUsageCSVWithDiagnostic(args, output, io.Discard)
}

func runUsageCSVWithDiagnostic(args []string, output, diagnostic io.Writer) error {
	flags := flag.NewFlagSet("usage-csv", flag.ContinueOnError)
	flags.SetOutput(output)
	configPath := flags.String("config", "", "网关 YAML 配置文件")
	from := flags.String("from", "", "开始日期（UTC，YYYY-MM-DD；默认最近 7 个 UTC 日期）")
	to := flags.String("to", "", "结束日期（UTC，YYYY-MM-DD；默认今天）")
	flags.Usage = func() {
		fmt.Fprintln(output, "用法：llm-router usage-csv --config 配置文件 [--from 日期] [--to 日期]")
		fmt.Fprintln(output, "将本地已保存的用量按 UTC 日期、服务商和模型汇总为 CSV 并写入标准输出。日期范围包含首尾日期；未指定日期时默认最近 7 个 UTC 日期（含今天）。")
		printFlagDefaults(flags)
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("usage-csv 命令不接受位置参数")
	}
	if strings.TrimSpace(*configPath) == "" {
		return errors.New("usage-csv 命令需要 --config 配置文件")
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

	start, end, err := providerUsageDateRange(*from, *to, time.Now().UTC())
	if err != nil {
		return fmt.Errorf("日期范围无效（请使用 YYYY-MM-DD，且 --from 不晚于 --to）：%w", err)
	}
	rows, err := config.UsageCostsStore.Summary(start.Format(providerUsageDateLayout), end.Format(providerUsageDateLayout))
	if err != nil {
		return fmt.Errorf("读取用量汇总失败：%w", err)
	}
	if len(rows) == 0 {
		fmt.Fprintln(diagnostic, "所选日期范围内没有匹配的用量记录；CSV 仅包含表头。")
	}
	if err := usage_costs.WriteCSV(output, rows); err != nil {
		return fmt.Errorf("写入用量 CSV 失败：%w", err)
	}
	return nil
}
