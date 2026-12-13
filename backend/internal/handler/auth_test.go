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
	"time"

	"golang.org/x/crypto/bcrypt"

	"vocabbackend/internal/model"
	"vocabbackend/internal/repository"
)

// newTestAuthHandler returns a handler whose logger discards output.
// The repo is nil: these tests fail validation before reaching the database.
func newTestAuthHandler() *AuthHandler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewAuthHandler(logger, nil, nil, true, nil)
}

// fakeUserRepo is an in-memory UserRepository for tests.
// It records what Create received, and returns createErr if it is set.
// If user is set, GetUserByEmail and GetUserByUserID return it when the email / ID match.
type fakeUserRepo struct {
	createErr         error
	gotEmail          string
	gotHashedPassword string
	createCalls       int
	user              *model.User

	// Google sign-in: googleSub is the Google account linked to user ("" = not linked).
	googleSub         string
	createGoogleCalls int
	linkCalls         int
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
	if f.user != nil && f.user.Email == email {
		return *f.user, nil
	}
	return model.User{}, repository.ErrNotFound
}

func (f *fakeUserRepo) GetUserByUserID(ctx context.Context, id string) (model.User, error) {
	if f.user != nil && f.user.ID == id {
		return *f.user, nil
	}
	return model.User{}, repository.ErrNotFound
}

func (f *fakeUserRepo) Delete(ctx context.Context, id string) error {
	return nil
}

func (f *fakeUserRepo) GetUserByGoogleSub(ctx context.Context, sub string) (model.User, error) {
	if f.user != nil && f.googleSub != "" && f.googleSub == sub {
		return *f.user, nil
	}
	return model.User{}, repository.ErrNotFound
}

// CreateGoogleUser behaves like the SQL: the email must not be taken.
// The new user becomes f.user, so later lookups find it.
func (f *fakeUserRepo) CreateGoogleUser(ctx context.Context, email, sub string) (model.User, error) {
	f.createGoogleCalls++
	if f.createErr != nil {
		return model.User{}, f.createErr
	}
	if f.user != nil && f.user.Email == email {
		return model.User{}, repository.ErrEmailTaken
	}
	f.user = &model.User{ID: "google-user-1", Email: email}
	f.googleSub = sub
	return *f.user, nil
}

// LinkGoogle behaves like the SQL: only a user without a linked Google account can be linked.
func (f *fakeUserRepo) LinkGoogle(ctx context.Context, userID, sub string) error {
	f.linkCalls++
	if f.user == nil || f.user.ID != userID || f.googleSub != "" {
		return repository.ErrNotFound
	}
	f.googleSub = sub
	return nil
}

// newTestAuthHandlerWithRepo returns a handler backed by the given fake repo.
func newTestAuthHandlerWithRepo(repo *fakeUserRepo) *AuthHandler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewAuthHandler(logger, repo, nil, true, nil)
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

// ============================================================================
// SignIn and Me
// ============================================================================

// fakeSession is one row of the fake sessions table.
type fakeSession struct {
	userID    string
	expiresAt time.Time
}

// fakeSessionRepo is an in-memory SessionRepository, keyed by token hash.
// It returns err from every method if err is set.
type fakeSessionRepo struct {
	sessions map[string]fakeSession
	err      error
}

func newFakeSessionRepo() *fakeSessionRepo {
	return &fakeSessionRepo{sessions: map[string]fakeSession{}}
}

func (f *fakeSessionRepo) Create(ctx context.Context, tokenHash, userID string, expiresAt time.Time) error {
	if f.err != nil {
		return f.err
	}
	f.sessions[tokenHash] = fakeSession{userID: userID, expiresAt: expiresAt}
	return nil
}

// Refresh behaves like the SQL: only a session that exists and hasn't expired is extended.
func (f *fakeSessionRepo) Refresh(ctx context.Context, tokenHash string, expiresAt time.Time) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	s, ok := f.sessions[tokenHash]
	if !ok || !s.expiresAt.After(time.Now()) {
		return "", repository.ErrNotFound
	}
	s.expiresAt = expiresAt
	f.sessions[tokenHash] = s
	return s.userID, nil
}

// Delete behaves like the SQL: deleting a missing token is not an error.
func (f *fakeSessionRepo) Delete(ctx context.Context, tokenHash string) error {
	if f.err != nil {
		return f.err
	}
	delete(f.sessions, tokenHash)
	return nil
}

const testPassword = "correct-horse"

// newTestUser returns a user whose password is testPassword.
// MinCost keeps bcrypt fast in tests.
func newTestUser(t *testing.T) *model.User {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(testPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	return &model.User{ID: "user-1", Email: "alice@example.com", HashedPassword: string(hash)}
}

func newTestAuthHandlerWithRepos(users *fakeUserRepo, sessions *fakeSessionRepo) *AuthHandler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewAuthHandler(logger, users, sessions, true, nil)
}

func doSignIn(h *AuthHandler, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/signin", strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.SignIn(rec, req)
	return rec
}

