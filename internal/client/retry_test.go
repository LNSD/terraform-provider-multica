package client

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LNSD/terraform-provider-multica/internal/multicatest"
)

// newRetryTestClient returns a Client with a backoff short enough for tests,
// for a server answering every request to /api/x with handler.
func newRetryTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := multicatest.Start(t)
	server.Handle("/api/x", handler)
	c := newClient(t, server.URL)
	c.retryBaseDelay = time.Millisecond
	return c
}

func TestSend_GetAfterTransientStatuses_Retries(t *testing.T) {
	//* Given
	var calls atomic.Int32
	c := newRetryTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1:
			w.Header().Set("Retry-After", "0")
			respond(t, w, http.StatusTooManyRequests, `{"error":"slow down"}`)
		case 2:
			respond(t, w, http.StatusBadGateway, ``)
		default:
			respond(t, w, http.StatusOK, `{"name":"ok"}`)
		}
	})

	//* When
	var out struct{ Name string }
	err := c.do(t.Context(), http.MethodGet, "/api/x", nil, &out)

	//* Then
	if err != nil || out.Name != "ok" {
		t.Fatalf("do() = %v, %q; want nil, \"ok\"", err, out.Name)
	}
	if calls.Load() != 3 {
		t.Errorf("calls = %d, want 3", calls.Load())
	}
}

func TestSend_PatchAfterRetryableStatus_ResendsBody(t *testing.T) {
	//* Given
	var calls atomic.Int32
	c := newRetryTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		buf := make([]byte, 64)
		n, _ := r.Body.Read(buf)
		if string(buf[:n]) != `{"a":1}` {
			t.Errorf("body = %q", buf[:n])
		}
		if calls.Add(1) == 1 {
			respond(t, w, http.StatusServiceUnavailable, ``)
			return
		}
		respond(t, w, http.StatusOK, `{}`)
	})

	//* When
	err := c.do(t.Context(), http.MethodPatch, "/api/x", map[string]int{"a": 1}, nil)

	//* Then
	if err != nil || calls.Load() != 2 {
		t.Errorf("do() = %v after %d calls, want nil after 2", err, calls.Load())
	}
}

func TestSend_PostOnTransientStatus_DoesNotRetry(t *testing.T) {
	//* Given
	var calls atomic.Int32
	c := newRetryTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		respond(t, w, http.StatusTooManyRequests, ``)
	})

	//* When
	err := c.do(t.Context(), http.MethodPost, "/api/x", map[string]int{}, nil)

	//* Then
	if err == nil || calls.Load() != 1 {
		t.Errorf("do() = %v after %d calls, want an error after 1", err, calls.Load())
	}
}

func TestSend_OnOtherError_DoesNotRetry(t *testing.T) {
	//* Given
	var calls atomic.Int32
	c := newRetryTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		respond(t, w, http.StatusInternalServerError, ``)
	})

	//* When
	err := c.do(t.Context(), http.MethodGet, "/api/x", nil, nil)

	//* Then
	if err == nil || calls.Load() != 1 {
		t.Errorf("do() = %v after %d calls, want an error after 1", err, calls.Load())
	}
}

func TestSend_RetriesExhausted_ReturnsLastAPIError(t *testing.T) {
	//* Given
	var calls atomic.Int32
	c := newRetryTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		respond(t, w, http.StatusGatewayTimeout, ``)
	})

	//* When
	err := c.do(t.Context(), http.MethodDelete, "/api/x", nil, nil)

	//* Then
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusGatewayTimeout {
		t.Errorf("do() error = %v, want a 504 APIError", err)
	}
	if calls.Load() != DefaultMaxRetries+1 {
		t.Errorf("calls = %d, want %d", calls.Load(), DefaultMaxRetries+1)
	}
}

func TestSend_ContextEndsDuringWait_StopsRetrying(t *testing.T) {
	//* Given
	var calls atomic.Int32
	c := newRetryTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "20")
		respond(t, w, http.StatusTooManyRequests, ``)
	})
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	//* When
	start := time.Now()
	err := c.do(ctx, http.MethodGet, "/api/x", nil, nil)

	//* Then
	if err == nil || calls.Load() != 1 || time.Since(start) > 5*time.Second {
		t.Errorf("do() = %v after %d calls in %s, want an error after 1 call, promptly", err, calls.Load(), time.Since(start))
	}
}

func TestSend_WithZeroMaxRetries_DoesNotRetry(t *testing.T) {
	//* Given
	var calls atomic.Int32
	c := newRetryTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		respond(t, w, http.StatusServiceUnavailable, ``)
	})
	c.maxRetries = 0

	//* When
	err := c.do(t.Context(), http.MethodGet, "/api/x", nil, nil)

	//* Then
	if err == nil || calls.Load() != 1 {
		t.Errorf("do() = %v after %d calls, want an error after 1", err, calls.Load())
	}
}
