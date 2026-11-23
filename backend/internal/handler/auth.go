// Package handler provides HTTP request handlers for the application.
package handler

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"vocabbackend/internal/repository"
)

// Password length limits. bcrypt only accepts up to 72 bytes.
const (
	minPasswordLen = 8
	maxPasswordLen = 72
)

type AuthHandler struct {
	logger   *slog.Logger
	userRepo repository.UserRepository
}

func NewAuthHandler(logger *slog.Logger, userRepo repository.UserRepository) *AuthHandler {
	return &AuthHandler{logger: logger, userRepo: userRepo}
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
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if req.Email == "" || req.Password == "" {
		http.Error(w, "Email and password are required", http.StatusBadRequest)
		return
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	if len(email) > 254 || !validEmail(email) {
		http.Error(w, "Invalid email", http.StatusBadRequest)
		return
	}

	if len(req.Password) < minPasswordLen || len(req.Password) > maxPasswordLen {
		http.Error(w, "Password must be 8-72 characters", http.StatusBadRequest)
		return
	}

	// ------- Hash password -------
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		h.logger.Error("hash password", "err", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	// ------- Store data in Database -------
	// No SELECT first: the UNIQUE constraint on email rejects duplicates reliably.
	user, err := h.userRepo.Create(ctx, email, string(hash))
	if errors.Is(err, repository.ErrEmailTaken) {
		http.Error(w, "Email already registered", http.StatusConflict)
		return
	}
	if err != nil {
		h.logger.Error("create user", "err", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(user); err != nil {
		h.logger.Error("encode signup response", "err", err)
	}
}
