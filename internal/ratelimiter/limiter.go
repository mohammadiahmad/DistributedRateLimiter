// Package ratelimiter loads and evaluates the Redis token-bucket script.
package ratelimiter

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

type Limiter struct {
	redis      redis.UniversalClient
	script     *redis.Script
	key        string
	capacity   string
	refillRate string
}

type Decision struct {
	Allowed    bool
	Remaining  int64
	RetryAfter time.Duration
}

func New(ctx context.Context, redisClient redis.UniversalClient, scriptPath, key string, capacity, refillRate int) (*Limiter, error) {
	scriptSource, err := os.ReadFile(scriptPath)
	if err != nil {
		return nil, fmt.Errorf("read Lua script: %w", err)
	}
	script := redis.NewScript(string(scriptSource))
	if err := script.Load(ctx, redisClient).Err(); err != nil {
		return nil, fmt.Errorf("load Lua script into Redis: %w", err)
	}
	return &Limiter{
		redis: redisClient, script: script, key: key,
		capacity: strconv.Itoa(capacity), refillRate: strconv.Itoa(refillRate),
	}, nil
}

func (l *Limiter) Check(ctx context.Context) (Decision, error) {
	result, err := l.script.Run(ctx, l.redis, []string{l.key}, l.capacity, l.refillRate, "1").Result()
	if err != nil {
		return Decision{}, fmt.Errorf("evaluate rate-limit script: %w", err)
	}
	values, ok := result.([]any)
	if !ok || len(values) != 3 {
		return Decision{}, fmt.Errorf("invalid rate-limiter response: %T", result)
	}
	allowed, aOK := values[0].(int64)
	remaining, remainingOK := values[1].(int64)
	retryMS, retryOK := values[2].(int64)
	if !aOK || !remainingOK || !retryOK {
		return Decision{}, fmt.Errorf("invalid rate-limiter response values: %#v", values)
	}
	return Decision{
		Allowed: allowed == 1, Remaining: remaining,
		RetryAfter: time.Duration(retryMS) * time.Millisecond,
	}, nil
}

func (l *Limiter) Capacity() string { return l.capacity }