// doMe calls Me with the given Authorization header ("" = no header).
func doMe(h *AuthHandler, authorization string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/me", nil)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	rec := httptest.NewRecorder()
	h.Me(rec, req)
	return rec
}

func TestSignIn_Success(t *testing.T) {
	sessions := newFakeSessionRepo()
	h := newTestAuthHandlerWithRepos(&fakeUserRepo{user: newTestUser(t)}, sessions)

	// Mixed case + spaces: normalized the same way as Signup.
	rec := doSignIn(h, `{"email":" Alice@Example.com ","password":"`+testPassword+`"}`)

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
	if got.UserID != "user-1" {
		t.Errorf("user_id = %q, want %q", got.UserID, "user-1")
	}

	// Only the hash of the token is stored, linked to the user, valid for sessionDuration.
	if _, ok := sessions.sessions[got.Token]; ok {
		t.Error("raw token was stored; only its hash should be")
	}
	s, ok := sessions.sessions[hashToken(got.Token)]
	if !ok {
		t.Fatal("no session stored for the token's hash")
	}
	if s.userID != "user-1" {
		t.Errorf("session user_id = %q, want %q", s.userID, "user-1")
	}
	if d := time.Until(s.expiresAt); d < sessionDuration-time.Minute || d > sessionDuration {
		t.Errorf("session expires in %v, want about %v", d, sessionDuration)
	}
}

func TestSignIn_InvalidCredentials(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"unknown email", `{"email":"nobody@example.com","password":"` + testPassword + `"}`},
		{"wrong password", `{"email":"alice@example.com","password":"wrong-password"}`},
	}

	var bodies []string
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sessions := newFakeSessionRepo()
			h := newTestAuthHandlerWithRepos(&fakeUserRepo{user: newTestUser(t)}, sessions)

			rec := doSignIn(h, tt.body)

			if rec.Code != http.StatusUnauthorized {
				t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
			}
			if len(sessions.sessions) != 0 {
				t.Errorf("%d sessions created, want 0", len(sessions.sessions))
			}
			bodies = append(bodies, rec.Body.String())
		})
	}

	// Same message for both, so attackers can't tell which emails exist.
	if len(bodies) == 2 && bodies[0] != bodies[1] {
		t.Errorf("responses differ: %q vs %q", bodies[0], bodies[1])
	}
}

