package ratelimiter

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"time"

	redisassets "github.com/mohammadiahmad/DistributedRateLimiter/redis"
	"github.com/redis/go-redis/v9"
)

// Decision is the result of checking one request against the shared bucket.
type Decision struct {
	Allowed    bool
	Remaining  int64
	RetryAfter time.Duration
}

// Limiter evaluates the feature's atomic Redis token-bucket script.
type Limiter struct {
	redis      redis.UniversalClient
	script     *redis.Script
	key        string
	capacity   string
	refillRate string
}

// New loads the embedded script, or the supplied script path, into Redis.
// An empty scriptPath uses the script embedded by the redis package.
func New(ctx context.Context, redisClient redis.UniversalClient, scriptPath, key string, capacity, refillRate int) (*Limiter, error) {
	if capacity <= 0 || refillRate <= 0 {
		return nil, fmt.Errorf("capacity and refill rate must be positive")
	}

	scriptSource := redisassets.TokenBucketScript()
	if scriptPath != "" {
		contents, err := os.ReadFile(scriptPath)
		if err != nil {
			return nil, fmt.Errorf("read Lua script: %w", err)
		}
		scriptSource = string(contents)
	}

	script := redis.NewScript(scriptSource)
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
	allowed, allowedOK := values[0].(int64)
	remaining, remainingOK := values[1].(int64)
	retryMS, retryOK := values[2].(int64)
	if !allowedOK || !remainingOK || !retryOK || (allowed != 0 && allowed != 1) {
		return Decision{}, fmt.Errorf("invalid rate-limiter response values: %#v", values)
	}
	return Decision{
		Allowed: allowed == 1, Remaining: remaining,
		RetryAfter: time.Duration(retryMS) * time.Millisecond,
	}, nil
}

func (l *Limiter) Capacity() string { return l.capacity }
