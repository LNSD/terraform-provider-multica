package client

import (
	"context"
	"net/http"
	"strconv"
	"time"
)

// DefaultMaxRetries is how many times a request is retried when Config sets
// no MaxRetries.
const DefaultMaxRetries = 3

// maxRetryDelay caps the wait before a retry, whatever the server asks for.
const maxRetryDelay = 30 * time.Second

// retryable reports whether a request may be sent again after a transient
// failure. A POST may create an object, and a lost response would create a
// second one, so it is never retried. PUT, PATCH and DELETE are retried, so
// their body must be the whole desired value of the fields they set: an
// endpoint that appends or toggles must not use PUT or PATCH through do.
func retryable(method string) bool {
	switch method {
	case http.MethodGet, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}

// transientStatus reports whether a status is worth retrying: the server is
// rate limiting, or a proxy in front of it could not reach it.
func transientStatus(status int) bool {
	switch status {
	case http.StatusTooManyRequests, http.StatusBadGateway,
		http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

// retryDelay is the wait before retry number attempt (from 1): the server's
// Retry-After when it sends one, else exponential backoff from base.
func retryDelay(header http.Header, attempt int, base time.Duration) time.Duration {
	delay := base << (attempt - 1)
	if value := header.Get("Retry-After"); value != "" {
		if seconds, err := strconv.Atoi(value); err == nil && seconds >= 0 {
			delay = time.Duration(seconds) * time.Second
		} else if at, err := http.ParseTime(value); err == nil {
			delay = max(time.Until(at), 0)
		}
	}
	return min(delay, maxRetryDelay)
}

// Retry describes a request about to be sent again, for Config.OnRetry.
type Retry struct {
	Method string
	Path   string
	// Status is the transient HTTP status the last attempt got.
	Status int
	// Attempt counts retries from 1.
	Attempt int
	Delay   time.Duration
}

// waitToRetry waits for delay, or returns the context's error when it ends
// first.
func waitToRetry(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
