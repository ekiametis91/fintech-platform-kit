// Package apierrors is this kit's one shape for an error that can reach
// an HTTP client — the business/internal split every service here
// follows: a business-rule error (validation, not-found, conflict,
// unauthorized, forbidden) carries a static code and a static,
// request-data-free message that is safe to put in a response body; an
// internal error (anything else — a dropped connection, a nil pointer,
// a bug) is logged with its real cause by the caller and reaches the
// client as one generic message, always the same one, regardless of
// what actually broke. No handler in this kit writes `err.Error()`
// into a response body — that is precisely the leak this package
// exists to make structurally hard to reach for.
package apierrors

import "net/http"

// Kind is the small, closed set of error shapes an HTTP API needs to
// tell apart — not a free-form string, so a handler can't invent a new
// one by typo and accidentally get the wrong status code.
type Kind string

const (
	KindValidation   Kind = "validation"
	KindNotFound     Kind = "not_found"
	KindConflict     Kind = "conflict"
	KindUnauthorized Kind = "unauthorized"
	KindForbidden    Kind = "forbidden"
	KindInternal     Kind = "internal"
)

// httpStatus is the one place a Kind is translated to a status code —
// every service's handlers go through Error.HTTPStatus, never choose a
// status by hand, so "conflict means 409" can't drift between services.
func (k Kind) httpStatus() int {
	switch k {
	case KindValidation:
		return http.StatusBadRequest
	case KindNotFound:
		return http.StatusNotFound
	case KindConflict:
		return http.StatusConflict
	case KindUnauthorized:
		return http.StatusUnauthorized
	case KindForbidden:
		return http.StatusForbidden
	default:
		return http.StatusInternalServerError
	}
}

// internalMessage is the one message an internal error ever shows a
// client, on purpose: varying it per failure is itself a way to leak
// information about the failure.
const internalMessage = "An internal error occurred. Please try again."

// Error is a business-rule or internal error with a stable, catalog
// Code and a static Message — both safe to serialize into a response
// body, since neither is ever built from request data. cause is kept
// for Unwrap/logging only and is never serialized by WriteHTTP.
type Error struct {
	Kind    Kind
	Code    string
	Message string
	cause   error
}

func (e *Error) Error() string {
	if e.cause != nil {
		return string(e.Kind) + ": " + e.Code + ": " + e.Message + ": " + e.cause.Error()
	}
	return string(e.Kind) + ": " + e.Code + ": " + e.Message
}

// Unwrap exposes cause to errors.Is/errors.As — e.g. so a test can
// assert Internal(err) was built from a particular underlying error —
// without cause ever being serialized to a client.
func (e *Error) Unwrap() error { return e.cause }

// HTTPStatus is the status code a handler should write for e.
func (e *Error) HTTPStatus() int { return e.Kind.httpStatus() }

// New builds a business-rule *Error. code is a stable, catalog
// identifier (e.g. "ORDER_NOT_FOUND") a client can match on without
// parsing message text; message is the static, human-readable string
// shown alongside it. Neither should ever be built by formatting
// request data into a string — that is what turns a safe static
// catalog entry into a data leak.
func New(kind Kind, code, message string) *Error {
	return &Error{Kind: kind, Code: code, Message: message}
}

// Validation, NotFound, Conflict, Unauthorized and Forbidden are New
// with the Kind already fixed — the constructors a use case or handler
// actually calls, so the Kind/status pairing in httpStatus above is the
// only place that pairing is spelled out.
func Validation(code, message string) *Error   { return New(KindValidation, code, message) }
func NotFound(code, message string) *Error     { return New(KindNotFound, code, message) }
func Conflict(code, message string) *Error     { return New(KindConflict, code, message) }
func Unauthorized(code, message string) *Error { return New(KindUnauthorized, code, message) }
func Forbidden(code, message string) *Error    { return New(KindForbidden, code, message) }

// Internal wraps cause as the one generic internal error every service
// shows a client. cause should always be logged by the caller before
// (or instead of) calling WriteHTTP — Internal itself never logs,
// since this package has no logger dependency and no opinion on how a
// service logs.
func Internal(cause error) *Error {
	return &Error{Kind: KindInternal, Code: "INTERNAL_ERROR", Message: internalMessage, cause: cause}
}
