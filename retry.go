package tesseractpro

import (
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// backoff computes retry delays: exponential with jitter, unless the
// response says how long to wait.
type backoff struct {
	base time.Duration // delay before the first retry, before jitter
	max  time.Duration // cap of the exponential delay
	// maxRetryAfter is the longest Retry-After the client waits for; a
	// longer one is returned to the caller as the error.
	maxRetryAfter time.Duration
}

var defaultBackoff = backoff{base: 500 * time.Millisecond, max: 8 * time.Second, maxRetryAfter: 60 * time.Second}

// delay is the wait before retry number attempt+1: base·2^attempt, capped,
// with equal jitter (half fixed, half random).
func (b backoff) delay(attempt int) time.Duration {
	d := b.base << min(attempt, 16)
	if d > b.max || d <= 0 {
		d = b.max
	}
	half := d / 2
	if half <= 0 {
		return d
	}
	return half + rand.N(half+1) //nolint:gosec // jitter needs no cryptographic randomness
}

// retryDelay is the wait before retrying a response; ok is false when the
// server asks for a longer wait than the client is willing to block for.
func (b backoff) retryDelay(attempt int, h http.Header) (time.Duration, bool) {
	if d, ok := parseRetryAfter(h, time.Now()); ok {
		return d, d <= b.maxRetryAfter
	}
	return b.delay(attempt), true
}

// isRetryableMethod reports whether a request may be sent again: idempotent
// methods, and POSTs that carry an Idempotency-Key.
func isRetryableMethod(method string, h http.Header) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodPut, http.MethodDelete:
		return true
	case http.MethodPost:
		return h.Get("Idempotency-Key") != ""
	}
	return false
}

func isRetryableStatus(status int) bool {
	return status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable
}

// parseRetryAfter reads Retry-After as seconds or as an HTTP date.
func parseRetryAfter(h http.Header, now time.Time) (time.Duration, bool) {
	v := strings.TrimSpace(h.Get("Retry-After"))
	if v == "" {
		return 0, false
	}
	if secs, err := strconv.Atoi(v); err == nil {
		return time.Duration(max(secs, 0)) * time.Second, true
	}
	if t, err := http.ParseTime(v); err == nil {
		return max(t.Sub(now), 0), true
	}
	return 0, false
}

func headerInt(h http.Header, key string) (int, bool) {
	v := h.Get(key)
	if v == "" {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	return n, err == nil
}
