package handler

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestCORS(t *testing.T) {
	const allowed = "http://localhost:5000"
	tests := []struct {
		name       string
		method     string
		origin     string // "" = no Origin header
		preflight  bool   // sends Access-Control-Request-Method
		wantStatus int
		wantNext   bool
		wantAllow  string // expected Access-Control-Allow-Origin ("" = none)
	}{
		{"preflight from allowed origin", http.MethodOptions, allowed, true, http.StatusNoContent, false, allowed},
		{"preflight from other origin", http.MethodOptions, "https://evil.example", true, http.StatusForbidden, false, ""},
		{"request from allowed origin", http.MethodPost, allowed, false, http.StatusOK, true, allowed},
		// The server still runs it, but without the header the browser hides the response.
		{"request from other origin", http.MethodPost, "https://evil.example", false, http.StatusOK, true, ""},
		{"no Origin (mobile, curl)", http.MethodPost, "", false, http.StatusOK, true, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			nextCalled := false
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { nextCalled = true })
			h := CORS([]string{allowed})(next)

			req := httptest.NewRequest(tt.method, "/signin", nil)
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			if tt.preflight {
				req.Header.Set("Access-Control-Request-Method", http.MethodPost)
				req.Header.Set("Access-Control-Request-Headers", "content-type,x-client")
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if nextCalled != tt.wantNext {
				t.Errorf("next called = %v, want %v", nextCalled, tt.wantNext)
			}
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != tt.wantAllow {
				t.Errorf("Allow-Origin = %q, want %q", got, tt.wantAllow)
			}
			if tt.wantAllow != "" && rec.Header().Get("Access-Control-Allow-Credentials") != "true" {
				t.Error("Allow-Credentials is not true: cookies won't be sent")
			}
			if tt.wantStatus == http.StatusNoContent && rec.Header().Get("Access-Control-Allow-Headers") == "" {
				t.Error("preflight response has no Allow-Headers")
			}
		})
	}
}

func TestParseOrigins(t *testing.T) {
	got := ParseOrigins(" http://localhost:5000 ,, https://app.example.com ")
	want := []string{"http://localhost:5000", "https://app.example.com"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := ParseOrigins(""); len(got) != 0 {
		t.Errorf("empty input: got %q, want none", got)
	}
}
