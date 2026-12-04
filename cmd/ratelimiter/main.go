package main

import (
	"context"
	"log"
	"os"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/mohammadiahmad/DistributedRateLimiter/internal/mockproxy"
	"github.com/mohammadiahmad/DistributedRateLimiter/internal/ratelimiter"
	"github.com/redis/go-redis/v9"
)

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	n, err := strconv.Atoi(value)
	if err != nil || n <= 0 {
		log.Fatalf("%s must be a positive integer", key)
	}
	return n
}

func main() {
	redisClient := redis.NewClient(&redis.Options{Addr: env("REDIS_ADDR", "127.0.0.1:6379")})
	defer redisClient.Close()
	limiter, err := ratelimiter.New(
		context.Background(),
		redisClient,
		env("LUA_SCRIPT_PATH", "redis/token_bucket.lua"),
		env("RATE_LIMIT_KEY", "rate-limit:mock-api"),
		envInt("RATE_LIMIT_CAPACITY", 200),
		envInt("RATE_LIMIT_REFILL_RATE", 200),
	)
	if err != nil {
		log.Fatal(err)
	}

	app := fiber.New()
	app.Get("/healthz", func(c *fiber.Ctx) error {
		return c.SendStatus(fiber.StatusOK)
	})
	proxy := mockproxy.NewHandler(limiter, env("MOCK_API_URL", "http://127.0.0.1:8081/api"))
	app.Get("/api", proxy.Handle)

	addr := env("RATE_LIMITER_ADDR", ":8080")
	log.Printf("rate limiter listening on %s", addr)
	log.Fatal(app.Listen(addr))
}
