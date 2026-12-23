package httpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestJSONContentTypeMiddlewareAcceptsValidTypes(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
	}{
		{"standard JSON", "application/json"},
		{"UTF-8 JSON", "application/json; charset=utf-8"},
		{"uppercase charset", "application/json; charset=UTF-8"},
		{"vendor JSON", "application/vnd.authcore.user+json"},
		{"problem JSON", "application/problem+json"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			called := false

			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
				w.WriteHeader(http.StatusNoContent)
			})

			request := httptest.NewRequest(http.MethodPost, "/", nil)
			request.Header.Set("Content-Type", test.contentType)

			response := httptest.NewRecorder()

			NewJSONContentTypeMiddleware()(handler).ServeHTTP(response, request)

			if !called {
				t.Fatal("valid JSON request did not reach handler")
			}

			if response.Code != http.StatusNoContent {
				t.Fatalf("expected 204, got %d", response.Code)
			}
		})
	}
}

func TestJSONContentTypeMiddlewareRejectsInvalidTypes(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
	}{
		{"plain text", "text/plain"},
		{"XML", "application/xml"},
		{"JSONP", "application/jsonp"},
		{"invalid syntax", "application/json; charset"},
		{"unsupported charset", "application/json; charset=utf-16"},
		{"empty value", ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handlerCalled := false

			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				handlerCalled = true
				w.WriteHeader(http.StatusOK)
			})

			request := httptest.NewRequest(http.MethodPost, "/", nil)

			if test.contentType != "" {
				request.Header.Set("Content-Type", test.contentType)
			}

			response := httptest.NewRecorder()

			NewJSONContentTypeMiddleware()(handler).ServeHTTP(response, request)

			if response.Code != http.StatusUnsupportedMediaType {
				t.Fatalf("expected 415, got %d", response.Code)
			}

			if handlerCalled {
				t.Fatal("invalid Content-Type reached handler")
			}

			var result ErrorResponse

			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}

			if result.Error.Code != "unsupported_media_type" {
				t.Fatalf("unexpected error code: %s", result.Error.Code)
			}
		})
	}
}

func TestJSONContentTypeMiddlewareRejectsMultipleValues(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/", nil)
	request.Header.Add("Content-Type", "application/json")
	request.Header.Add("Content-Type", "text/plain")

	response := httptest.NewRecorder()

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	NewJSONContentTypeMiddleware()(handler).ServeHTTP(response, request)

	if response.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("expected 415, got %d", response.Code)
	}
}
