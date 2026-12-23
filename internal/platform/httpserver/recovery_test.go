package httpserver

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestRecoveryMiddleware(t *testing.T, output *bytes.Buffer) Middleware {
	t.Helper()

	logger := slog.New(slog.NewJSONHandler(output, nil))

	middleware, err := NewRecoveryMiddleware(logger)
	if err != nil {
		t.Fatalf("create recovery middleware: %v", err)
	}

	return middleware
}

func TestRecoveryMiddlewareRejectsNilLogger(t *testing.T) {
	_, err := NewRecoveryMiddleware(nil)

	if err == nil {
		t.Fatal("expected error for nil recovery logger")
	}
}

func TestRecoveryMiddlewareRecoversPanic(t *testing.T) {
	var logOutput bytes.Buffer

	recovery := newTestRecoveryMiddleware(t, &logOutput)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("sensitive-panic-payload")
	})

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()

	RequestIDMiddleware(recovery(handler)).ServeHTTP(response, request)

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("expected HTTP 500, received %d", response.Code)
	}

	contentType := response.Header().Get("Content-Type")
	if !strings.HasPrefix(contentType, "application/json") {
		t.Fatalf("expected application/json response, got %q", contentType)
	}

	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("expected Cache-Control no-store")
	}

	var result ErrorResponse

	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode recovery response: %v", err)
	}

	if result.Error.Code != "internal_error" {
		t.Fatalf("unexpected error code: %s", result.Error.Code)
	}

	if result.Error.RequestID == "" {
		t.Fatal("request ID missing from recovery response")
	}

	if result.Error.Message != "An unexpected error occurred." {
		t.Fatalf("unexpected error message: %s", result.Error.Message)
	}

	logs := logOutput.String()

	if !strings.Contains(logs, result.Error.RequestID) {
		t.Fatal("request ID missing from recovery log")
	}

	if !strings.Contains(logs, "HTTP handler panic recovered") {
		t.Fatal("panic recovery event missing from log")
	}

	if strings.Contains(logs, "sensitive-panic-payload") {
		t.Fatal("raw panic payload must not appear in logs")
	}

	if strings.Contains(response.Body.String(), "sensitive-panic-payload") {
		t.Fatal("raw panic payload must not appear in HTTP response")
	}
}

func TestRecoveryMiddlewareDoesNotChangeNormalResponse(t *testing.T) {
	var logOutput bytes.Buffer

	recovery := newTestRecoveryMiddleware(t, &logOutput)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("request accepted"))
	})

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()

	recovery(handler).ServeHTTP(response, request)

	if response.Code != http.StatusAccepted {
		t.Fatalf("expected HTTP 202, received %d", response.Code)
	}

	if response.Body.String() != "request accepted" {
		t.Fatalf("unexpected response body: %s", response.Body.String())
	}

	if logOutput.Len() != 0 {
		t.Fatalf("normal request produced recovery logs: %s", logOutput.String())
	}
}

func TestRecoveryMiddlewarePreservesCommittedResponse(t *testing.T) {
	var logOutput bytes.Buffer

	recovery := newTestRecoveryMiddleware(t, &logOutput)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("response already started"))

		panic("late-panic-secret")
	})

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()

	RequestIDMiddleware(recovery(handler)).ServeHTTP(response, request)

	if response.Code != http.StatusAccepted {
		t.Fatalf("expected original HTTP 202, received %d", response.Code)
	}

	if response.Body.String() != "response already started" {
		t.Fatalf("committed response was modified: %s", response.Body.String())
	}

	if !strings.Contains(logOutput.String(), `"response_committed":true`) {
		t.Fatal("expected committed response state in recovery log")
	}

	if strings.Contains(logOutput.String(), "late-panic-secret") {
		t.Fatal("raw panic value leaked into logs")
	}
}

func TestTrackingResponseWriterCommitsOnWrite(t *testing.T) {
	response := httptest.NewRecorder()

	writer := &trackingResponseWriter{
		ResponseWriter: response,
	}

	_, err := writer.Write([]byte("hello"))
	if err != nil {
		t.Fatalf("write response: %v", err)
	}

	if !writer.committed {
		t.Fatal("response should be marked committed")
	}

	if response.Code != http.StatusOK {
		t.Fatalf("expected implicit HTTP 200, got %d", response.Code)
	}
}
