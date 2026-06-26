package auth

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/api/idtoken"
)

func withValidator(v validator, fn func()) {
	prev := defaultValidator
	defaultValidator = v
	defer func() { defaultValidator = prev }()
	fn()
}

func TestVerifyIDToken_Success(t *testing.T) {
	withValidator(func(_ context.Context, _, _ string) (*idtoken.Payload, error) {
		return &idtoken.Payload{Claims: map[string]any{
			"email":          "guest@example.com",
			"email_verified": true,
		}}, nil
	}, func() {
		email, err := VerifyIDToken(context.Background(), "aud", "tok")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if email != "guest@example.com" {
			t.Fatalf("got %q", email)
		}
	})
}

func TestVerifyIDToken_Unverified(t *testing.T) {
	withValidator(func(_ context.Context, _, _ string) (*idtoken.Payload, error) {
		return &idtoken.Payload{Claims: map[string]any{
			"email":          "guest@example.com",
			"email_verified": false,
		}}, nil
	}, func() {
		_, err := VerifyIDToken(context.Background(), "aud", "tok")
		if !errors.Is(err, ErrUnverified) {
			t.Fatalf("want ErrUnverified, got %v", err)
		}
	})
}

func TestVerifyIDToken_MissingVerifiedClaim(t *testing.T) {
	withValidator(func(_ context.Context, _, _ string) (*idtoken.Payload, error) {
		return &idtoken.Payload{Claims: map[string]any{"email": "g@x.com"}}, nil
	}, func() {
		_, err := VerifyIDToken(context.Background(), "aud", "tok")
		if !errors.Is(err, ErrUnverified) {
			t.Fatalf("want ErrUnverified, got %v", err)
		}
	})
}

func TestVerifyIDToken_ValidateError(t *testing.T) {
	boom := errors.New("bad signature")
	withValidator(func(_ context.Context, _, _ string) (*idtoken.Payload, error) {
		return nil, boom
	}, func() {
		_, err := VerifyIDToken(context.Background(), "aud", "tok")
		if err == nil || !errors.Is(err, boom) {
			t.Fatalf("want wrapped boom, got %v", err)
		}
	})
}

func TestVerifyIDToken_EmptyArgs(t *testing.T) {
	if _, err := VerifyIDToken(context.Background(), "", "tok"); err == nil {
		t.Fatal("want error for empty audience")
	}
	if _, err := VerifyIDToken(context.Background(), "aud", ""); err == nil {
		t.Fatal("want error for empty token")
	}
}
