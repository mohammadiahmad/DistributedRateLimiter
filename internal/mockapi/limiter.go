package mockapi

import (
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

func (l *rollingLimiter) allow() (bool, int, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	cutoff := now.Add(-window)
	firstActive := 0
	for firstActive < len(l.requests) && !l.requests[firstActive].After(cutoff) {
		firstActive++
	}
	l.requests = l.requests[firstActive:]

	if len(l.requests) >= requestLimit {
		return false, 0, l.requests[0].Add(window).Sub(now)
	}

	l.requests = append(l.requests, now)
	return true, requestLimit - len(l.requests), 0
}
