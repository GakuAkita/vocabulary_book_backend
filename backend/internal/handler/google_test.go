package handler

// Tests for SignInGoogle. Real Google tokens can't be made in tests, so a fake
// GoogleVerifier decides what a token "means". The repo fakes come from auth_test.go.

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

	"vocabbackend/internal/model"
)

// fakeGoogleVerifier returns id (or err) for any token, and records the token it got.
type fakeGoogleVerifier struct {
	id       GoogleIdentity
	err      error
	gotToken string
}

func (f *fakeGoogleVerifier) Verify(ctx context.Context, token string) (GoogleIdentity, error) {
	f.gotToken = token
	return f.id, f.err
}

// aliceGoogle is a verified Google account for alice@example.com.
var aliceGoogle = GoogleIdentity{Sub: "google-sub-alice", Email: "alice@example.com", EmailVerified: true}

func newTestGoogleHandler(users *fakeUserRepo, sessions *fakeSessionRepo, google GoogleVerifier) *AuthHandler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewAuthHandler(logger, users, sessions, true, google)
}

func doSignInGoogle(h *AuthHandler, body string, web bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/signin/google", strings.NewReader(body))
	if web {
		req.Header.Set("X-Client", "web")
	}
	rec := httptest.NewRecorder()
	h.SignInGoogle(rec, req)
	return rec
}

const googleBody = `{"id_token":"fake-id-token"}`

// decodeSignIn returns the mobile sign-in response and checks a session exists for its token.
func decodeSignIn(t *testing.T, rec *httptest.ResponseRecorder, sessions *fakeSessionRepo) signInResponse {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	var got signInResponse
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.Token == "" {
		t.Fatal("token is empty")
	}
	s, ok := sessions.sessions[hashToken(got.Token)]
	if !ok {
		t.Fatal("no session stored for the token")
	}
	if s.userID != got.UserID {
		t.Errorf("session user_id = %q, want %q", s.userID, got.UserID)
	}
	return got
}

func TestSignInGoogle_NewUser(t *testing.T) {
	users := &fakeUserRepo{}
	sessions := newFakeSessionRepo()
	google := &fakeGoogleVerifier{id: aliceGoogle}
	h := newTestGoogleHandler(users, sessions, google)

	rec := doSignInGoogle(h, googleBody, false)

	got := decodeSignIn(t, rec, sessions)
	if google.gotToken != "fake-id-token" {
		t.Errorf("verifier got token %q, want %q", google.gotToken, "fake-id-token")
	}
	if users.createGoogleCalls != 1 {
		t.Fatalf("CreateGoogleUser called %d times, want 1", users.createGoogleCalls)
	}
	if got.UserID != "google-user-1" {
		t.Errorf("user_id = %q, want %q", got.UserID, "google-user-1")
	}
	if users.googleSub != aliceGoogle.Sub {
		t.Errorf("stored google_sub = %q, want %q", users.googleSub, aliceGoogle.Sub)
	}
}

func TestSignInGoogle_ReturningUser(t *testing.T) {
	users := &fakeUserRepo{user: &model.User{ID: "user-1", Email: "alice@example.com"}, googleSub: aliceGoogle.Sub}
	sessions := newFakeSessionRepo()
	h := newTestGoogleHandler(users, sessions, &fakeGoogleVerifier{id: aliceGoogle})

	got := decodeSignIn(t, doSignInGoogle(h, googleBody, false), sessions)

	if got.UserID != "user-1" {
		t.Errorf("user_id = %q, want %q", got.UserID, "user-1")
	}
	if users.createGoogleCalls != 0 || users.linkCalls != 0 {
		t.Errorf("create/link called (%d/%d), want neither for a known Google account",
			users.createGoogleCalls, users.linkCalls)
	}
}

// Found by sub, not email: the Google account's email may have changed since.
func TestSignInGoogle_EmailChangedAtGoogle(t *testing.T) {
	users := &fakeUserRepo{user: &model.User{ID: "user-1", Email: "alice@example.com"}, googleSub: aliceGoogle.Sub}
	sessions := newFakeSessionRepo()
	changed := aliceGoogle
	changed.Email = "alice.new@example.com"
	h := newTestGoogleHandler(users, sessions, &fakeGoogleVerifier{id: changed})

	got := decodeSignIn(t, doSignInGoogle(h, googleBody, false), sessions)

	if got.UserID != "user-1" {
		t.Errorf("user_id = %q, want %q", got.UserID, "user-1")
	}
	if users.createGoogleCalls != 0 {
		t.Error("a second account was created for the same Google account")
	}
}

