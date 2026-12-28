package apierrors_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ekiametis91/fintech-platform-kit/pkg/apierrors"
)

func TestKindMapsToHTTPStatus(t *testing.T) {
	cases := []struct {
		name string
		err  *apierrors.Error
		want int
	}{
		{"validation", apierrors.Validation("BAD_INPUT", "input is invalid"), http.StatusBadRequest},
		{"not found", apierrors.NotFound("ORDER_NOT_FOUND", "order not found"), http.StatusNotFound},
		{"conflict", apierrors.Conflict("ORDER_ALREADY_CONFIRMED", "order already confirmed"), http.StatusConflict},
		{"unauthorized", apierrors.Unauthorized("MISSING_TOKEN", "authentication required"), http.StatusUnauthorized},
		{"forbidden", apierrors.Forbidden("NOT_YOUR_ORDER", "you may not access this order"), http.StatusForbidden},
		{"internal", apierrors.Internal(errors.New("connection reset")), http.StatusInternalServerError},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.err.HTTPStatus(); got != tc.want {
				t.Errorf("HTTPStatus() = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestInternalNeverExposesItsCause(t *testing.T) {
	cause := errors.New("password=hunter2 leaked in a stack trace")
	err := apierrors.Internal(cause)

	if err.Message == cause.Error() {
		t.Fatal("Internal's Message must never equal the wrapped cause's text")
	}
	if !errors.Is(err, cause) {
		t.Fatal("errors.Is(err, cause) must still hold, via Unwrap, for logging/tests")
	}
}

func TestWriteHTTPWithBusinessError(t *testing.T) {
	rec := httptest.NewRecorder()
	apierrors.WriteHTTP(rec, apierrors.NotFound("ORDER_NOT_FOUND", "order not found"))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}

	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode response body: %v", err)
	}
	if body.Error.Code != "ORDER_NOT_FOUND" || body.Error.Message != "order not found" {
		t.Fatalf("got %+v", body.Error)
	}
}

func TestWriteHTTPWithPlainErrorFallsBackToInternalAndHidesIt(t *testing.T) {
	rec := httptest.NewRecorder()
	sensitive := errors.New("dial tcp 10.0.0.5:5432: connection refused")
	apierrors.WriteHTTP(rec, sensitive)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}

	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode response body: %v", err)
	}
	if body.Error.Code != "INTERNAL_ERROR" {
		t.Fatalf("code = %q, want INTERNAL_ERROR", body.Error.Code)
	}
	if body.Error.Message == sensitive.Error() {
		t.Fatal("the plain error's text must never reach the response body")
	}
}

func TestWriteHTTPSetsJSONContentType(t *testing.T) {
	rec := httptest.NewRecorder()
	apierrors.WriteHTTP(rec, apierrors.Validation("BAD_INPUT", "input is invalid"))

	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
}
