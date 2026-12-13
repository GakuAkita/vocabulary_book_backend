// Command server starts the Vocab backend HTTP API.
package main

import (
	"context"
	"log"
	"log/slog"
	"net/http"
	"os"
	"time"

	"vocabbackend/internal/handler"
	"vocabbackend/internal/repository/postgres"
)

// newLogger prints Info and above by default. Set LOG_LEVEL=debug to also print Debug.
// It also becomes the default, so plain slog.Debug(...) calls use the same level.
func newLogger() *slog.Logger {
	level := slog.LevelInfo
	if os.Getenv("LOG_LEVEL") == "debug" {
		level = slog.LevelDebug
	}
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(logger)
	return logger
}

func main() {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL must be set")
	}

	db, err := postgres.Open(context.Background(), databaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	// Based on these articles, http.ServeMux is better than using http.HandleFunc directly.
	// https://www.reddit.com/r/golang/comments/1l3ypj6/is_httpservemux_even_needed/
	// https://stackoverflow.com/questions/36248946/should-i-use-servemux-or-http-directly-in-golang
	mux := http.NewServeMux()
	logger := newLogger()
	userRepo := postgres.NewUserRepository(db)
	noteRepo := postgres.NewNoteRepository(db)
	sessionRepo := postgres.NewSessionRepository(db)
	vocabRepo := postgres.NewVocabRepository(db)

	// Session cookies are Secure (HTTPS only) unless COOKIE_INSECURE=true.
	// Set it only in local dev, where the API runs on plain HTTP.
	cookieSecure := os.Getenv("COOKIE_INSECURE") != "true"
	if !cookieSecure {
		logger.Warn("COOKIE_INSECURE=true: session cookies are sent over plain HTTP. Never use this in production.")
	}

	// Google sign-in accepts only ID tokens issued for these OAuth client IDs (usually just the Web one).
	googleClientIDs := handler.ParseList(os.Getenv("GOOGLE_CLIENT_IDS"))
	if len(googleClientIDs) == 0 {
		logger.Warn("GOOGLE_CLIENT_IDS is not set: Google sign-in will reject every token.")
	}
	googleVerifier := handler.IDTokenVerifier{ClientIDs: googleClientIDs}

	authHandler := handler.NewAuthHandler(logger, userRepo, sessionRepo, cookieSecure, googleVerifier)
	noteHandler := handler.NewNoteHandler(logger, noteRepo)
	vocabHandler := handler.NewVocabHandler(logger, vocabRepo)

	// Per IP: 5 attempts at once, then 1 more every 12 seconds (5 per minute).
	// Shared by signup and signin, so switching endpoints doesn't give extra tries.
	authLimiter := handler.NewRateLimiter(12*time.Second, 5)
	mux.Handle("POST /signup", authLimiter.Limit(http.HandlerFunc(authHandler.Signup)))
	mux.Handle("POST /signin", authLimiter.Limit(http.HandlerFunc(authHandler.SignIn)))
	mux.Handle("POST /signin/google", authLimiter.Limit(http.HandlerFunc(authHandler.SignInGoogle)))
	mux.Handle("POST /signout", authLimiter.Limit(http.HandlerFunc(authHandler.SignOut)))
	mux.Handle("GET /me", authLimiter.Limit(http.HandlerFunc(authHandler.Me)))

	// Signed-in routes: RequireAuth checks the token and gives the handler the user ID.
	requireAuth := handler.RequireAuth(logger, sessionRepo, cookieSecure)
	mux.Handle("POST /api/v1/note/", requireAuth(http.HandlerFunc(noteHandler.Create)))
	mux.Handle("PUT /api/v1/note/", requireAuth(http.HandlerFunc(noteHandler.Update)))
	mux.Handle("GET /api/v1/note/{$}", requireAuth(http.HandlerFunc(noteHandler.Get)))
	mux.Handle("GET /api/v1/note/query/", requireAuth(http.HandlerFunc(noteHandler.Query)))
	mux.Handle("DELETE /api/v1/note/", requireAuth(http.HandlerFunc(noteHandler.Delete)))

	mux.Handle("POST /api/v1/vocab/", requireAuth(http.HandlerFunc(vocabHandler.Create)))
	mux.Handle("PUT /api/v1/vocab/", requireAuth(http.HandlerFunc(vocabHandler.Update)))
	mux.Handle("GET /api/v1/vocab/query/", requireAuth(http.HandlerFunc(vocabHandler.Query)))
	mux.Handle("GET /api/v1/vocab/{$}", requireAuth(http.HandlerFunc(vocabHandler.Get)))
	mux.Handle("DELETE /api/v1/vocab/", requireAuth(http.HandlerFunc(vocabHandler.Delete)))

	// Browser front ends on other origins (e.g. the Flutter web dev server) that may call the API.
	// Comma-separated, e.g. "http://localhost:5000". Empty = same-origin only.
	allowedOrigins := handler.ParseList(os.Getenv("CORS_ALLOWED_ORIGINS"))
	logger.Info("CORS", "allowed_origins", allowedOrigins)
	cors := handler.CORS(allowedOrigins)

	log.Println("Listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", withTimeout(cors(mux), 5*time.Second)))
}

// withTimeout gives every request's context a deadline, so slow DB queries are cancelled.
func withTimeout(next http.Handler, d time.Duration) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), d)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
