// Package auth verifies Google ID tokens for the photo upload endpoint.
package auth

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/api/idtoken"
)

// ErrUnverified is returned when a Google ID token is structurally valid
// but the email it carries has not been verified by Google. Handlers should
// translate this into HTTP 401.
var ErrUnverified = errors.New("auth: email not verified")

// validator abstracts idtoken.Validate so tests can inject a fake.
type validator func(ctx context.Context, token, audience string) (*idtoken.Payload, error)

// defaultValidator is the real Google ID-token validator.
var defaultValidator validator = func(ctx context.Context, token, audience string) (*idtoken.Payload, error) {
	return idtoken.Validate(ctx, token, audience)
}

// VerifyIDToken validates a Google-issued ID token against the expected
// audience (the OAuth Web Client ID) and returns the verified email address.
//
// It returns ErrUnverified if the token's `email_verified` claim is not true.
// Any other validation failure (signature, audience, expiry, etc.) is
// returned wrapped.
func VerifyIDToken(ctx context.Context, audience, token string) (string, error) {
	if audience == "" {
		return "", errors.New("auth: empty audience")
	}
	if token == "" {
		return "", errors.New("auth: empty token")
	}

	payload, err := defaultValidator(ctx, token, audience)
	if err != nil {
		return "", fmt.Errorf("auth: validate id token: %w", err)
	}
	return emailFromPayload(payload)
}

func emailFromPayload(payload *idtoken.Payload) (string, error) {
	if payload == nil || payload.Claims == nil {
		return "", errors.New("auth: empty payload")
	}

	verifiedRaw, ok := payload.Claims["email_verified"]
	if !ok {
		return "", ErrUnverified
	}
	verified, _ := verifiedRaw.(bool)
	if !verified {
		return "", ErrUnverified
	}

	emailRaw, ok := payload.Claims["email"]
	if !ok {
		return "", errors.New("auth: missing email claim")
	}
	email, ok := emailRaw.(string)
	if !ok || email == "" {
		return "", errors.New("auth: empty email claim")
	}
	return email, nil
}
