// Package mockproxy exposes a rate-limited endpoint that forwards to the mock API.
package mockproxy

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/mohammadiahmad/DistributedRateLimiter/internal/ratelimiter"
)

type Checker interface {
	Check(context.Context) (ratelimiter.Decision, error)
	Capacity() string
}

type Handler struct {
	limiter  Checker
	upstream string
	client   *http.Client
}

func NewHandler(limiter Checker, upstream string) *Handler {
	return &Handler{
		limiter: limiter, upstream: upstream,
		client: &http.Client{Timeout: 10 * time.Second},
	}
}

func (h *Handler) Handle(c *fiber.Ctx) error {
	decision, err := h.limiter.Check(c.Context())
	if err != nil {
		c.Set("Retry-After", "1")
		return c.Status(fiber.StatusServiceUnavailable).SendString("rate limiter unavailable\n")
	}
	c.Set("X-RateLimit-Limit", h.limiter.Capacity())
	c.Set("X-RateLimit-Remaining", strconv.FormatInt(decision.Remaining, 10))
	if !decision.Allowed {
		seconds := int64((decision.RetryAfter + time.Second - 1) / time.Second)
		c.Set("Retry-After", strconv.FormatInt(seconds, 10))
		return c.Status(fiber.StatusTooManyRequests).SendString("rate limit exceeded\n")
	}

	req, err := http.NewRequestWithContext(c.Context(), http.MethodGet, h.upstream, nil)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).SendString("could not create upstream request\n")
	}
	resp, err := h.client.Do(req)
	if err != nil {
		return c.Status(fiber.StatusBadGateway).SendString("mock API unavailable\n")
	}
	defer resp.Body.Close()
	for _, name := range []string{"Content-Type", "Retry-After"} {
		if value := resp.Header.Get(name); value != "" {
			c.Set(name, value)
		}
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return c.Status(fiber.StatusBadGateway).SendString("could not read mock API response\n")
	}
	c.Status(resp.StatusCode)
	return c.Send(body)
}
