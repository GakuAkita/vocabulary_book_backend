package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"vocabbackend/internal/model"
	"vocabbackend/internal/repository"
)

// newTestAuthHandler returns a handler whose logger discards output.
// The repo is nil: these tests fail validation before reaching the database.
func newTestAuthHandler() *AuthHandler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewAuthHandler(logger, nil, nil)
}

// fakeUserRepo is an in-memory UserRepository for tests.
// It records what Create received, and returns createErr if it is set.
type fakeUserRepo struct {
	createErr         error
	gotEmail          string
	gotHashedPassword string
	createCalls       int
}

func (f *fakeUserRepo) Create(ctx context.Context, email, hashedPassword string) (model.User, error) {
	f.createCalls++
	f.gotEmail = email
	f.gotHashedPassword = hashedPassword
	if f.createErr != nil {
		return model.User{}, f.createErr
	}
	return model.User{ID: "user-1", Email: email, HashedPassword: hashedPassword}, nil
}

func (f *fakeUserRepo) GetUserByEmail(ctx context.Context, email string) (model.User, error) {
	return model.User{}, repository.ErrNotFound
}

func (f *fakeUserRepo) GetUserByUserID(ctx context.Context, id string) (model.User, error) {
	return model.User{}, repository.ErrNotFound
}

func (f *fakeUserRepo) Delete(ctx context.Context, id string) error {
	return nil
}

// newTestAuthHandlerWithRepo returns a handler backed by the given fake repo.
func newTestAuthHandlerWithRepo(repo *fakeUserRepo) *AuthHandler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewAuthHandler(logger, repo, nil)
}

// doSignup sends body to Signup and returns the recorded response.
func doSignup(h *AuthHandler, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/signup", strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.Signup(rec, req)
	return rec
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

func TestSignup_PasswordLength(t *testing.T) {
	tests := []struct {
		name     string
		password string
		want     int
	}{
		{"too short (7)", strings.Repeat("a", 7), http.StatusBadRequest},
		{"minimum (8)", strings.Repeat("a", 8), http.StatusCreated},
		{"maximum (72)", strings.Repeat("a", 72), http.StatusCreated},
		{"too long (73)", strings.Repeat("a", 73), http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeUserRepo{}
			h := newTestAuthHandlerWithRepo(repo)

			rec := doSignup(h, `{"email":"a@example.com","password":"`+tt.password+`"}`)

			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d", rec.Code, tt.want)
			}
			// A rejected password must never reach the database.
			if tt.want == http.StatusBadRequest && repo.createCalls != 0 {
				t.Errorf("Create called %d times, want 0", repo.createCalls)
			}
		})
	}
}

func TestSignup_Success(t *testing.T) {
	repo := &fakeUserRepo{}
	h := newTestAuthHandlerWithRepo(repo)
	const password = "correct-horse"

	rec := doSignup(h, `{"email":"  Alice@Example.COM ","password":"`+password+`"}`)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusCreated, rec.Body.String())
	}

	// Email is trimmed and lowercased before storing.
	if repo.gotEmail != "alice@example.com" {
		t.Errorf("stored email = %q, want %q", repo.gotEmail, "alice@example.com")
	}

	// The stored value is a bcrypt hash of the password, not the password itself.
	if repo.gotHashedPassword == password {
		t.Fatal("password was stored in plain text")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(repo.gotHashedPassword), []byte(password)); err != nil {
		t.Errorf("stored hash does not match password: %v", err)
	}

	// The response is JSON and never contains the hash.
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want %q", ct, "application/json")
	}
	if strings.Contains(rec.Body.String(), repo.gotHashedPassword) {
		t.Error("response body contains the password hash")
	}
	var got model.User
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.ID != "user-1" || got.Email != "alice@example.com" {
		t.Errorf("response user = %+v, want ID %q and email %q", got, "user-1", "alice@example.com")
	}
}

func TestSignup_EmailTaken(t *testing.T) {
	repo := &fakeUserRepo{createErr: repository.ErrEmailTaken}
	h := newTestAuthHandlerWithRepo(repo)

	rec := doSignup(h, `{"email":"a@example.com","password":"password123"}`)

	if rec.Code != http.StatusConflict {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusConflict)
	}
}

func TestSignup_RepositoryError(t *testing.T) {
	repo := &fakeUserRepo{createErr: errors.New("connection refused")}
	h := newTestAuthHandlerWithRepo(repo)

	rec := doSignup(h, `{"email":"a@example.com","password":"password123"}`)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	// Internal details must not leak to the client.
	if strings.Contains(rec.Body.String(), "connection refused") {
		t.Errorf("response leaks internal error: %q", rec.Body.String())
	}
}

func TestSignIn_EmailRateLimit(t *testing.T) {
	// The fake repo finds no user, so every allowed attempt gets 401.
	h := newTestAuthHandlerWithRepo(&fakeUserRepo{})

	// Mixed case on purpose: all of these count against the same email.
	emails := []string{"victim@example.com", "Victim@Example.com", " VICTIM@example.com "}
	for i := 0; i < signInEmailBurst; i++ {
		body := `{"email":"` + emails[i%len(emails)] + `","password":"guess123"}`
		req := httptest.NewRequest(http.MethodPost, "/signin", strings.NewReader(body))
		rec := httptest.NewRecorder()
		h.SignIn(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: status = %d, want %d", i+1, rec.Code, http.StatusUnauthorized)
		}
	}

	// One more attempt on the same email is blocked.
	req := httptest.NewRequest(http.MethodPost, "/signin", strings.NewReader(`{"email":"victim@example.com","password":"guess123"}`))
	rec := httptest.NewRecorder()
	h.SignIn(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusTooManyRequests)
	}

	// A different email is not affected.
	req = httptest.NewRequest(http.MethodPost, "/signin", strings.NewReader(`{"email":"other@example.com","password":"guess123"}`))
	rec = httptest.NewRecorder()
	h.SignIn(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("other email: status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}
