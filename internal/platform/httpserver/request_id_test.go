package httpserver

import (
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequestIDMiddlewareAddsRequestID(t *testing.T) {
	var contextRequestID string

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		contextRequestID = RequestIDFromContext(r.Context())
		w.WriteHeader(http.StatusNoContent)
	})

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()

	RequestIDMiddleware(handler).ServeHTTP(response, request)

	headerRequestID := response.Header().Get(RequestIDHeader)

	if headerRequestID == "" {
		t.Fatal("request ID response header is missing")
	}

	if headerRequestID != contextRequestID {
		t.Fatal("request ID differs between context and response header")
	}

	if len(headerRequestID) != 32 {
		t.Fatalf("expected 32 hexadecimal characters, got %d", len(headerRequestID))
	}

	if _, err := hex.DecodeString(headerRequestID); err != nil {
		t.Fatalf("request ID is not valid hexadecimal: %v", err)
	}

	if response.Code != http.StatusNoContent {
		t.Fatalf("unexpected HTTP status: %d", response.Code)
	}
}

func TestRequestIDMiddlewareIgnoresClientProvidedID(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set(RequestIDHeader, "client-controlled-id")

	response := httptest.NewRecorder()

	RequestIDMiddleware(handler).ServeHTTP(response, request)

	requestID := response.Header().Get(RequestIDHeader)

	if requestID == "client-controlled-id" {
		t.Fatal("client-provided request ID must not be trusted")
	}

	if len(requestID) != 32 {
		t.Fatalf("unexpected generated request ID: %q", requestID)
	}
}

func TestRequestIDsAreUnique(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	seen := make(map[string]bool)

	for i := 0; i < 100; i++ {
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		response := httptest.NewRecorder()

		RequestIDMiddleware(handler).ServeHTTP(response, request)

		requestID := response.Header().Get(RequestIDHeader)

		if requestID == "" {
			t.Fatal("request ID missing")
		}

		if seen[requestID] {
			t.Fatal("duplicate request ID generated")
		}

		seen[requestID] = true
	}
}

func TestRequestIDFromEmptyContext(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/", nil)

	if got := RequestIDFromContext(request.Context()); got != "" {
		t.Fatalf("expected empty request ID, got %q", got)
	}
}
