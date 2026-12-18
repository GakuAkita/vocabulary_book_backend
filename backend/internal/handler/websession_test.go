package handler

// Tests for web clients (X-Client: web), which get the session token in an
// HttpOnly cookie instead of the JSON body. The fakes come from auth_test.go.

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// sessionCookieFrom returns the session cookie the response sets, or nil if none.
func sessionCookieFrom(rec *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookie {
			return c
		}
	}
	return nil
}

// webRequest builds a request as the Flutter web app would send it:
// with X-Client: web and, if token isn't "", the session cookie.
func webRequest(method, path, body, token string) *http.Request {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("X-Client", "web")
	if token != "" {
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	}
	return req
}

// newSessionsWith returns a fake session repo holding one valid session for user-1.
func newSessionsWith(token string) *fakeSessionRepo {
	sessions := newFakeSessionRepo()
	sessions.sessions[hashToken(token)] = fakeSession{userID: "user-1", expiresAt: time.Now().Add(time.Hour)}
	return sessions
}

// ============================================================================
// SignIn
// ============================================================================

func TestSignIn_Web_SetsCookie(t *testing.T) {
	sessions := newFakeSessionRepo()
	h := newTestAuthHandlerWithRepos(&fakeUserRepo{user: newTestUser(t)}, sessions)

	req := webRequest(http.MethodPost, "/signin", `{"email":"alice@example.com","password":"`+testPassword+`"}`, "")
	rec := httptest.NewRecorder()
	h.SignIn(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}

	c := sessionCookieFrom(rec)
	if c == nil {
		t.Fatal("no session cookie set")
	}
	if c.Value == "" {
		t.Error("cookie value is empty")
	}
	if !c.HttpOnly {
		t.Error("cookie is not HttpOnly: JavaScript could read the token")
	}
	if !c.Secure {
		t.Error("cookie is not Secure")
	}
	if c.SameSite != http.SameSiteNoneMode { // the production web app is on another site
		t.Errorf("SameSite = %v, want None", c.SameSite)
	}
	if c.Path != "/" {
		t.Errorf("Path = %q, want %q", c.Path, "/")
	}
	if c.MaxAge != int(sessionDuration.Seconds()) {
		t.Errorf("MaxAge = %d, want %d", c.MaxAge, int(sessionDuration.Seconds()))
	}

	// The token must not be in the body, where JavaScript could read it.
	var body map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if _, ok := body["token"]; ok {
		t.Errorf("response body contains a token: %v", body)
	}
	if body["user_id"] != "user-1" {
		t.Errorf("user_id = %v, want %q", body["user_id"], "user-1")
	}

	// The cookie holds a real session token: its hash is stored for the user.
	s, ok := sessions.sessions[hashToken(c.Value)]
	if !ok {
		t.Fatal("no session stored for the cookie's token")
	}
	if s.userID != "user-1" {
		t.Errorf("session user_id = %q, want %q", s.userID, "user-1")
	}
}

