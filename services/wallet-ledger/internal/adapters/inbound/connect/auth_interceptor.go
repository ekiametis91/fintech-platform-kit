package connect

import (
	"context"
	"errors"

	connectrpc "connectrpc.com/connect"
	"github.com/ekiametis91/fintech-platform-kit/pkg/auth"
)

// AuthInterceptor mirrors example-orders' own interceptor of the same
// name — see its comment. Here, every procedure except OpenWallet
// requires a token, matching Routes' own r.With(authMiddleware) split
// in internal/adapters/inbound/http.
func AuthInterceptor(issuer *auth.TokenIssuer, requireAuth map[string]bool) connectrpc.UnaryInterceptorFunc {
	return func(next connectrpc.UnaryFunc) connectrpc.UnaryFunc {
		return func(ctx context.Context, req connectrpc.AnyRequest) (connectrpc.AnyResponse, error) {
			if !requireAuth[req.Spec().Procedure] {
				return next(ctx, req)
			}

			token, ok := auth.BearerToken(req.Header().Get("Authorization"))
			if !ok {
				return nil, connectrpc.NewError(connectrpc.CodeUnauthenticated, errors.New("missing or malformed Authorization header"))
			}

			claims, err := issuer.Parse(token)
			if err != nil {
				return nil, connectrpc.NewError(connectrpc.CodeUnauthenticated, errors.New("invalid or expired token"))
			}

			return next(auth.WithClaims(ctx, claims), req)
		}
	}
}