func TestSignIn_InvalidBody(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"bad json", `{bad json`},
		{"missing email", `{"password":"` + testPassword + `"}`},
		{"missing password", `{"email":"alice@example.com"}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newTestAuthHandlerWithRepos(&fakeUserRepo{user: newTestUser(t)}, newFakeSessionRepo())

			rec := doSignIn(h, tt.body)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
			}
		})
	}
}

func TestSignIn_SessionRepoError(t *testing.T) {
	sessions := &fakeSessionRepo{err: errors.New("connection refused")}
	h := newTestAuthHandlerWithRepos(&fakeUserRepo{user: newTestUser(t)}, sessions)

	rec := doSignIn(h, `{"email":"alice@example.com","password":"`+testPassword+`"}`)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if strings.Contains(rec.Body.String(), "connection refused") {
		t.Errorf("response leaks internal error: %q", rec.Body.String())
	}
}

func TestMe_Success(t *testing.T) {
	user := newTestUser(t)
	sessions := newFakeSessionRepo()
	// A session that expires soon, so we can see it being extended.
	sessions.sessions[hashToken("good-token")] = fakeSession{userID: user.ID, expiresAt: time.Now().Add(time.Hour)}
	h := newTestAuthHandlerWithRepos(&fakeUserRepo{user: user}, sessions)

	rec := doMe(h, "Bearer good-token")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want %q", ct, "application/json")
	}
	if strings.Contains(rec.Body.String(), user.HashedPassword) {
		t.Error("response body contains the password hash")
	}
	var got model.User
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.ID != user.ID || got.Email != user.Email {
		t.Errorf("response user = %+v, want ID %q and email %q", got, user.ID, user.Email)
	}

	// Sliding expiry: the session now lasts sessionDuration from now.
	s := sessions.sessions[hashToken("good-token")]
	if d := time.Until(s.expiresAt); d < sessionDuration-time.Minute {
		t.Errorf("session expires in %v, want about %v", d, sessionDuration)
	}
}

func TestMe_BadAuthorizationHeader(t *testing.T) {
	tests := []struct {
		name   string
		header string
	}{
		{"no header", ""},
		{"no Bearer prefix", "good-token"},
		{"other scheme", "Basic good-token"},
		{"empty token", "Bearer "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			user := newTestUser(t)
			sessions := newFakeSessionRepo()
			sessions.sessions[hashToken("good-token")] = fakeSession{userID: user.ID, expiresAt: time.Now().Add(time.Hour)}
			h := newTestAuthHandlerWithRepos(&fakeUserRepo{user: user}, sessions)

			rec := doMe(h, tt.header)

			if rec.Code != http.StatusUnauthorized {
				t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
			}
		})
	}
}

func TestMe_UnknownToken(t *testing.T) {
	h := newTestAuthHandlerWithRepos(&fakeUserRepo{user: newTestUser(t)}, newFakeSessionRepo())

	rec := doMe(h, "Bearer made-up-token")

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestMe_ExpiredToken(t *testing.T) {
	user := newTestUser(t)
	sessions := newFakeSessionRepo()
	expired := time.Now().Add(-time.Minute)
	sessions.sessions[hashToken("old-token")] = fakeSession{userID: user.ID, expiresAt: expired}
	h := newTestAuthHandlerWithRepos(&fakeUserRepo{user: user}, sessions)

	rec := doMe(h, "Bearer old-token")

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	// An expired session must not be brought back to life.
	if got := sessions.sessions[hashToken("old-token")].expiresAt; !got.Equal(expired) {
		t.Errorf("expired session was extended to %v", got)
	}
}

func TestMe_SessionRepoError(t *testing.T) {
	sessions := &fakeSessionRepo{err: errors.New("connection refused")}
	h := newTestAuthHandlerWithRepos(&fakeUserRepo{user: newTestUser(t)}, sessions)

	rec := doMe(h, "Bearer good-token")

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if strings.Contains(rec.Body.String(), "connection refused") {
		t.Errorf("response leaks internal error: %q", rec.Body.String())
	}
}

// doSignOut calls SignOut with the given Authorization header ("" = no header).
func doSignOut(h *AuthHandler, authorization string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/signout", nil)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	rec := httptest.NewRecorder()
	h.SignOut(rec, req)
	return rec
}

func TestSignOut_Success(t *testing.T) {
	user := newTestUser(t)
	sessions := newFakeSessionRepo()
	sessions.sessions[hashToken("good-token")] = fakeSession{userID: user.ID, expiresAt: time.Now().Add(time.Hour)}
	// Same user on another device: must stay signed in.
	sessions.sessions[hashToken("other-device")] = fakeSession{userID: user.ID, expiresAt: time.Now().Add(time.Hour)}
	h := newTestAuthHandlerWithRepos(&fakeUserRepo{user: user}, sessions)

	rec := doSignOut(h, "Bearer good-token")

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusNoContent, rec.Body.String())
	}
	if _, ok := sessions.sessions[hashToken("good-token")]; ok {
		t.Error("session still exists after sign-out")
	}
	if _, ok := sessions.sessions[hashToken("other-device")]; !ok {
		t.Error("other device's session was deleted")
	}

	// The token no longer works.
	if rec := doMe(h, "Bearer good-token"); rec.Code != http.StatusUnauthorized {
		t.Errorf("Me after sign-out: status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}

	// Retrying (e.g. the first response was lost) still succeeds.
	if rec := doSignOut(h, "Bearer good-token"); rec.Code != http.StatusNoContent {
		t.Errorf("second sign-out: status = %d, want %d", rec.Code, http.StatusNoContent)
	}
}

// An unknown or expired token is already signed out, so it counts as success.
func TestSignOut_UnknownOrExpiredToken(t *testing.T) {
	tests := []struct {
		name  string
		token string
	}{
		{"unknown token", "made-up-token"},
		{"expired token", "old-token"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sessions := newFakeSessionRepo()
			sessions.sessions[hashToken("old-token")] = fakeSession{userID: "user-1", expiresAt: time.Now().Add(-time.Minute)}
			h := newTestAuthHandlerWithRepos(&fakeUserRepo{user: newTestUser(t)}, sessions)

			rec := doSignOut(h, "Bearer "+tt.token)

			if rec.Code != http.StatusNoContent {
				t.Errorf("status = %d, want %d", rec.Code, http.StatusNoContent)
			}
			if _, ok := sessions.sessions[hashToken(tt.token)]; ok {
				t.Error("session still exists after sign-out")
			}
		})
	}
}

func TestSignOut_BadAuthorizationHeader(t *testing.T) {
	tests := []struct {
		name   string
		header string
	}{
		{"no header", ""},
		{"no Bearer prefix", "good-token"},
		{"other scheme", "Basic good-token"},
		{"empty token", "Bearer "},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sessions := newFakeSessionRepo()
			sessions.sessions[hashToken("good-token")] = fakeSession{userID: "user-1", expiresAt: time.Now().Add(time.Hour)}
			h := newTestAuthHandlerWithRepos(&fakeUserRepo{user: newTestUser(t)}, sessions)

			rec := doSignOut(h, tt.header)

			if rec.Code != http.StatusUnauthorized {
				t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
			}
			if _, ok := sessions.sessions[hashToken("good-token")]; !ok {
				t.Error("session was deleted by a malformed request")
			}
		})
	}
}

func TestSignOut_SessionRepoError(t *testing.T) {
	sessions := &fakeSessionRepo{err: errors.New("connection refused")}
	h := newTestAuthHandlerWithRepos(&fakeUserRepo{user: newTestUser(t)}, sessions)

	rec := doSignOut(h, "Bearer good-token")

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if strings.Contains(rec.Body.String(), "connection refused") {
		t.Errorf("response leaks internal error: %q", rec.Body.String())
	}
}
