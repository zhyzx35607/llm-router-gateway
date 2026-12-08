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
		fmt.Fprintln(os.Stderr, "用法：llm-router [--config 配置文件]")
		fmt.Fprintf(os.Stderr, "  --config：网关 YAML 配置文件（默认：%q）\n", flag.Lookup("config").DefValue)
		fmt.Fprintln(os.Stderr, "启动后访问 /vision-playground/ 上传图片并调用已配置的视觉模型。")
		fmt.Fprintln(os.Stderr, "批量请求帮助：llm-router batch --help")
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
	fmt.Printf("llm-router listening on %s\n", cfg.Address)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
