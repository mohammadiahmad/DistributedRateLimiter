package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"
)

const (
	requestLimit = 200
	window       = time.Second
)

type rollingLimiter struct {
	mu       sync.Mutex
	requests []time.Time
}

func (l *rollingLimiter) allow(now time.Time) (bool, int, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	cutoff := now.Add(-window)
	firstActive := 0
	for firstActive < len(l.requests) && !l.requests[firstActive].After(cutoff) {
		firstActive++
	}
	l.requests = l.requests[firstActive:]

	if len(l.requests) >= requestLimit {
		wait := l.requests[0].Add(window).Sub(now)
		return false, 0, wait
	}

	l.requests = append(l.requests, now)
	return true, requestLimit - len(l.requests), 0
}

func main() {
	limiter := &rollingLimiter{}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	mux.HandleFunc("GET /api", func(w http.ResponseWriter, _ *http.Request) {
		allowed, remaining, wait := limiter.allow(time.Now())
		w.Header().Set("X-RateLimit-Limit", strconv.Itoa(requestLimit))
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
		if !allowed {
			seconds := int(wait.Seconds())
			if wait%time.Second != 0 {
				seconds++
			}
			w.Header().Set("Retry-After", strconv.Itoa(seconds))
			http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"message": "mock external API response",
		})
	})

	addr := os.Getenv("MOCK_API_ADDR")
	if addr == "" {
		addr = ":8081"
	}
	log.Printf("mock external API listening on %s (limit: %d requests per rolling second)", addr, requestLimit)
	log.Fatal(http.ListenAndServe(addr, mux))
}
