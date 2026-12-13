package handler

import (
	"context"
	"errors"

	"google.golang.org/api/idtoken"
)

// GoogleIdentity is what we use from a verified Google ID token.
type GoogleIdentity struct {
	Sub           string // Google's permanent user ID; never changes, unlike the email
	Email         string
	EmailVerified bool
}

// GoogleVerifier checks a Google ID token. It's an interface so tests can use a fake:
// real Google tokens can't be made in tests.
type GoogleVerifier interface {
	Verify(ctx context.Context, idToken string) (GoogleIdentity, error)
}

// IDTokenVerifier checks ID tokens with Google's public keys.
type IDTokenVerifier struct {
	// ClientIDs are your OAuth client IDs (usually just the Web one).
	// A token must be issued for one of them ("aud"), otherwise a token a user got
	// for some other app could be used to sign in here.
	ClientIDs []string
}

var errInvalidGoogleToken = errors.New("invalid Google ID token")

func (v IDTokenVerifier) Verify(ctx context.Context, token string) (GoogleIdentity, error) {
	for _, aud := range v.ClientIDs {
		// Checks the signature, the expiry and that "aud" equals aud.
		p, err := idtoken.Validate(ctx, token, aud)
		if err != nil {
			continue
		}
		// idtoken.Validate doesn't check who issued the token, so do it here.
		if p.Issuer != "accounts.google.com" && p.Issuer != "https://accounts.google.com" {
			return GoogleIdentity{}, errInvalidGoogleToken
		}
		email, _ := p.Claims["email"].(string)
		verified, _ := p.Claims["email_verified"].(bool)
		return GoogleIdentity{Sub: p.Subject, Email: email, EmailVerified: verified}, nil
	}
	return GoogleIdentity{}, errInvalidGoogleToken
}