func TestSignIn_Mobile_NoCookie(t *testing.T) {
	h := newTestAuthHandlerWithRepos(&fakeUserRepo{user: newTestUser(t)}, newFakeSessionRepo())

	rec := doSignIn(h, `{"email":"alice@example.com","password":"`+testPassword+`"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if c := sessionCookieFrom(rec); c != nil {
		t.Errorf("mobile client got a cookie: %v", c)
	}
	var got signInResponse
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.Token == "" {
		t.Error("mobile client got no token in the body")
	}
}

// With COOKIE_INSECURE=true (local dev over HTTP), the cookie is not Secure.
func TestSignIn_Web_InsecureCookieForDev(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := NewAuthHandler(logger, &fakeUserRepo{user: newTestUser(t)}, newFakeSessionRepo(), false, nil)

	req := webRequest(http.MethodPost, "/signin", `{"email":"alice@example.com","password":"`+testPassword+`"}`, "")
	rec := httptest.NewRecorder()
	h.SignIn(rec, req)

	c := sessionCookieFrom(rec)
	if c == nil {
		t.Fatal("no session cookie set")
	}
	if c.Secure {
		t.Error("cookie is Secure, want not Secure when cookieSecure is false")
	}
	if c.SameSite != http.SameSiteLaxMode {
		t.Errorf("SameSite = %v, want Lax over plain HTTP", c.SameSite)
	}
	if !c.HttpOnly {
		t.Error("cookie must stay HttpOnly even in dev")
	}
}

// ============================================================================
// Me
// ============================================================================

func TestMe_Cookie(t *testing.T) {
	tests := []struct {
		name       string
		xClient    string // "" = header not sent
		cookie     string // "" = no cookie
		bearer     string // "" = no Authorization header
		wantStatus int
		wantCookie bool // a refreshed cookie in the response
	}{
		{"web with cookie", "web", "good-token", "", http.StatusOK, true},
		// CSRF protection: another site can make the browser send the cookie,
		// but it can't add X-Client.
		{"cookie without X-Client", "", "good-token", "", http.StatusUnauthorized, false},
		{"cookie with other X-Client", "mobile", "good-token", "", http.StatusUnauthorized, false},
		{"web with unknown cookie", "web", "made-up-token", "", http.StatusUnauthorized, false},
		{"web without cookie", "web", "", "", http.StatusUnauthorized, false},
		{"mobile with Bearer", "", "", "good-token", http.StatusOK, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sessions := newSessionsWith("good-token")
			h := newTestAuthHandlerWithRepos(&fakeUserRepo{user: newTestUser(t)}, sessions)

			req := httptest.NewRequest(http.MethodGet, "/me", nil)
			if tt.xClient != "" {
				req.Header.Set("X-Client", tt.xClient)
			}
			if tt.cookie != "" {
				req.AddCookie(&http.Cookie{Name: sessionCookie, Value: tt.cookie})
			}
			if tt.bearer != "" {
				req.Header.Set("Authorization", "Bearer "+tt.bearer)
			}
			rec := httptest.NewRecorder()
			h.Me(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			c := sessionCookieFrom(rec)
			if tt.wantCookie {
				// Sliding expiry: the cookie gets a fresh MaxAge, like the session row.
				if c == nil {
					t.Fatal("no refreshed cookie in the response")
				}
				if c.Value != tt.cookie || c.MaxAge != int(sessionDuration.Seconds()) {
					t.Errorf("refreshed cookie = %q MaxAge %d, want %q MaxAge %d",
						c.Value, c.MaxAge, tt.cookie, int(sessionDuration.Seconds()))
				}
			} else if c != nil {
				t.Errorf("unexpected cookie in the response: %v", c)
			}
		})
	}
}

// ============================================================================
// SignOut
// ============================================================================

func TestSignOut_Web_ClearsCookie(t *testing.T) {
	sessions := newSessionsWith("good-token")
	h := newTestAuthHandlerWithRepos(&fakeUserRepo{user: newTestUser(t)}, sessions)

	req := webRequest(http.MethodPost, "/signout", "", "good-token")
	rec := httptest.NewRecorder()
	h.SignOut(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
	if _, ok := sessions.sessions[hashToken("good-token")]; ok {
		t.Error("session still exists after sign-out")
	}
	c := sessionCookieFrom(rec)
	if c == nil {
		t.Fatal("no cookie in the response: the browser keeps the old one")
	}
	// MaxAge < 0 means "delete now" (sent as Max-Age=0).
	if c.MaxAge >= 0 || c.Value != "" {
		t.Errorf("cookie = %q MaxAge %d, want empty value and MaxAge < 0", c.Value, c.MaxAge)
	}
}

func TestSignOut_Mobile_NoCookie(t *testing.T) {
	h := newTestAuthHandlerWithRepos(&fakeUserRepo{user: newTestUser(t)}, newSessionsWith("good-token"))

	rec := doSignOut(h, "Bearer good-token")

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
	if c := sessionCookieFrom(rec); c != nil {
		t.Errorf("mobile client got a cookie: %v", c)
	}
}

// Without X-Client, a cross-site request can't sign the user out.
func TestSignOut_CookieWithoutXClient(t *testing.T) {
	sessions := newSessionsWith("good-token")
	h := newTestAuthHandlerWithRepos(&fakeUserRepo{user: newTestUser(t)}, sessions)

	req := httptest.NewRequest(http.MethodPost, "/signout", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "good-token"})
	rec := httptest.NewRecorder()
	h.SignOut(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if _, ok := sessions.sessions[hashToken("good-token")]; !ok {
		t.Error("session was deleted by a request without X-Client")
	}
}

// ============================================================================
// RequireAuth
// ============================================================================

func TestRequireAuth_Cookie(t *testing.T) {
	tests := []struct {
		name       string
		xClient    string
		wantStatus int
		wantNext   bool
	}{
		{"web with cookie", "web", http.StatusOK, true},
		{"cookie without X-Client", "", http.StatusUnauthorized, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logger := slog.New(slog.NewTextHandler(io.Discard, nil))
			sessions := newSessionsWith("good-token")

			var gotUserID string
			nextCalled := false
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				nextCalled = true
				gotUserID = userIDFrom(r.Context())
			})
			h := RequireAuth(logger, sessions, true)(next)

			req := httptest.NewRequest(http.MethodGet, "/api/v1/note/", nil)
			if tt.xClient != "" {
				req.Header.Set("X-Client", tt.xClient)
			}
			req.AddCookie(&http.Cookie{Name: sessionCookie, Value: "good-token"})
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if nextCalled != tt.wantNext {
				t.Fatalf("next handler called = %v, want %v", nextCalled, tt.wantNext)
			}
			if !tt.wantNext {
				return
			}
			if gotUserID != "user-1" {
				t.Errorf("user ID = %q, want %q", gotUserID, "user-1")
			}
			// Sliding expiry: the cookie is re-sent with a fresh MaxAge.
			c := sessionCookieFrom(rec)
			if c == nil || c.MaxAge != int(sessionDuration.Seconds()) {
				t.Errorf("refreshed cookie = %v, want MaxAge %d", c, int(sessionDuration.Seconds()))
			}
		})
	}
}
