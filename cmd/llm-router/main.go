package main

import (
	"bytes"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/internal/gateway"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "batch":
			if err := runBatch(os.Args[2:]); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			return
		case "route-preview":
			if err := runRoutePreview(os.Args[2:], os.Stdout); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			return
		case "endpoint-check":
			if err := runEndpointCheck(os.Args[2:], os.Stdout); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			return
		case "usage-report":
			if err := runUsageReport(os.Args[2:], os.Stdout); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			return
		case "model-health":
			if err := runModelHealth(os.Args[2:], os.Stdout); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			return
		case "provider-usage":
			if err := runProviderUsage(os.Args[2:], os.Stdout); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			return
		case "usage-csv":
			if err := runUsageCSVWithDiagnostic(os.Args[2:], os.Stdout, os.Stderr); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			return
		case "request-csv":
			if err := runRequestCSVWithDiagnostic(os.Args[2:], os.Stdout, os.Stderr); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			return
		case "route-usage-summary":
			if err := runRouteUsageSummary(os.Args[2:], os.Stdout); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			return
		case "request-usage-summary":
			if err := runRequestUsageSummary(os.Args[2:], os.Stdout); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			return
		}
	}

	configPath := flag.String("config", "examples/ollama.yaml", "网关 YAML 配置文件")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "用法：llm-router [--config 配置文件] | llm-router route-preview ... | llm-router endpoint-check --config 配置文件 [--provider 名称] | llm-router usage-report --config 配置文件 [--from 日期] [--to 日期] | llm-router model-health --config 配置文件 [--from 日期] [--to 日期] | llm-router provider-usage --config 配置文件 [--from 日期] [--to 日期] | llm-router usage-csv --config 配置文件 [--from 日期] [--to 日期] | llm-router request-csv --config 配置文件 [--from 日期] [--to 日期] | llm-router route-usage-summary --config 配置文件 [--provider 名称] [--model 别名] | llm-router request-usage-summary --config 配置文件 [--from 日期] [--to 日期] [--model 别名]")
		fmt.Fprintln(flag.CommandLine.Output(), "启动模型路由网关及调试台。调试台支持上传录音并试听原音、复制转写文本或下载 TXT。")
		fmt.Fprintln(flag.CommandLine.Output(), "聊天请求的 model 可填写已配置的模型别名或已启用的模型友好别名，网关会映射到上游实际模型。")
		fmt.Fprintln(flag.CommandLine.Output(), "打开仪表盘顶部的“用量与费用”，可按 API 客户端、日期和模型筛选请求次数、令牌、平均延迟与估算费用，并查看请求详情或导出 CSV。")
		fmt.Fprintln(flag.CommandLine.Output(), "转写接口 POST /v1/audio/transcriptions 接收 multipart 字段 file、model 和可选的 language，model 使用配置中的模型别名并映射到上游模型。")
		fmt.Fprintln(flag.CommandLine.Output(), "网关沿用服务商地址和认证，成功时返回含 text 字段的 JSON；单个录音上限为 25 MiB，当前仅支持上述已验证的转写字段。")
		printFlagDefaults(flag.CommandLine)
	}
	flag.Parse()

	cfg, err := gateway.LoadConfig(*configPath)
	if err != nil {
		log.Fatal(err)
	}

	server := &http.Server{
		Addr:              cfg.Address,
		Handler:           gateway.New(cfg),
		ReadHeaderTimeout: 10 * time.Second,
	}
	listener, err := net.Listen("tcp", cfg.Address)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("模型路由网关正在监听 %s\n", listener.Addr())
	if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func printFlagDefaults(flags *flag.FlagSet) {
	var defaults bytes.Buffer
	output := flags.Output()
	flags.SetOutput(&defaults)
	flags.PrintDefaults()
	flags.SetOutput(output)
	fmt.Fprint(output, strings.ReplaceAll(defaults.String(), "(default ", "(默认值："))
}
