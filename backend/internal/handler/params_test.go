package handler

import (
	"net/url"
	"testing"
	"time"
)

func TestParamParserInt(t *testing.T) {
	tests := []struct {
		name    string
		query   string
		want    int
		wantErr bool
	}{
		{"present", "limit=20", 20, false},
		{"missing uses default", "", 50, false},
		{"empty uses default", "limit=", 50, false},
		{"negative is still parsed", "limit=-1", -1, false}, // range checks are the caller's job
		{"not a number", "limit=abc", 50, true},
		{"decimal", "limit=1.5", 50, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q, _ := url.ParseQuery(tt.query)
			p := paramParser{q: q}

			got := p.Int("limit", 50)

			if got != tt.want {
				t.Errorf("Int = %d, want %d", got, tt.want)
			}
			if (p.err != nil) != tt.wantErr {
				t.Errorf("err = %v, wantErr %v", p.err, tt.wantErr)
			}
		})
	}
}

func TestParamParserTime(t *testing.T) {
	tests := []struct {
		name    string
		query   string
		want    time.Time
		wantErr bool
	}{
		{"UTC", "t=2026-11-30T09:00:00Z", time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC), false},
		{"offset encoded as %2B", "t=2026-11-30T18:00:00%2B09:00", time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC), false},
		{"missing is zero", "", time.Time{}, false},
		{"empty is zero", "t=", time.Time{}, false},
		{"unencoded + becomes a space", "t=2026-11-30T18:00:00+09:00", time.Time{}, true},
		{"date only", "t=2026-11-30", time.Time{}, true},
		{"garbage", "t=yesterday", time.Time{}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q, _ := url.ParseQuery(tt.query)
			p := paramParser{q: q}

			got := p.Time("t")

			if !got.Equal(tt.want) {
				t.Errorf("Time = %v, want %v", got, tt.want)
			}
			if (p.err != nil) != tt.wantErr {
				t.Errorf("err = %v, wantErr %v", p.err, tt.wantErr)
			}
		})
	}
}

// After the first error, later calls return their defaults and the first error is kept.
func TestParamParserKeepsFirstError(t *testing.T) {
	q, _ := url.ParseQuery("a=bad&b=also-bad&c=7")
	p := paramParser{q: q}

	p.Int("a", 0)
	firstErr := p.err
	p.Time("b")
	c := p.Int("c", 99)

	if firstErr == nil {
		t.Fatal("expected an error for a")
	}
	if p.err != firstErr {
		t.Errorf("err = %v, want the first error %v", p.err, firstErr)
	}
	if c != 99 {
		t.Errorf("Int after an error = %d, want default 99", c)
	}
}
