package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/mohammadiahmad/DistributedRateLimiter/internal/ratelimiter"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := ratelimiter.LoadConfig()
	if err != nil {
		return err
	}
	return ratelimiter.Run(ctx, cfg)
}
