package main

import (
	"os"

	"github.com/xevion/go-kalshi-gateway/internal/server"
)

func main() {
	cfg := server.NewConfig()

	if err := server.Run(cfg); err != nil {
		os.Exit(1)
	}
}
