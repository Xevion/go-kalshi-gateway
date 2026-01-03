package main

import (
	"fmt"
	"os"

	"github.com/xevion/go-kalshi-gateway/internal/server"
)

func main() {
	cfg, err := server.NewConfig()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load configuration: %v\n", err)
		os.Exit(1)
	}

	if err := server.Run(cfg); err != nil {
		fmt.Fprintf(os.Stderr, "Server failed: %v\n", err)
		os.Exit(1)
	}
}
