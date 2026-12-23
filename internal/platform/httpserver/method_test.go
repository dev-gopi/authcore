package httpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMethodMiddlewareRejectsEmptyConfiguration(t *testing.T) {
	_, err := NewMethodMiddleware()

	if err == nil {
		t.Fatal("expected empty method configuration error")
	}
}

func TestMethodMiddlewareRejectsInvalidMethods(t *testing.T) {
	tests := []struct {
		name    string
		methods []string
	}{
		{"empty method", []string{""}},
		{"lowercase method", []string{"get"}},
		{"invalid whitespace", []string{"G ET"}},
		{"duplicate method", []string{"GET", "GET"}},
		{"invalid punctuation", []string{"GET?"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := NewMethodMiddleware(test.methods...)
			if err == nil {
				t.Fatal("expected invalid method configuration error")
			}
		})
	}
}

func TestMethodMiddlewareAllowsConfiguredMethod(t *testing.T) {
	middleware, err := NewMethodMiddleware("GET", "POST")
	if err != nil {
		t.Fatal(err)
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	request := httptest.NewRequest(http.MethodPost, "/", nil)
	response := httptest.NewRecorder()

	middleware(handler).ServeHTTP(response, request)

	if response.Code != http.StatusNoContent {
		t.Fatalf("expected 204, received %d", response.Code)
	}
}

func TestMethodMiddlewareRejectsUnsupportedMethod(t *testing.T) {
	middleware, err := NewMethodMiddleware("GET", "POST")
	if err != nil {
		t.Fatal(err)
	}

	handlerCalled := false

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlerCalled = true
		w.WriteHeader(http.StatusOK)
	})

	request := httptest.NewRequest(http.MethodDelete, "/", nil)
	response := httptest.NewRecorder()

	RequestIDMiddleware(middleware(handler)).ServeHTTP(response, request)

	if response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, received %d", response.Code)
	}

	if response.Header().Get("Allow") != "GET, POST" {
		t.Fatalf("unexpected Allow header: %s", response.Header().Get("Allow"))
	}

	if handlerCalled {
		t.Fatal("unsupported HTTP method reached the handler")
	}

	var result ErrorResponse

	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}

	if result.Error.Code != "method_not_allowed" {
		t.Fatalf("unexpected error code: %s", result.Error.Code)
	}

	if result.Error.RequestID == "" {
		t.Fatal("request ID missing from error")
	}
}

func TestMethodMiddlewareAllowsIndependentConfiguration(t *testing.T) {
	middleware, err := NewMethodMiddleware("POST")
	if err != nil {
		t.Fatal(err)
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	})

	request := httptest.NewRequest(http.MethodPost, "/", nil)
	response := httptest.NewRecorder()

	middleware(handler).ServeHTTP(response, request)

	if response.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", response.Code)
	}
}
