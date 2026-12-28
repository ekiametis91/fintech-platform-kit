package auth

import (
	"context"
	"net/http"
	"strings"
)

type contextKey int

const claimsContextKey contextKey = iota

// Middleware returns a standard net/http middleware (func(Handler)
// Handler) that extracts "Authorization: Bearer <token>", verifies it
// with issuer, and stores the resulting Claims in the request context.
// It needs no chi import to be chi-compatible: chi routers accept any
// net/http middleware of this shape directly via r.Use(...).
func Middleware(issuer *TokenIssuer) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := BearerToken(r.Header.Get("Authorization"))
			if !ok {
				http.Error(w, "missing or malformed Authorization header", http.StatusUnauthorized)
				return
			}

			claims, err := issuer.Parse(token)
			if err != nil {
				http.Error(w, "invalid or expired token", http.StatusUnauthorized)
				return
			}

			next.ServeHTTP(w, r.WithContext(WithClaims(r.Context(), claims)))
		})
	}
}

// RequireRole returns middleware that, layered after Middleware, rejects
// a request whose claims lack role with 403 — a second, separate
// middleware rather than a parameter on Middleware, so a route can stack
// several role checks or none.
func RequireRole(role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := FromContext(r.Context())
			if !ok || !claims.HasRole(role) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// FromContext retrieves the Claims that Middleware (or WithClaims,
// called directly by a transport that isn't net/http middleware —
// see each service's ConnectRPC auth interceptor) stored on ctx.
func FromContext(ctx context.Context) (*Claims, bool) {
	claims, ok := ctx.Value(claimsContextKey).(*Claims)
	return claims, ok
}

// WithClaims returns a copy of ctx carrying claims, retrievable by
// FromContext — the one place this package's context key is written,
// so every transport that authenticates a caller (HTTP middleware,
// a ConnectRPC interceptor, anything added later) goes through the
// same function instead of each re-deriving its own context key.
func WithClaims(ctx context.Context, claims *Claims) context.Context {
	return context.WithValue(ctx, claimsContextKey, claims)
}

// BearerToken extracts the token from an "Authorization: Bearer
// <token>" header value. Exported so every transport's own
// auth-checking code (HTTP middleware here, a ConnectRPC interceptor
// elsewhere) parses the header exactly the same way — this is
// security-relevant string parsing, the one kind of logic this kit
// does not duplicate per transport.
func BearerToken(header string) (string, bool) {
	const prefix = "Bearer "
	if !strings.HasPrefix(header, prefix) {
		return "", false
	}
	token := strings.TrimSpace(strings.TrimPrefix(header, prefix))
	if token == "" {
		return "", false
	}
	return token, true
}
