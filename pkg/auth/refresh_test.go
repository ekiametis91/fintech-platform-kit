package auth

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRefreshCreateThenRotate(t *testing.T) {
	ctx := context.Background()
	store := NewInMemoryRefreshStore()

	token, familyID, err := store.Create(ctx, "user-1", time.Hour)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if familyID.String() == "" {
		t.Fatal("Create() returned zero familyID")
	}

	newToken, subject, newFamilyID, err := store.Rotate(ctx, token, time.Hour)
	if err != nil {
		t.Fatalf("Rotate() error = %v", err)
	}
	if subject != "user-1" {
		t.Fatalf("Rotate() subject = %q, want user-1", subject)
	}
	if newFamilyID != familyID {
		t.Fatalf("Rotate() familyID = %v, want unchanged %v", newFamilyID, familyID)
	}
	if newToken == token {
		t.Fatal("Rotate() returned the same token, want a new one")
	}
}

func TestRotateRejectsUnknownToken(t *testing.T) {
	ctx := context.Background()
	store := NewInMemoryRefreshStore()

	_, _, _, err := store.Rotate(ctx, "never-issued", time.Hour)
	if !errors.Is(err, ErrRefreshTokenInvalid) {
		t.Fatalf("Rotate() error = %v, want ErrRefreshTokenInvalid", err)
	}
}

func TestRotateRejectsExpiredToken(t *testing.T) {
	ctx := context.Background()
	store := NewInMemoryRefreshStore()

	token, _, err := store.Create(ctx, "user-1", -time.Second)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	_, _, _, err = store.Rotate(ctx, token, time.Hour)
	if !errors.Is(err, ErrRefreshTokenInvalid) {
		t.Fatalf("Rotate() error = %v, want ErrRefreshTokenInvalid", err)
	}
}

func TestRotateDetectsReuseAndRevokesFamily(t *testing.T) {
	ctx := context.Background()
	store := NewInMemoryRefreshStore()

	original, familyID, err := store.Create(ctx, "user-1", time.Hour)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	rotated, _, _, err := store.Rotate(ctx, original, time.Hour)
	if err != nil {
		t.Fatalf("first Rotate() error = %v", err)
	}

	// The original token is now used up. Presenting it again simulates a
	// thief replaying a stolen token — this must be detected and must
	// revoke the whole family, not just reject this one call.
	_, _, _, err = store.Rotate(ctx, original, time.Hour)
	if !errors.Is(err, ErrRefreshTokenReused) {
		t.Fatalf("replayed Rotate() error = %v, want ErrRefreshTokenReused", err)
	}

	// Even the legitimate, just-rotated token must now be rejected,
	// because its family was revoked as a result of the detected reuse.
	_, _, _, err = store.Rotate(ctx, rotated, time.Hour)
	if !errors.Is(err, ErrRefreshTokenInvalid) {
		t.Fatalf("Rotate() on legitimate token after family revocation, error = %v, want ErrRefreshTokenInvalid", err)
	}

	_ = familyID
}

func TestRevokeFamilyInvalidatesFutureRotation(t *testing.T) {
	ctx := context.Background()
	store := NewInMemoryRefreshStore()

	token, familyID, err := store.Create(ctx, "user-1", time.Hour)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if err := store.RevokeFamily(ctx, familyID); err != nil {
		t.Fatalf("RevokeFamily() error = %v", err)
	}

	_, _, _, err = store.Rotate(ctx, token, time.Hour)
	if !errors.Is(err, ErrRefreshTokenInvalid) {
		t.Fatalf("Rotate() after explicit revocation, error = %v, want ErrRefreshTokenInvalid", err)
	}
}

func TestGenerateOpaqueTokenIsUnique(t *testing.T) {
	a, err := GenerateOpaqueToken()
	if err != nil {
		t.Fatalf("GenerateOpaqueToken() error = %v", err)
	}
	b, err := GenerateOpaqueToken()
	if err != nil {
		t.Fatalf("GenerateOpaqueToken() error = %v", err)
	}
	if a == b {
		t.Fatal("GenerateOpaqueToken() returned the same value twice")
	}
}
