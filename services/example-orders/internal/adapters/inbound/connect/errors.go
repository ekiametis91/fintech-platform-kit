package connect

import (
	connectrpc "connectrpc.com/connect"
	"github.com/ekiametis91/fintech-platform-kit/pkg/apierrors"
	commonv1 "github.com/ekiametis91/fintech-platform-kit/services/example-orders/internal/adapters/inbound/connect/gen/common/v1"
)

// toConnectError turns an *apierrors.Error into a *connectrpc.Error
// carrying the same (code, message) this service's REST adapter would
// put in its JSON body — attached as a common.v1.ErrorDetail, not
// just folded into the RPC status's free-text message, so a client
// reads apiErr.Code the same structured way over either transport
// (ADR 0010). kindToCode is the one place this package decides which
// connect.Code a business-error Kind maps to; apierrors itself stays
// transport-agnostic and never imports connectrpc.com/connect.
func toConnectError(apiErr *apierrors.Error) *connectrpc.Error {
	connectErr := connectrpc.NewError(kindToCode(apiErr.Kind), apiErr)

	detail, err := connectrpc.NewErrorDetail(&commonv1.ErrorDetail{
		Code:    apiErr.Code,
		Message: apiErr.Message,
	})
	if err == nil {
		connectErr.AddDetail(detail)
	}
	return connectErr
}

func kindToCode(kind apierrors.Kind) connectrpc.Code {
	switch kind {
	case apierrors.KindValidation:
		return connectrpc.CodeInvalidArgument
	case apierrors.KindNotFound:
		return connectrpc.CodeNotFound
	case apierrors.KindConflict:
		return connectrpc.CodeFailedPrecondition
	case apierrors.KindUnauthorized:
		return connectrpc.CodeUnauthenticated
	case apierrors.KindForbidden:
		return connectrpc.CodePermissionDenied
	default:
		return connectrpc.CodeInternal
	}
}
