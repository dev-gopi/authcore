package httpserver

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSecurityHeadersMiddlewareSetsHeaders(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()

	SecurityHeadersMiddleware(handler).ServeHTTP(response, request)

	expected := map[string]string{
		"X-Content-Type-Options":       "nosniff",
		"X-Frame-Options":              "DENY",
		"Content-Security-Policy":      "default-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'",
		"Referrer-Policy":              "no-referrer",
		"Permissions-Policy":           "camera=(), microphone=(), geolocation=()",
		"Cross-Origin-Resource-Policy": "same-origin",
		"Cache-Control":                "no-store",
	}

	for key, value := range expected {
		if actual := response.Header().Get(key); actual != value {
			t.Errorf("%s: expected %q, got %q", key, value, actual)
		}
	}
}

func TestSecurityHeadersMiddlewarePreservesResponse(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"created":true}`))
	})

	request := httptest.NewRequest(http.MethodPost, "/", nil)
	response := httptest.NewRecorder()

	SecurityHeadersMiddleware(handler).ServeHTTP(response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", response.Code)
	}

	if response.Body.String() != `{"created":true}` {
		t.Fatalf("unexpected response body: %s", response.Body.String())
	}

	if response.Header().Get("Content-Type") != "application/json" {
		t.Fatal("security middleware changed Content-Type")
	}

	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("missing no-store policy")
	}
}

func TestSecurityHeadersMiddlewareProtectsRecoveredPanic(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	recovery, err := NewRecoveryMiddleware(logger)
	if err != nil {
		t.Fatal(err)
	}

	panicHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("security-header-test")
	})

	handler := RequestIDMiddleware(
		SecurityHeadersMiddleware(
			recovery(panicHandler),
		),
	)

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()

	handler.ServeHTTP(response, request)

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", response.Code)
	}

	if response.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("security header missing from recovered panic response")
	}

	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("cache policy missing from recovered panic response")
	}

	if response.Header().Get(RequestIDHeader) == "" {
		t.Fatal("request ID missing from response")
	}
}
