package ratelimiter

import (
	"context"
	"fmt"
	"log"
	"net"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
)

// Run builds the rate-limiter feature and serves it until its context is canceled.
func Run(ctx context.Context, cfg Config) error {
	redisClient := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
	limiter, err := New(ctx, redisClient, cfg.ScriptPath, cfg.Key, cfg.Capacity, cfg.RefillRate)
	if err != nil {
		_ = redisClient.Close()
		return err
	}
	defer redisClient.Close()

	api := fiber.New(fiber.Config{DisableStartupMessage: true})
	api.Get("/healthz", func(c *fiber.Ctx) error { return c.SendStatus(fiber.StatusOK) })
	api.Get("/api", newAPIHandler(limiter, cfg.Upstream).handle)

	listener, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", cfg.Addr, err)
	}
	ready := make(chan struct{})
	api.Hooks().OnListen(func(fiber.ListenData) error {
		close(ready)
		return nil
	})
	listenErr := make(chan error, 1)
	go func() { listenErr <- api.Listener(listener) }()
	select {
	case <-ready:
	case err := <-listenErr:
		return fmt.Errorf("serve rate limiter: %w", err)
	}
	log.Printf("rate limiter listening on %s (capacity: %s, refill rate: %d/s)", cfg.Addr, limiter.Capacity(), cfg.RefillRate)

	select {
	case err := <-listenErr:
		if err != nil {
			return fmt.Errorf("serve rate limiter: %w", err)
		}
		return nil
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := api.ShutdownWithContext(shutdownCtx); err != nil {
			return fmt.Errorf("shut down rate limiter: %w", err)
		}
		<-listenErr
		return nil
	}
}
