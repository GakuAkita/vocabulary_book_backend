package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// sendFrom sends one request from remoteAddr through h and returns the status code.
func sendFrom(h http.Handler, remoteAddr string) int {
	req := httptest.NewRequest(http.MethodPost, "/signin", nil)
	req.RemoteAddr = remoteAddr
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

// okHandler stands in for the real handler behind the limiter.
var okHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})

func TestRateLimiter_BlocksAfterBurst(t *testing.T) {
	// A long interval, so no new request is allowed during the test.
	h := NewRateLimiter(time.Hour, 3).Limit(okHandler)

	for i := 1; i <= 3; i++ {
		if code := sendFrom(h, "1.2.3.4:1000"); code != http.StatusOK {
			t.Fatalf("request %d: status = %d, want %d", i, code, http.StatusOK)
		}
	}
	if code := sendFrom(h, "1.2.3.4:1000"); code != http.StatusTooManyRequests {
		t.Errorf("request 4: status = %d, want %d", code, http.StatusTooManyRequests)
	}
}

func TestRateLimiter_SameIPDifferentPort(t *testing.T) {
	// The port changes per connection, so the limit must be per IP, not per IP:port.
	h := NewRateLimiter(time.Hour, 1).Limit(okHandler)

	sendFrom(h, "1.2.3.4:1000")
	if code := sendFrom(h, "1.2.3.4:2000"); code != http.StatusTooManyRequests {
		t.Errorf("status = %d, want %d", code, http.StatusTooManyRequests)
	}
}

func TestRateLimiter_IPsAreIndependent(t *testing.T) {
	h := NewRateLimiter(time.Hour, 1).Limit(okHandler)

	sendFrom(h, "1.2.3.4:1000")
	if code := sendFrom(h, "5.6.7.8:1000"); code != http.StatusOK {
		t.Errorf("other IP: status = %d, want %d", code, http.StatusOK)
	}
}

func TestRateLimiter_IgnoresForwardedFor(t *testing.T) {
	// A client must not escape the limit by faking X-Forwarded-For.
	h := NewRateLimiter(time.Hour, 1).Limit(okHandler)

	sendFrom(h, "1.2.3.4:1000")
	req := httptest.NewRequest(http.MethodPost, "/signin", nil)
	req.RemoteAddr = "1.2.3.4:1000"
	req.Header.Set("X-Forwarded-For", "9.9.9.9")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusTooManyRequests {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusTooManyRequests)
	}
}
