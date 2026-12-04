package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/zhyzx35607/llm-router-gateway/internal/gateway"
)

func main() {
	configPath := flag.String("config", "examples/ollama.yaml", "path to gateway YAML configuration")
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
