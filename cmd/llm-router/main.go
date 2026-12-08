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

	configPath := flag.String("config", "examples/ollama.yaml", "path to gateway YAML configuration")
	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "用法：llm-router [--config 配置文件]")
		fmt.Fprintln(flag.CommandLine.Output(), "启动模型路由网关及调试台。音频转写可通过 /v1/audio/transcriptions 调用，语音生成可通过 /v1/audio/speech 调用。")
		flag.PrintDefaults()
	}
	flag.CommandLine.Lookup("config").Usage = "网关 YAML 配置文件"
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
