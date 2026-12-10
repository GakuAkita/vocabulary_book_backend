package handler

import (
	"fmt"
	"net/url"
	"strconv"
	"time"
)

// paramParser reads typed values from a query string.
// It keeps the first error so callers can check once after reading every field.
type paramParser struct {
	q   url.Values
	err error
}

// Int returns the value of key as an int, or def if key is missing or empty.
func (p *paramParser) Int(key string, def int) int {
	s := p.q.Get(key)
	if s == "" || p.err != nil {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		p.err = fmt.Errorf("invalid %s: must be an integer", key)
		return def
	}
	return n
}

// String returns the value of key, or def if key is missing or empty.
// It records an error if the value is longer than maxLen bytes.
func (p *paramParser) String(key, def string, maxLen int) string {
	s := p.q.Get(key)
	if s == "" || p.err != nil {
		return def
	}
	if len(s) > maxLen {
		p.err = fmt.Errorf("invalid %s: must be at most %d bytes", key, maxLen)
		return def
	}
	return s
}

// Time returns the value of key parsed as RFC3339, or the zero time if key is missing or empty.
func (p *paramParser) Time(key string) time.Time {
	s := p.q.Get(key)
	if s == "" || p.err != nil {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		p.err = fmt.Errorf("invalid %s: expected RFC3339, e.g. 2026-11-30T00:00:00Z", key)
		return time.Time{}
	}
	return t
}
