// Package auth issues and verifies short-lived access tokens, and gives
// refresh tokens a rotation scheme that detects reuse — the two decisions
// that actually matter for session security, versus every other JWT
// library detail which is interchangeable.
package auth

import (
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// ErrInvalidToken covers every way Parse can fail: bad signature,
// expired, malformed. Callers branch on this one sentinel rather than on
// jwt-library-specific error types, so pkg/auth stays the only place
// that imports golang-jwt.
var ErrInvalidToken = errors.New("auth: invalid token")

// Claims is what an access token carries: who (Subject, from
// RegisteredClaims), which tenant, and which roles — enough for a
// multi-tenant RBAC middleware to authorize a request without a database
// round trip on every call.
type Claims struct {
	jwt.RegisteredClaims
	TenantID string   `json:"tenant_id,omitempty"`
	Roles    []string `json:"roles,omitempty"`
}

// HasRole reports whether role is one of the claims' roles.
func (c Claims) HasRole(role string) bool {
	for _, r := range c.Roles {
		if r == role {
			return true
		}
	}
	return false
}

// TokenIssuer issues and parses access tokens signed with a single
// HMAC secret. It deliberately does not expose the signing method as a
// choice — one issuer, one algorithm, so a service can never be
// downgrade-attacked into accepting "alg: none" or a different key.
type TokenIssuer struct {
	secret []byte
	issuer string
}

// NewTokenIssuer builds a TokenIssuer. secret must be non-empty; issuer
// is stamped into every token's "iss" claim and checked on Parse.
func NewTokenIssuer(secret []byte, issuer string) (*TokenIssuer, error) {
	if len(secret) == 0 {
		return nil, errors.New("auth: secret must not be empty")
	}
	return &TokenIssuer{secret: secret, issuer: issuer}, nil
}

// Issue signs a new access token for subject, scoped to tenantID and
// roles, valid for ttl. ttl should be short (minutes, not days) — the
// refresh token, not the access token, is what should survive a browser
// session.
func (i *TokenIssuer) Issue(subject, tenantID string, roles []string, ttl time.Duration) (string, error) {
	now := time.Now()
	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   subject,
			Issuer:    i.issuer,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
		TenantID: tenantID,
		Roles:    roles,
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(i.secret)
	if err != nil {
		return "", fmt.Errorf("auth: sign token: %w", err)
	}
	return signed, nil
}

// Parse verifies tokenString's signature, issuer and expiry, and returns
// its claims. Any failure collapses to ErrInvalidToken — the caller
// never gets to distinguish "expired" from "tampered" from "wrong
// issuer", which is deliberate: none of those distinctions should change
// what an HTTP handler does (reject with 401 either way).
func (i *TokenIssuer) Parse(tokenString string) (*Claims, error) {
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(tokenString, claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("auth: unexpected signing method %v", t.Header["alg"])
		}
		return i.secret, nil
	}, jwt.WithIssuer(i.issuer))
	if err != nil || !token.Valid {
		return nil, ErrInvalidToken
	}
	return claims, nil
}
