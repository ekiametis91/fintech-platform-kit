package connect

import (
	connectrpc "connectrpc.com/connect"
	"github.com/ekiametis91/fintech-platform-kit/pkg/apierrors"
	commonv1 "github.com/ekiametis91/fintech-platform-kit/services/wallet-ledger/internal/adapters/inbound/connect/gen/common/v1"
)

// toConnectError mirrors example-orders' own helper of the same name
// — see its comment for why the (code, message) travels as a
// common.v1.ErrorDetail (ADR 0010). Duplicated rather than shared for
// the same reason this kit's other small adapter-shaped helpers are:
// each service's connect package is self-contained, with nothing
// outside it ever importing connectrpc.com/connect.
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
