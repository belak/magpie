// Package provider holds what the metadata provider clients share.
package provider

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// RateLimitedError is returned when a provider asks clients to slow down.
// RetryAfter is how long it asked to wait, or 0 when it didn't say.
type RateLimitedError struct {
	Provider   string
	RetryAfter time.Duration
}

func (e *RateLimitedError) Error() string {
	msg := e.Provider + ": rate limited"
	if e.RetryAfter > 0 {
		msg += ", retry after " + e.RetryAfter.String()
	}
	return msg
}

// RateLimited builds a RateLimitedError from a response's Retry-After
// header, which is either seconds or an HTTP date.
func RateLimited(name string, h http.Header, now time.Time) *RateLimitedError {
	err := &RateLimitedError{Provider: name}
	value := strings.TrimSpace(h.Get("Retry-After"))
	if secs, convErr := strconv.Atoi(value); convErr == nil && secs > 0 {
		err.RetryAfter = time.Duration(secs) * time.Second
	} else if at, parseErr := http.ParseTime(value); parseErr == nil && at.After(now) {
		err.RetryAfter = at.Sub(now)
	}
	return err
}

// Pacer spaces calls at least Interval apart, across goroutines. The zero
// value doesn't wait.
type Pacer struct {
	Interval time.Duration

	mu   sync.Mutex
	last time.Time
}

// Wait blocks until Interval has passed since the last call returned.
func (p *Pacer) Wait(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if delay := time.Until(p.last.Add(p.Interval)); delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}
	p.last = time.Now()
	return nil
}
