package ratelimiter

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
)

// Config contains the settings needed to run one rate-limiter node.
type Config struct {
	Addr       string
	RedisAddr  string
	ScriptPath string
	Key        string
	Capacity   int
	RefillRate int
	Upstream   string
}

func LoadConfig() (Config, error) {
	cfg := Config{
		Addr:       env("RATE_LIMITER_ADDR", ":8080"),
		RedisAddr:  env("REDIS_ADDR", "127.0.0.1:6379"),
		ScriptPath: os.Getenv("LUA_SCRIPT_PATH"),
		Key:        env("RATE_LIMIT_KEY", "rate-limit:mock-api"),
		Upstream:   env("MOCK_API_URL", "http://127.0.0.1:8081/api"),
	}

	var err error
	if cfg.Capacity, err = positiveIntEnv("RATE_LIMIT_CAPACITY", 200); err != nil {
		return Config{}, err
	}
	if cfg.RefillRate, err = positiveIntEnv("RATE_LIMIT_REFILL_RATE", 200); err != nil {
		return Config{}, err
	}
	if err := validateUpstream(cfg.Upstream); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func positiveIntEnv(key string, fallback int) (int, error) {
	value := os.Getenv(key)
	if value == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer", key)
	}
	return n, nil
}

func validateUpstream(rawURL string) error {
	parsed, err := url.ParseRequestURI(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("MOCK_API_URL must be an absolute HTTP or HTTPS URL")
	}
	return nil
}
