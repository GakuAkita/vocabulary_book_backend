package handler

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"vocabbackend/internal/repository"
)

// userIDKey is the context key for the signed-in user's ID.
// An unexported type means no other package can read or overwrite it by accident.
type userIDKey struct{}

// RequireAuth checks the session token (Bearer header, or cookie for web clients), slides the session's expiry forward,
// and puts the user ID into the request context for the next handler.
// Requests without a valid session get 401 and never reach the next handler.
func RequireAuth(logger *slog.Logger, sessionRepo repository.SessionRepository, cookieSecure bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := tokenFrom(r)
			if !ok {
				logger.Info("auth: missing token", "path", r.URL.Path)
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}

			userID, err := sessionRepo.Refresh(r.Context(), hashToken(token), time.Now().Add(sessionDuration))
			if errors.Is(err, repository.ErrNotFound) {
				logger.Info("auth: invalid or expired session", "path", r.URL.Path)
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			if err != nil {
				logger.Error("auth: refresh session", "err", err)
				http.Error(w, "Internal server error", http.StatusInternalServerError)
				return
			}
			if isWeb(r) {
				setSessionCookie(w, token, cookieSecure) // slide the cookie's expiry along with the session's
			}

			ctx := context.WithValue(r.Context(), userIDKey{}, userID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// userIDFrom returns the user ID that RequireAuth stored.
// Only call it in handlers wrapped by RequireAuth.
func userIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(userIDKey{}).(string)
	return id
}
