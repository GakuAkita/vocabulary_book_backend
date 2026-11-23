// Package handler provides HTTP request handlers for the application.
package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"vocabbackend/internal/repository"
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

	// ------- Store data in Database -------

}
