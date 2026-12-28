package connect

import (
	"context"
	"errors"

	connectrpc "connectrpc.com/connect"
	"github.com/ekiametis91/fintech-platform-kit/pkg/auth"
)

// AuthInterceptor requires a valid bearer token for every procedure
// named in requireAuth (its generated xxxProcedure constant, e.g.
// ordersv1connect.OrdersServiceCreateOrderProcedure) and lets every
// other procedure through unauthenticated — the same asymmetric rule
// internal/adapters/inbound/http.Handler.Routes applies by choosing
// which routes get auth.Middleware. A valid token's claims are stored
// on the request context via auth.WithClaims, retrievable from a use
// case or this handler the same way internal/adapters/inbound/http
// retrieves them.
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
