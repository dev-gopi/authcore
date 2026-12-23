package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNewPublicErrorAcceptsValidError(t *testing.T) {
	apiError, err := NewPublicError(
		http.StatusBadRequest,
		"validation_error",
		"Request validation failed.",
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if apiError.Error() != "validation_error" {
		t.Fatalf("unexpected error code: %s", apiError.Error())
	}
}

func TestNewPublicErrorRejectsInvalidStatus(t *testing.T) {
	tests := []int{
		http.StatusOK,
		http.StatusInternalServerError,
		399,
		600,
	}

	for _, status := range tests {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			_, err := NewPublicError(status, "invalid_request", "Invalid request")
			if err == nil {
				t.Fatal("expected invalid status error")
			}
		})
	}
}

func TestNewPublicErrorRejectsInvalidCode(t *testing.T) {
	tests := []string{
		"",
		"InvalidCode",
		"_invalid",
		"invalid-code",
		"invalid.code",
		strings.Repeat("a", 65),
	}

	for _, code := range tests {
		t.Run(fmt.Sprintf("code_%q", code), func(t *testing.T) {
			_, err := NewPublicError(
				http.StatusBadRequest,
				code,
				"Invalid request",
			)

			if err == nil {
				t.Fatal("expected invalid error code")
			}
		})
	}
}

func TestNewPublicErrorRejectsEmptyMessage(t *testing.T) {
	_, err := NewPublicError(
		http.StatusBadRequest,
		"invalid_request",
		"   ",
	)

	if err == nil {
		t.Fatal("expected empty message error")
	}
}

func TestWriteErrorReturnsPublicError(t *testing.T) {
	apiError, err := NewPublicError(
		http.StatusBadRequest,
		"validation_error",
		"Request validation failed.",
	)

	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodPost, "/users", nil)
	response := httptest.NewRecorder()

	if err := WriteError(response, request, apiError); err != nil {
		t.Fatalf("WriteError failed: %v", err)
	}

	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", response.Code)
	}

	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("expected no-store cache policy")
	}

	if !strings.HasPrefix(
		response.Header().Get("Content-Type"),
		"application/json",
	) {
		t.Fatal("expected JSON response")
	}

	var result ErrorResponse

	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}

	if result.Error.Code != "validation_error" {
		t.Fatalf("unexpected error code: %s", result.Error.Code)
	}

	if result.Error.Message != "Request validation failed." {
		t.Fatalf("unexpected message: %s", result.Error.Message)
	}
}

func TestWriteErrorIncludesRequestID(t *testing.T) {
	var requestID string

	handler := RequestIDMiddleware(http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		requestID = RequestIDFromContext(r.Context())

		apiError, err := NewPublicError(
			http.StatusNotFound,
			"resource_not_found",
			"Requested resource was not found.",
		)
		if err != nil {
			t.Fatal(err)
		}

		if err := WriteError(w, r, apiError); err != nil {
			t.Error(err)
		}
	}))

	request := httptest.NewRequest(http.MethodGet, "/users/123", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	var result ErrorResponse

	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}

	if requestID == "" {
		t.Fatal("request ID was not generated")
	}

	if result.Error.RequestID != requestID {
		t.Fatalf("request ID mismatch: %s", result.Error.RequestID)
	}

	if response.Header().Get(RequestIDHeader) != requestID {
		t.Fatal("request ID response header mismatch")
	}
}

func TestWriteErrorHidesUnknownInternalError(t *testing.T) {
	internalError := errors.New(
		"postgres password=database-secret connection failed",
	)

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()

	if err := WriteError(response, request, internalError); err != nil {
		t.Fatal(err)
	}

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("expected HTTP 500, received %d", response.Code)
	}

	var result ErrorResponse

	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}

	if result.Error.Code != "internal_error" {
		t.Fatalf("unexpected error code: %s", result.Error.Code)
	}

	if strings.Contains(response.Body.String(), "database-secret") {
		t.Fatal("internal database secret exposed")
	}

	if strings.Contains(response.Body.String(), internalError.Error()) {
		t.Fatal("internal error exposed")
	}
}

func TestWriteErrorHandlesWrappedPublicError(t *testing.T) {
	apiError, err := NewPublicError(
		http.StatusConflict,
		"resource_conflict",
		"Resource already exists.",
	)
	if err != nil {
		t.Fatal(err)
	}

	wrappedError := fmt.Errorf("create resource: %w", apiError)

	request := httptest.NewRequest(http.MethodPost, "/resources", nil)
	response := httptest.NewRecorder()

	if err := WriteError(response, request, wrappedError); err != nil {
		t.Fatal(err)
	}

	if response.Code != http.StatusConflict {
		t.Fatalf("expected HTTP 409, got %d", response.Code)
	}
}

func TestWriteErrorWithNilErrorReturnsInternalError(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()

	if err := WriteError(response, request, nil); err != nil {
		t.Fatal(err)
	}

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("expected HTTP 500, got %d", response.Code)
	}
}

func TestWriteErrorRejectsNilWriterOrRequest(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()

	if err := WriteError(nil, request, nil); err == nil {
		t.Fatal("expected nil response writer error")
	}

	if err := WriteError(response, nil, nil); err == nil {
		t.Fatal("expected nil request error")
	}
}

func TestWriteErrorDoesNotInventRequestID(t *testing.T) {
	ctx := context.Background()
	request := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx)
	response := httptest.NewRecorder()

	if err := WriteError(response, request, nil); err != nil {
		t.Fatal(err)
	}

	var result ErrorResponse

	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}

	if result.Error.RequestID != "" {
		t.Fatalf("unexpected request ID: %s", result.Error.RequestID)
	}
}

func TestWriteErrorMapsMaxBytesError(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/", nil)
	response := httptest.NewRecorder()

	err := &http.MaxBytesError{Limit: 1024}

	if writeErr := WriteError(response, request, err); writeErr != nil {
		t.Fatal(writeErr)
	}

	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected HTTP 413, got %d", response.Code)
	}

	var result ErrorResponse

	if decodeErr := json.Unmarshal(response.Body.Bytes(), &result); decodeErr != nil {
		t.Fatal(decodeErr)
	}

	if result.Error.Code != "request_body_too_large" {
		t.Fatalf("unexpected error code: %s", result.Error.Code)
	}
}

func TestWriteServiceUnavailableReturnsSafe503AndRequestID(t *testing.T) {
	handler := RequestIDMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := WriteServiceUnavailable(
			w,
			r,
			"dependency_unavailable",
			"A required service is temporarily unavailable.",
		); err != nil {
			t.Error(err)
		}
	}))
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", response.Code)
	}
	var body ErrorResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Error.Code != "dependency_unavailable" || body.Error.RequestID == "" {
		t.Fatalf("unexpected 503 response: %+v", body.Error)
	}
}

func TestWriteServiceUnavailableRejectsInvalidDetails(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()
	if err := WriteServiceUnavailable(response, request, "Bad-Code", "unavailable"); err == nil {
		t.Fatal("expected invalid error code error")
	}
}
