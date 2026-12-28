package apierrors

import (
	"encoding/json"
	"errors"
	"net/http"
)

// responseBody is this kit's one error response shape, used by every
// handler in every service: {"error": {"code": "...", "message": "..."}}.
type responseBody struct {
	Error responseError `json:"error"`
}

type responseError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// WriteHTTP writes err as this package's standard JSON error body, at
// the status its Kind maps to. If err is not an *Error — a bug
// reaching a handler as a plain error, or a third-party error a
// use case didn't wrap — it is treated as Internal(err): the client
// still gets the one generic internal message, never err.Error()
// itself. Callers that want the real cause logged must log it
// themselves before calling WriteHTTP; this function never logs.
func WriteHTTP(w http.ResponseWriter, err error) {
	var apiErr *Error
	if !errors.As(err, &apiErr) {
		apiErr = Internal(err)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(apiErr.HTTPStatus())
	_ = json.NewEncoder(w).Encode(responseBody{
		Error: responseError{Code: apiErr.Code, Message: apiErr.Message},
	})
}
