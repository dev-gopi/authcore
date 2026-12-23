package httpserver

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestBodyLimitRejectsInvalidLimits(t *testing.T) {
	tests := []struct {
		name  string
		limit int64
	}{
		{name: "zero", limit: 0},
		{name: "negative", limit: -1},
		{name: "above maximum", limit: maximumAllowedRequestBodyBytes + 1},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := NewRequestBodyLimitMiddleware(test.limit)
			if err == nil {
				t.Fatal("expected invalid request body limit error")
			}
		})
	}
}

func TestRequestBodyLimitRejectsDeclaredOversizedBody(t *testing.T) {
	middleware, err := NewRequestBodyLimitMiddleware(4)
	if err != nil {
		t.Fatal(err)
	}

	handlerCalled := false

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlerCalled = true
		w.WriteHeader(http.StatusOK)
	})

	request := httptest.NewRequest(
		http.MethodPost,
		"/test",
		strings.NewReader("12345"),
	)
	response := httptest.NewRecorder()

	RequestIDMiddleware(middleware(handler)).ServeHTTP(response, request)

	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d", response.Code)
	}

	if handlerCalled {
		t.Fatal("handler must not run for declared oversized body")
	}

	var result ErrorResponse

	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("invalid JSON error response: %v", err)
	}

	if result.Error.Code != "request_body_too_large" {
		t.Fatalf("unexpected error code: %s", result.Error.Code)
	}

	if result.Error.RequestID == "" {
		t.Fatal("request ID missing from response")
	}

	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("expected no-store response")
	}
}

func TestRequestBodyLimitRejectsUnknownLengthOversizedBody(t *testing.T) {
	middleware, err := NewRequestBodyLimitMiddleware(4)
	if err != nil {
		t.Fatal(err)
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, readErr := io.ReadAll(r.Body)
		if readErr != nil {
			_ = WriteError(w, r, readErr)
			return
		}

		w.WriteHeader(http.StatusOK)
	})

	request := httptest.NewRequest(
		http.MethodPost,
		"/test",
		strings.NewReader("123456789"),
	)

	// Simulate a body with an unknown content length.
	request.ContentLength = -1

	response := httptest.NewRecorder()

	RequestIDMiddleware(middleware(handler)).ServeHTTP(response, request)

	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d", response.Code)
	}

	var result ErrorResponse

	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}

	if result.Error.Code != "request_body_too_large" {
		t.Fatalf("unexpected error code: %s", result.Error.Code)
	}
}

func TestRequestBodyLimitAllowsBodyWithinLimit(t *testing.T) {
	middleware, err := NewRequestBodyLimitMiddleware(8)
	if err != nil {
		t.Fatal(err)
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, readErr := io.ReadAll(r.Body)
		if readErr != nil {
			_ = WriteError(w, r, readErr)
			return
		}

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	})

	request := httptest.NewRequest(
		http.MethodPost,
		"/test",
		strings.NewReader("12345678"),
	)

	response := httptest.NewRecorder()

	middleware(handler).ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", response.Code)
	}

	if response.Body.String() != "12345678" {
		t.Fatalf("unexpected body: %s", response.Body.String())
	}
}

func TestRequestBodyLimitAllowsEmptyBody(t *testing.T) {
	middleware, err := NewRequestBodyLimitMiddleware(1024)
	if err != nil {
		t.Fatal(err)
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()

	middleware(handler).ServeHTTP(response, request)

	if response.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", response.Code)
	}
}
