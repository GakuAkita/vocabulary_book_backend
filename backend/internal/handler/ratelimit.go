package handler

import (
	"net"
	"net/http"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// RateLimiter limits how many requests each key (a client IP, or an email) can make.
// Each key gets its own token bucket: `burst` requests at once, then one more every `every`.
type RateLimiter struct {
	every time.Duration
	burst int

	mu      sync.Mutex
	clients map[string]*client
}

type client struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// NewRateLimiter creates a limiter and starts a background cleanup,
// so keys that stopped sending requests don't stay in memory forever.
func NewRateLimiter(every time.Duration, burst int) *RateLimiter {
	rl := &RateLimiter{every: every, burst: burst, clients: make(map[string]*client)}
	go rl.cleanup()
	return rl
}

// Limit wraps next and replies 429 when the client IP is over its limit.
func (rl *RateLimiter) Limit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !rl.allow(clientIP(r)) {
			http.Error(w, "Too many requests", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// allow reports whether key may make a request now, and uses up one if so.
func (rl *RateLimiter) allow(key string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	c, ok := rl.clients[key]
	if !ok {
		c = &client{limiter: rate.NewLimiter(rate.Every(rl.every), rl.burst)}
		rl.clients[key] = c
	}
	c.lastSeen = time.Now()
	return c.limiter.Allow()
}

// cleanup removes keys idle long enough for their bucket to refill completely
// (every × burst). Forgetting them then changes nothing: a new bucket starts full too.
func (rl *RateLimiter) cleanup() {
	refill := rl.every * time.Duration(rl.burst)
	for {
		time.Sleep(time.Minute)
		rl.mu.Lock()
		for key, c := range rl.clients {
			if time.Since(c.lastSeen) > refill {
				delete(rl.clients, key)
			}
		}
		rl.mu.Unlock()
	}
}

// clientIP returns the IP of the direct connection.
// X-Forwarded-For is ignored on purpose: clients can fake it.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
