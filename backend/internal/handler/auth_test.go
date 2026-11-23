package handler

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// newTestAuthHandler returns a handler whose logger discards output.
// The repo is nil: these tests fail validation before reaching the database.
func newTestAuthHandler() *AuthHandler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewAuthHandler(logger, nil)
}

func TestSignup_InvalidJSON(t *testing.T) {
	h := newTestAuthHandler()

	req := httptest.NewRequest(http.MethodPost, "/signup", strings.NewReader(`{bad json`))
	rec := httptest.NewRecorder()

	h.Signup(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status =%d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestSignup_EmailEmpty(t *testing.T) {
	h := newTestAuthHandler()

	req := httptest.NewRequest(http.MethodPost, "/signup", strings.NewReader(`{"email":"","password":"test123"}`))
	rec := httptest.NewRecorder()

	h.Signup(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestSignup_PasswordEmpty(t *testing.T) {
	h := newTestAuthHandler()

	req := httptest.NewRequest(http.MethodPost, "/signup", strings.NewReader(`{"email":"treat@gmail.com","password":""}`))
	rec := httptest.NewRecorder()

	h.Signup(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}

}

func TestSignup_InvalidEmail(t *testing.T) {
	h := newTestAuthHandler()

	req := httptest.NewRequest(http.MethodPost, "/signup", strings.NewReader(`{"email":"not-an-email","password":"test123"}`))
	rec := httptest.NewRecorder()

	h.Signup(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}