// A password account with the same verified email gets the Google account linked.
func TestSignInGoogle_LinksExistingPasswordAccount(t *testing.T) {
	users := &fakeUserRepo{user: newTestUser(t)} // alice@example.com, has a password, no Google
	sessions := newFakeSessionRepo()
	upper := aliceGoogle
	upper.Email = "Alice@Example.com" // normalized like the rest of auth
	h := newTestGoogleHandler(users, sessions, &fakeGoogleVerifier{id: upper})

	got := decodeSignIn(t, doSignInGoogle(h, googleBody, false), sessions)

	if got.UserID != "user-1" {
		t.Errorf("user_id = %q, want the existing user %q", got.UserID, "user-1")
	}
	if users.linkCalls != 1 || users.googleSub != aliceGoogle.Sub {
		t.Errorf("link calls = %d, google_sub = %q; want 1 and %q", users.linkCalls, users.googleSub, aliceGoogle.Sub)
	}
	if users.createGoogleCalls != 0 {
		t.Error("a new user was created instead of linking")
	}
}

// The email's account is already linked to a different Google account: refuse.
func TestSignInGoogle_EmailLinkedToOtherGoogleAccount(t *testing.T) {
	users := &fakeUserRepo{user: newTestUser(t), googleSub: "google-sub-someone-else"}
	sessions := newFakeSessionRepo()
	h := newTestGoogleHandler(users, sessions, &fakeGoogleVerifier{id: aliceGoogle})

	rec := doSignInGoogle(h, googleBody, false)

	if rec.Code != http.StatusConflict {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusConflict)
	}
	if users.googleSub != "google-sub-someone-else" {
		t.Errorf("existing link was replaced with %q", users.googleSub)
	}
	if len(sessions.sessions) != 0 {
		t.Errorf("%d sessions created, want 0", len(sessions.sessions))
	}
}

func TestSignInGoogle_Rejected(t *testing.T) {
	unverified := aliceGoogle
	unverified.EmailVerified = false
	noEmail := aliceGoogle
	noEmail.Email = ""

	tests := []struct {
		name       string
		body       string
		verifier   *fakeGoogleVerifier
		wantStatus int
	}{
		{"bad json", `{bad json`, &fakeGoogleVerifier{id: aliceGoogle}, http.StatusBadRequest},
		{"missing id_token", `{}`, &fakeGoogleVerifier{id: aliceGoogle}, http.StatusBadRequest},
		{"invalid token", googleBody, &fakeGoogleVerifier{err: errInvalidGoogleToken}, http.StatusUnauthorized},
		// Linking by an unverified email would let anyone take over an account.
		{"email not verified", googleBody, &fakeGoogleVerifier{id: unverified}, http.StatusUnauthorized},
		{"no email", googleBody, &fakeGoogleVerifier{id: noEmail}, http.StatusUnauthorized},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			users := &fakeUserRepo{user: newTestUser(t)}
			sessions := newFakeSessionRepo()
			h := newTestGoogleHandler(users, sessions, tt.verifier)

			rec := doSignInGoogle(h, tt.body, false)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if len(sessions.sessions) != 0 {
				t.Errorf("%d sessions created, want 0", len(sessions.sessions))
			}
			if users.linkCalls != 0 || users.createGoogleCalls != 0 {
				t.Error("user was linked or created for a rejected sign-in")
			}
		})
	}
}

func TestSignInGoogle_RepoError(t *testing.T) {
	users := &fakeUserRepo{createErr: errors.New("connection refused")}
	h := newTestGoogleHandler(users, newFakeSessionRepo(), &fakeGoogleVerifier{id: aliceGoogle})

	rec := doSignInGoogle(h, googleBody, false)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if strings.Contains(rec.Body.String(), "connection refused") {
		t.Errorf("response leaks internal error: %q", rec.Body.String())
	}
}

// Web clients get the cookie, exactly like email sign-in (shared startSession).
func TestSignInGoogle_Web_SetsCookie(t *testing.T) {
	sessions := newFakeSessionRepo()
	h := newTestGoogleHandler(&fakeUserRepo{}, sessions, &fakeGoogleVerifier{id: aliceGoogle})

	rec := doSignInGoogle(h, googleBody, true)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	c := sessionCookieFrom(rec)
	if c == nil || !c.HttpOnly {
		t.Fatalf("session cookie = %v, want an HttpOnly cookie", c)
	}
	if _, ok := sessions.sessions[hashToken(c.Value)]; !ok {
		t.Error("no session stored for the cookie's token")
	}
	if strings.Contains(rec.Body.String(), `"token"`) {
		t.Errorf("web response body contains a token: %s", rec.Body.String())
	}
}
