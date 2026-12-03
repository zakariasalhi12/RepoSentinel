// Package httpx contains small HTTP helpers shared by the GitHub and
// XposedOrNot clients: request pacing, backoff and Retry-After handling.
package httpx

import (
	"context"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// Limiter spaces requests so that at most roughly perSecond are started each
// second. It is safe for concurrent use.
type Limiter struct {
	mu       sync.Mutex
	interval time.Duration
	next     time.Time
}

// NewLimiter returns a limiter for perSecond requests per second. A value less
// than or equal to zero disables pacing.
func NewLimiter(perSecond int) *Limiter {
	if perSecond <= 0 {
		return &Limiter{}
	}
	interval := time.Second / time.Duration(perSecond)
	if interval <= 0 {
		interval = time.Nanosecond
	}
	return &Limiter{interval: interval}
}

// Wait blocks until the next request slot is available or ctx is cancelled.
func (l *Limiter) Wait(ctx context.Context) error {
	if l == nil || l.interval <= 0 {
		return nil
	}

	l.mu.Lock()
	now := time.Now()
	if l.next.Before(now) {
		l.next = now
	}
	wait := l.next.Sub(now)
	l.next = l.next.Add(l.interval)
	l.mu.Unlock()

	if wait <= 0 {
		return nil
	}

	return Sleep(ctx, wait)
}

// Sleep waits for d or until ctx is cancelled.
func Sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}

	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Backoff returns an exponential delay for the given zero-based attempt.
func Backoff(attempt int) time.Duration {
	if attempt < 0 {
		attempt = 0
	}

	delay := 500 * time.Millisecond << attempt
	if delay <= 0 || delay > 30*time.Second {
		return 30 * time.Second
	}
	return delay
}

// RetryableStatus reports whether an HTTP status is worth retrying.
func RetryableStatus(code int) bool {
	switch code {
	case http.StatusTooManyRequests,
		http.StatusInternalServerError,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:
		return true
	}
	return false
}

// RetryAfter extracts a delay from Retry-After or GitHub's rate-limit headers.
func RetryAfter(resp *http.Response) time.Duration {
	if resp == nil {
		return 0
	}

	if value := resp.Header.Get("Retry-After"); value != "" {
		if seconds, err := strconv.ParseInt(value, 10, 64); err == nil && seconds > 0 {
			maxSeconds := int64((1<<63 - 1) / int64(time.Second))
			if seconds > maxSeconds {
				return time.Duration(1<<63 - 1)
			}
			return time.Duration(seconds) * time.Second
		}
		if when, err := http.ParseTime(value); err == nil {
			if d := time.Until(when); d > 0 {
				return d
			}
		}
	}

	if resp.Header.Get("X-RateLimit-Remaining") == "0" {
		if value := resp.Header.Get("X-RateLimit-Reset"); value != "" {
			if seconds, err := strconv.ParseInt(value, 10, 64); err == nil {
				if d := time.Until(time.Unix(seconds, 0)); d > 0 {
					return d
				}
			}
		}
	}

	return 0
}
