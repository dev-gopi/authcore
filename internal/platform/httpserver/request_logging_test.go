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

func newTestRequestLogger(
	t *testing.T,
	output *bytes.Buffer,
) Middleware {
	t.Helper()

	logger := slog.New(slog.NewJSONHandler(output, nil))

	middleware, err := NewRequestLoggingMiddleware(logger)
	if err != nil {
		t.Fatalf("create request logging middleware: %v", err)
	}

	return middleware
}

func decodeLogRecord(
	t *testing.T,
	line string,
) map[string]any {
	t.Helper()

	var record map[string]any

	if err := json.Unmarshal([]byte(line), &record); err != nil {
		t.Fatalf("decode log record: %v; line=%s", err, line)
	}

	return record
}

func TestRequestLoggingMiddlewareRejectsNilLogger(t *testing.T) {
	_, err := NewRequestLoggingMiddleware(nil)

	if err == nil {
		t.Fatal("expected error for nil request logger")
	}
}

func TestRequestLoggingRecordsResponseDetails(t *testing.T) {
	var output bytes.Buffer

	logging := newTestRequestLogger(t, &output)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Pattern = "GET /users/{userID}"
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("created"))
	})

	request := httptest.NewRequest(
		http.MethodGet,
		"/users/123",
		nil,
	)

	response := httptest.NewRecorder()

	RequestIDMiddleware(logging(handler)).ServeHTTP(response, request)

	record := decodeLogRecord(t, strings.TrimSpace(output.String()))

	if record["msg"] != "HTTP request completed" {
		t.Fatalf("unexpected message: %v", record["msg"])
	}

	if record["method"] != "GET" {
		t.Fatalf("unexpected method: %v", record["method"])
	}

	if record["route"] != "GET /users/{userID}" {
		t.Fatalf("unexpected route: %v", record["route"])
	}

	if record["status"] != float64(http.StatusCreated) {
		t.Fatalf("unexpected status: %v", record["status"])
	}

	if record["response_bytes"] != float64(len("created")) {
		t.Fatalf("unexpected response size: %v", record["response_bytes"])
	}

	if record["request_id"] == "" {
		t.Fatal("request ID missing from request log")
	}

	if record["duration_ms"] == nil {
		t.Fatal("request duration missing")
	}

	if response.Code != http.StatusCreated {
		t.Fatalf("unexpected HTTP response: %d", response.Code)
	}
}

func TestRequestLoggingDoesNotExposeSensitiveRequestData(t *testing.T) {
	var output bytes.Buffer

	logging := newTestRequestLogger(t, &output)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Pattern = "GET /account/{accountID}"
		w.WriteHeader(http.StatusOK)
	})

	request := httptest.NewRequest(
		http.MethodGet,
		"/account/private-account?access_token=query-secret",
		nil,
	)

	request.Header.Set("Authorization", "Bearer authorization-secret")
	request.Header.Set("Cookie", "session=cookie-secret")
	request.Header.Set("User-Agent", "private-client-agent")

	response := httptest.NewRecorder()

	RequestIDMiddleware(logging(handler)).ServeHTTP(response, request)

	logs := output.String()

	sensitiveValues := []string{
		"private-account",
		"query-secret",
		"authorization-secret",
		"cookie-secret",
		"private-client-agent",
	}

	for _, value := range sensitiveValues {
		if strings.Contains(logs, value) {
			t.Errorf("request log exposed sensitive data")
		}
	}

	if !strings.Contains(logs, "GET /account/{accountID}") {
		t.Fatal("registered route pattern should be logged")
	}
}

func TestRequestLoggingUsesUnmatchedRoutePlaceholder(t *testing.T) {
	var output bytes.Buffer

	logging := newTestRequestLogger(t, &output)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})

	request := httptest.NewRequest(
		http.MethodGet,
		"/internal/secret-resource",
		nil,
	)

	response := httptest.NewRecorder()

	RequestIDMiddleware(logging(handler)).ServeHTTP(response, request)

	record := decodeLogRecord(t, strings.TrimSpace(output.String()))

	if record["route"] != "<unmatched>" {
		t.Fatalf("expected unmatched route placeholder, got %v", record["route"])
	}

	if strings.Contains(output.String(), "secret-resource") {
		t.Fatal("raw unmatched URL path must not be logged")
	}
}

func TestRequestLoggingUsesImplicitOKStatus(t *testing.T) {
	var output bytes.Buffer

	logging := newTestRequestLogger(t, &output)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()

	RequestIDMiddleware(logging(handler)).ServeHTTP(response, request)

	record := decodeLogRecord(t, strings.TrimSpace(output.String()))

	if record["status"] != float64(http.StatusOK) {
		t.Fatalf("expected implicit HTTP 200, got %v", record["status"])
	}

	if record["response_bytes"] != float64(2) {
		t.Fatalf("expected 2 response bytes, got %v", record["response_bytes"])
	}
}

func TestRequestLoggingRecordsRecoveredPanicAs500(t *testing.T) {
	var output bytes.Buffer

	logger := slog.New(slog.NewJSONHandler(&output, nil))

	logging, err := NewRequestLoggingMiddleware(logger)
	if err != nil {
		t.Fatal(err)
	}

	recovery, err := NewRecoveryMiddleware(logger)
	if err != nil {
		t.Fatal(err)
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Pattern = "GET /test"
		panic("panic-secret-value")
	})

	request := httptest.NewRequest(http.MethodGet, "/test", nil)
	response := httptest.NewRecorder()

	RequestIDMiddleware(
		logging(recovery(handler)),
	).ServeHTTP(response, request)

	if response.Code != http.StatusInternalServerError {
		t.Fatalf("expected HTTP 500, received %d", response.Code)
	}

	lines := strings.Split(
		strings.TrimSpace(output.String()),
		"\n",
	)

	var requestRecord map[string]any
	foundRequestRecord := false

	for _, line := range lines {
		record := decodeLogRecord(t, line)

		if record["msg"] == "HTTP request completed" {
			requestRecord = record
			foundRequestRecord = true
			break
		}
	}

	if !foundRequestRecord {
		t.Fatal("completed request log missing after panic recovery")
	}

	if requestRecord["status"] != float64(http.StatusInternalServerError) {
		t.Fatalf("expected logged status 500, got %v", requestRecord["status"])
	}

	if strings.Contains(output.String(), "panic-secret-value") {
		t.Fatal("raw panic message leaked into request logs")
	}
}

func TestRequestLoggingPreservesResponseHeaders(t *testing.T) {
	var output bytes.Buffer

	logging := newTestRequestLogger(t, &output)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	})

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()

	RequestIDMiddleware(logging(handler)).ServeHTTP(response, request)

	if response.Header().Get("Content-Type") != "application/json" {
		t.Fatal("request logger changed the application content type")
	}
}
