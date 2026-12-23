package ratelimit

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWithIdentityNormalizesEmailAndKeepsOtherDimensions(t *testing.T) {
	ctx := WithIdentity(httptest.NewRequest(http.MethodGet, "/", nil).Context(), " User@Example.Test ")
	ctx = WithTenant(ctx, "tenant-123")
	request := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx)
	identity, ok := requestDimension(request, DimensionIdentity, nil)
	if !ok || identity != "user@example.test" {
		t.Fatalf("identity = %q, found=%v", identity, ok)
	}
	tenant, ok := requestDimension(request, DimensionTenant, nil)
	if !ok || tenant != "tenant-123" {
		t.Fatalf("tenant = %q, found=%v", tenant, ok)
	}
}

func TestJSONIdentifierMiddlewareRestoresRequestBody(t *testing.T) {
	middleware, err := JSONIdentifierMiddleware(DimensionIdentity, "email", 1024)
	if err != nil {
		t.Fatal(err)
	}
	var gotIdentity string
	var gotBody string
	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotIdentity, _ = requestDimension(r, DimensionIdentity, nil)
		body, _ := io.ReadAll(r.Body)
		gotBody = string(body)
		w.WriteHeader(http.StatusNoContent)
	}))
	body := `{"email":" Person@Example.Test ","password":"do-not-log"}`
	request := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(body))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d", response.Code)
	}
	if gotIdentity != "person@example.test" {
		t.Fatalf("identity = %q", gotIdentity)
	}
	if gotBody != body {
		t.Fatalf("controller body changed: %q", gotBody)
	}
}

func TestJSONIdentifierMiddlewareDoesNotRejectMalformedJSON(t *testing.T) {
	middleware, err := JSONIdentifierMiddleware(DimensionIdentity, "email", 1024)
	if err != nil {
		t.Fatal(err)
	}
	called := false
	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	}))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/login", strings.NewReader("{")))
	if !called || response.Code != http.StatusNoContent {
		t.Fatalf("malformed JSON should be left to controller validation: called=%v status=%d", called, response.Code)
	}
}

func TestJSONIdentifierMiddlewareRejectsOversizedBody(t *testing.T) {
	middleware, err := JSONIdentifierMiddleware(DimensionIdentity, "email", 8)
	if err != nil {
		t.Fatal(err)
	}
	handler := middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("next handler must not run for oversized body")
	}))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"email":"x"}`)))
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", response.Code)
	}
}

func TestWithDimensionRejectsInvalidOrOversizedValues(t *testing.T) {
	base := httptest.NewRequest(http.MethodGet, "/", nil).Context()
	ctx := WithDimension(base, Dimension("unknown"), "value")
	ctx = WithTenant(ctx, strings.Repeat("x", 513))
	request := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx)
	if _, found := requestDimension(request, Dimension("unknown"), nil); found {
		t.Fatal("unknown dimension must not be stored")
	}
	if _, found := requestDimension(request, DimensionTenant, nil); found {
		t.Fatal("oversized dimension value must not be stored")
	}
}
