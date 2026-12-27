package auth

import (
	"testing"
	"time"
)

func newTestIssuer(t *testing.T) *TokenIssuer {
	t.Helper()
	issuer, err := NewTokenIssuer([]byte("test-secret-key-at-least-32-bytes!!"), "test-issuer")
	if err != nil {
		t.Fatalf("NewTokenIssuer() error = %v", err)
	}
	return issuer
}

func TestIssueThenParseRoundTrips(t *testing.T) {
	issuer := newTestIssuer(t)

	token, err := issuer.Issue("user-1", "tenant-1", []string{"admin"}, time.Minute)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	claims, err := issuer.Parse(token)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if claims.Subject != "user-1" {
		t.Fatalf("Subject = %q, want user-1", claims.Subject)
	}
	if claims.TenantID != "tenant-1" {
		t.Fatalf("TenantID = %q, want tenant-1", claims.TenantID)
	}
	if !claims.HasRole("admin") {
		t.Fatal("HasRole(admin) = false, want true")
	}
	if claims.HasRole("superadmin") {
		t.Fatal("HasRole(superadmin) = true, want false")
	}
}

func TestParseRejectsExpiredToken(t *testing.T) {
	issuer := newTestIssuer(t)

	token, err := issuer.Issue("user-1", "tenant-1", nil, -time.Minute)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	if _, err := issuer.Parse(token); err != ErrInvalidToken {
		t.Fatalf("Parse() error = %v, want ErrInvalidToken", err)
	}
}

func TestParseRejectsTokenFromDifferentSecret(t *testing.T) {
	issuerA, _ := NewTokenIssuer([]byte("secret-a-at-least-32-bytes-long!!!!"), "test-issuer")
	issuerB, _ := NewTokenIssuer([]byte("secret-b-at-least-32-bytes-long!!!!"), "test-issuer")

	token, err := issuerA.Issue("user-1", "tenant-1", nil, time.Minute)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	if _, err := issuerB.Parse(token); err != ErrInvalidToken {
		t.Fatalf("Parse() with wrong secret error = %v, want ErrInvalidToken", err)
	}
}

func TestParseRejectsTokenFromDifferentIssuer(t *testing.T) {
	secret := []byte("shared-secret-at-least-32-bytes!!!!")
	issuerA, _ := NewTokenIssuer(secret, "issuer-a")
	issuerB, _ := NewTokenIssuer(secret, "issuer-b")

	token, err := issuerA.Issue("user-1", "tenant-1", nil, time.Minute)
	if err != nil {
		t.Fatalf("Issue() error = %v", err)
	}

	if _, err := issuerB.Parse(token); err != ErrInvalidToken {
		t.Fatalf("Parse() with wrong issuer error = %v, want ErrInvalidToken", err)
	}
}

func TestNewTokenIssuerRejectsEmptySecret(t *testing.T) {
	if _, err := NewTokenIssuer(nil, "issuer"); err == nil {
		t.Fatal("NewTokenIssuer(nil secret) error = nil, want an error")
	}
}
