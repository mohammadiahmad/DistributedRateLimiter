package mockapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"
)

func newHandler() http.Handler {
	limiter := &rollingLimiter{}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /api", func(w http.ResponseWriter, _ *http.Request) {
		allowed, remaining, wait := limiter.allow()
		w.Header().Set("X-RateLimit-Limit", strconv.Itoa(requestLimit))
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
		if !allowed {
			seconds := int(wait / time.Second)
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
	return mux
}
