package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"

	modelcompare "github.com/zhyzx35607/llm-router-gateway/gateway/model_compare"
)

func main() {
	configPath := flag.String("config", "gateway/model_compare/config.json", "JSON model configuration")
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	flag.Parse()

	config, err := modelcompare.LoadConfig(*configPath)
	if err != nil {
		log.Fatal(err)
	}
	server := &http.Server{Addr: *addr, Handler: modelcompare.NewServer(config).Handler()}
	fmt.Fprintf(os.Stderr, "model comparison gateway listening at http://%s\n", *addr)
	log.Fatal(server.ListenAndServe())
}
