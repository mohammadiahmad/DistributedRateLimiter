package ratelimiter

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
)

type checker interface {
	Check(context.Context) (Decision, error)
	Capacity() string
}

type apiHandler struct {
	limiter  checker
	upstream string
	client   *http.Client
}

func newAPIHandler(limiter checker, upstream string) *apiHandler {
	return &apiHandler{
		limiter: limiter, upstream: upstream,
		client: &http.Client{Timeout: 10 * time.Second},
	}
}

func (h *apiHandler) handle(c *fiber.Ctx) error {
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

	request, err := http.NewRequestWithContext(c.Context(), http.MethodGet, h.upstream, nil)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).SendString("could not create upstream request\n")
	}
	response, err := h.client.Do(request)
	if err != nil {
		return c.Status(fiber.StatusBadGateway).SendString("mock API unavailable\n")
	}
	defer response.Body.Close()
	for _, name := range []string{"Content-Type", "Retry-After"} {
		if value := response.Header.Get(name); value != "" {
			c.Set(name, value)
		}
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return c.Status(fiber.StatusBadGateway).SendString("could not read mock API response\n")
	}
	return c.Status(response.StatusCode).Send(body)
}
