// Package handler provides HTTP request handlers for the application.
package handler

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"vocabbackend/internal/repository"
)

// Password length limits. bcrypt only accepts up to 72 bytes.
const (
	minPasswordLen = 8
	maxPasswordLen = 72
)

// sessionDuration is how long a new session stays valid.
const sessionDuration = 30 * 24 * time.Hour

// Sign-in attempts per email: 10 at once, then 1 more every 6 minutes (10 per hour).
// This stops password guessing on one account even when the attacker uses many IPs.
const (
	signInEmailEvery = 6 * time.Minute
	signInEmailBurst = 10
)

type AuthHandler struct {
	logger       *slog.Logger
	userRepo     repository.UserRepository
	sessionRepo  repository.SessionRepository
	emailLimiter *RateLimiter
	cookieSecure bool // false only in local dev over plain HTTP
}

func NewAuthHandler(logger *slog.Logger, userRepo repository.UserRepository, sessionRepo repository.SessionRepository, cookieSecure bool) *AuthHandler {
	return &AuthHandler{
		logger:       logger,
		userRepo:     userRepo,
		sessionRepo:  sessionRepo,
		emailLimiter: NewRateLimiter(signInEmailEvery, signInEmailBurst),
		cookieSecure: cookieSecure,
	}
}

type signupRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *AuthHandler) Signup(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// ------- Validate request -------
	var req signupRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		h.logger.Warn("signup: invalid body", "err", err)
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if req.Email == "" || req.Password == "" {
		h.logger.Warn("signup: validation failed", "reason", "missing email or password")
		http.Error(w, "Email and password are required", http.StatusBadRequest)
		return
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	if len(email) > 254 || !validEmail(email) {
		h.logger.Warn("signup: validation failed", "reason", "invalid email")
		http.Error(w, "Invalid email", http.StatusBadRequest)
		return
	}

	if len(req.Password) < minPasswordLen || len(req.Password) > maxPasswordLen {
		h.logger.Warn("signup: validation failed", "reason", "bad password length")
		http.Error(w, "Password must be 8-72 characters", http.StatusBadRequest)
		return
	}

	// ------- Hash password -------
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		h.logger.Error("signup: hash password", "err", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	// ------- Store data in Database -------
	// No SELECT first: the UNIQUE constraint on email rejects duplicates reliably.
	user, err := h.userRepo.Create(ctx, email, string(hash))
	if errors.Is(err, repository.ErrEmailTaken) {
		h.logger.Info("signup: email already registered")
		http.Error(w, "Email already registered", http.StatusConflict)
		return
	}
	if err != nil {
		h.logger.Error("signup: create user", "err", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	h.logger.Info("signup: user created", "user_id", user.ID)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(user); err != nil {
		h.logger.Error("signup: encode response", "err", err)
	}
}

type signInRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type signInResponse struct {
	Token  string `json:"token,omitempty"` // empty for web clients, which get a cookie
	UserID string `json:"user_id"`
}

const sessionCookie = "session"

func isWeb(r *http.Request) bool {
	return r.Header.Get("X-Client") == "web"
}

// setSessionCookie sends the session token as an HttpOnly cookie.
// secure should be true everywhere except local dev over plain HTTP,
// where browsers would otherwise drop the cookie.
func setSessionCookie(w http.ResponseWriter, token string, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   int(sessionDuration.Seconds()),
		HttpOnly: true,                 // JS can't read it
		Secure:   secure,               // HTTPS only (Funnel gives you HTTPS)
		SameSite: http.SameSiteLaxMode, // blocks most cross-site sends
	})
}

// clearSessionCookie tells the browser to delete the session cookie.
func clearSessionCookie(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// tokenFrom returns the session token from the Bearer header (mobile) or,
// for web clients, from the session cookie.
// The cookie only counts when X-Client: web is sent too: other sites can't add
// that header to cross-site requests, so this blocks CSRF.
func tokenFrom(r *http.Request) (string, bool) {
	if t, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok && t != "" {
		return t, true
	}
	if isWeb(r) {
		if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
			return c.Value, true
		}
	}
	return "", false
}

func (h *AuthHandler) SignIn(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// ------- Validate request -------
	var req signInRequest
	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		h.logger.Warn("signin: invalid body", "err", err)
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if req.Email == "" || req.Password == "" {
		h.logger.Warn("signin: validation failed", "reason", "missing email or password")
		http.Error(w, "Email and password are required", http.StatusBadRequest)
		return
	}

	// Same normalization as Signup, so "Alice@X.com" finds "alice@x.com".
	email := strings.ToLower(strings.TrimSpace(req.Email))

	// Checked after normalizing, so "A@x.com" and "a@x.com" share one limit.
	if !h.emailLimiter.allow(email) {
		h.logger.Warn("signin: rate limited", "email", email)
		http.Error(w, "Too many requests", http.StatusTooManyRequests)
		return
	}

	// ------- Check email and password -------
	// Unknown email and wrong password give the same 401, so attackers can't tell which.
	// The logs record the real reason; only we can read them.
	user, err := h.userRepo.GetUserByEmail(ctx, email)
	if errors.Is(err, repository.ErrNotFound) {
		h.logger.Info("signin: failed", "reason", "unknown email")
		http.Error(w, "Invalid email or password", http.StatusUnauthorized)
		return
	}
	if err != nil {
		h.logger.Error("signin: get user by email", "err", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	// Google-only users have an empty hash, so this fails for them too.
	err = bcrypt.CompareHashAndPassword([]byte(user.HashedPassword), []byte(req.Password))
	if err != nil {
		h.logger.Info("signin: failed", "reason", "wrong password", "user_id", user.ID)
		http.Error(w, "Invalid email or password", http.StatusUnauthorized)
		return
	}

	// ------- Create session -------
	token, tokenHash, err := newSessionToken()
	if err != nil {
		h.logger.Error("signin: generate session token", "err", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	expiresAt := time.Now().Add(sessionDuration)
	err = h.sessionRepo.Create(ctx, tokenHash, user.ID, expiresAt)
	if err != nil {
		h.logger.Error("signin: create session", "err", err, "user_id", user.ID)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	h.logger.Info("signin: success", "user_id", user.ID, "web", isWeb(r))

	if isWeb(r) {
		setSessionCookie(w, token, h.cookieSecure)
		writeJSON(w, h.logger, http.StatusOK, signInResponse{UserID: user.ID}) // no token in JSON for web clients, it's in the cookie
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(
		signInResponse{Token: token, UserID: user.ID}); err != nil {
		h.logger.Error("signin: encode response", "err", err)
	}
}

// Me returns the signed-in user and slides the session's expiry forward.
func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// ------- Read token -------
	token, ok := tokenFrom(r)
	if !ok {
		h.logger.Info("me: missing token")
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// ------- Check and extend session -------
	userID, err := h.sessionRepo.Refresh(ctx, hashToken(token), time.Now().Add(sessionDuration))
	if errors.Is(err, repository.ErrNotFound) {
		h.logger.Info("me: invalid or expired session")
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	if err != nil {
		h.logger.Error("me: refresh session", "err", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	if isWeb(r) {
		setSessionCookie(w, token, h.cookieSecure) // slide the cookie's expiry along with the session's
	}

	// ------- Load user -------
	user, err := h.userRepo.GetUserByUserID(ctx, userID)
	if err != nil {
		h.logger.Error("me: get user", "err", err, "user_id", userID)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(user); err != nil {
		h.logger.Error("me: encode response", "err", err)
	}
	h.logger.Info("logged-in", "user_id", userID)
}

// SignOut deletes the session for the token.
// An unknown or expired token still counts as signed out, so retries are safe.
func (h *AuthHandler) SignOut(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	// ------- Read token -------
	token, ok := tokenFrom(r)
	if !ok {
		h.logger.Info("signout: missing token")
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// ------- Delete session -------
	err := h.sessionRepo.Delete(ctx, hashToken(token))
	if err != nil {
		h.logger.Error("signout: delete session", "err", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	if isWeb(r) {
		clearSessionCookie(w, h.cookieSecure)
	}

	h.logger.Info("signout: success")
	w.WriteHeader(http.StatusNoContent)
}

// newSessionToken returns a random token for the client and its SHA-256 hash for the database.
// If the database leaks, the hashes can't be used to log in.
func newSessionToken() (token string, tokenHash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, hashToken(token), nil
}

// hashToken returns the hex SHA-256 of a session token.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
