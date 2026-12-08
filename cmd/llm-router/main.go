package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/internal/gateway"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "batch" {
		if err := runBatch(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		return
	}

	configPath := flag.String("config", "examples/ollama.yaml", "网关 YAML 配置文件")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "用法：llm-router [--config 配置文件]")
		fmt.Fprintln(flag.CommandLine.Output(), "启动模型路由网关及调试台。语音生成接口为 POST /v1/audio/speech，语音转写接口为 POST /v1/audio/transcriptions（使用 multipart 字段 file、model 和可选的 language）。")
		flag.PrintDefaults()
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
	fmt.Printf("模型路由网关正在监听 %s\n", cfg.Address)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
