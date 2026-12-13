package handler

import (
	"net/http"
	"strings"
)

// CORS lets browser apps on the listed origins (e.g. "http://localhost:5000")
// call the API, with cookies. Requests from any other origin get no CORS headers,
// so the browser blocks them.
//
// Only list your own front ends: an allowed origin can make signed-in requests
// with the user's cookie. Never allow "*" or reflect any Origin back.
func CORS(allowedOrigins []string) func(http.Handler) http.Handler {
	allowed := make(map[string]bool, len(allowedOrigins))
	for _, o := range allowedOrigins {
		allowed[o] = true
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin == "" {
				// Not a cross-origin browser request (mobile app, curl, same origin).
				next.ServeHTTP(w, r)
				return
			}

			h := w.Header()
			// The response differs per Origin, so caches must not mix them up.
			h.Add("Vary", "Origin")
			ok := allowed[origin]
			if ok {
				h.Set("Access-Control-Allow-Origin", origin)
				h.Set("Access-Control-Allow-Credentials", "true") // send and accept cookies
			}

			// Preflight: the browser asks whether the real request is allowed.
			// Answer it here; it never reaches the routes or the rate limiter.
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				if !ok {
					w.WriteHeader(http.StatusForbidden)
					return
				}
				h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE")
				h.Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Client")
				h.Set("Access-Control-Max-Age", "600") // browser may skip preflights for 10 minutes
				w.WriteHeader(http.StatusNoContent)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// ParseList splits a comma-separated list (origins, client IDs) like
// "http://localhost:5000, https://app.example.com" and drops empty entries.
func ParseList(s string) []string {
	var origins []string
	for _, o := range strings.Split(s, ",") {
		if o = strings.TrimSpace(o); o != "" {
			origins = append(origins, o)
		}
	}
	return origins
}
