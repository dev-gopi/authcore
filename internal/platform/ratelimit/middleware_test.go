package ratelimit

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dev-gopi/authcore/internal/platform/cache"
	"github.com/dev-gopi/authcore/internal/platform/httpserver"
)

type fakeStore struct {
	result     cache.RateLimitResult
	err        error
	calls      int
	policy     string
	dimensions []cache.RateLimitDimension
}

func (s *fakeStore) ConsumeRateLimitDimensions(_ context.Context, policy string, dimensions []cache.RateLimitDimension, _ cache.RateLimitKeyRing) (cache.RateLimitResult, error) {
	s.calls++
	s.policy = policy
	s.dimensions = append([]cache.RateLimitDimension(nil), dimensions...)
	return s.result, s.err
}

func testMiddleware(t *testing.T, policy Policy, store Store) (*Middleware, *Metrics) {
	t.Helper()
	registry, err := NewRegistry([]Policy{policy})
	if err != nil {
		t.Fatalf("NewRegistry() error = %v", err)
	}
	keyRing, err := cache.NewRateLimitKeyRing("v1", []cache.RateLimitKeyVersion{{ID: "v1", Secret: []byte(strings.Repeat("k", 32))}})
	if err != nil {
		t.Fatalf("NewRateLimitKeyRing() error = %v", err)
	}
	metrics := NewMetrics()
	middleware, err := NewMiddleware(store, keyRing, registry, slog.New(slog.NewTextHandler(io.Discard, nil)), metrics, nil)
	if err != nil {
		t.Fatalf("NewMiddleware() error = %v", err)
	}
	return middleware, metrics
}

func testPolicy(mode FailureMode) Policy {
	return Policy{
		Name: "test-policy", FailureMode: mode,
		Dimensions: []DimensionPolicy{{
			Dimension: DimensionIP,
			Rule:      cache.RateLimitRule{Requests: 10, Window: time.Minute, Burst: 5}, Required: true,
		}},
	}
}

func TestMiddlewareAllowsRequestAndSetsHeaders(t *testing.T) {
	store := &fakeStore{result: cache.RateLimitResult{Allowed: true, Remaining: 4, Limit: 5, PolicyWindow: time.Minute}}
	middleware, metrics := testMiddleware(t, testPolicy(FailClosed), store)
	rateMiddleware, err := middleware.ForPolicy("test-policy")
	if err != nil {
		t.Fatal(err)
	}
	called := false
	handler := rateMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	}))
	request := httptest.NewRequest(http.MethodGet, "/resource", nil)
	request.RemoteAddr = "192.0.2.8:1234"
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if !called || response.Code != http.StatusNoContent {
		t.Fatalf("request was not allowed: called=%v status=%d", called, response.Code)
	}
	if response.Header().Get("RateLimit-Policy") != `"test-policy";q=5;w=60` || response.Header().Get("RateLimit") != `"test-policy";a=4` {
		t.Fatalf("unexpected rate limit headers: %v", response.Header())
	}
	if store.calls != 1 || store.policy != "test-policy" || len(store.dimensions) != 1 || store.dimensions[0].Identifier != "192.0.2.8" {
		t.Fatalf("unexpected store call: %+v", store)
	}
	if metrics.Snapshot()["test-policy:allowed"] != 1 {
		t.Fatalf("unexpected metrics: %+v", metrics.Snapshot())
	}
}

func TestMiddlewareReturns429AndRetryAfter(t *testing.T) {
	store := &fakeStore{result: cache.RateLimitResult{Allowed: false, Remaining: 0, Limit: 5, RetryAfter: 2500 * time.Millisecond, PolicyWindow: time.Minute}}
	middleware, _ := testMiddleware(t, testPolicy(FailClosed), store)
	rateMiddleware, _ := middleware.ForPolicy("test-policy")
	called := false
	handler := rateMiddleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "192.0.2.8:1234"
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if called || response.Code != http.StatusTooManyRequests {
		t.Fatalf("expected rejection: called=%v status=%d", called, response.Code)
	}
	if response.Header().Get("Retry-After") != "3" {
		t.Fatalf("Retry-After = %q, want 3", response.Header().Get("Retry-After"))
	}
	if response.Header().Get("RateLimit-Policy") != `"test-policy";q=5;w=60` || response.Header().Get("RateLimit") != `"test-policy";a=0;w=3` {
		t.Fatalf("unexpected throttled rate limit headers: %v", response.Header())
	}
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("rate-limit response must not be cached")
	}
	if !strings.Contains(response.Body.String(), `"rate_limit_exceeded"`) {
		t.Fatalf("unexpected error response: %s", response.Body.String())
	}
}

func TestMiddlewareFailsClosedWith503OnBackendError(t *testing.T) {
	store := &fakeStore{err: errors.New("redis unavailable")}
	middleware, _ := testMiddleware(t, testPolicy(FailClosed), store)
	rateMiddleware, _ := middleware.ForPolicy("test-policy")
	called := false
	handler := rateMiddleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "192.0.2.8:1234"
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if called || response.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected fail-closed 503: called=%v status=%d", called, response.Code)
	}
	if !strings.Contains(response.Body.String(), `"rate_limit_unavailable"`) {
		t.Fatalf("unexpected response: %s", response.Body.String())
	}
}

func TestMiddlewareFailsOpenOnBackendError(t *testing.T) {
	store := &fakeStore{err: errors.New("redis unavailable")}
	middleware, _ := testMiddleware(t, testPolicy(FailOpen), store)
	rateMiddleware, _ := middleware.ForPolicy("test-policy")
	called := false
	handler := rateMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	}))
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "192.0.2.8:1234"
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if !called || response.Code != http.StatusNoContent {
		t.Fatalf("expected fail-open request: called=%v status=%d", called, response.Code)
	}
}

func TestMiddlewareFailsClosedWhenRequiredIdentityIsMissing(t *testing.T) {
	policy := testPolicy(FailClosed)
	policy.Dimensions = append(policy.Dimensions, DimensionPolicy{
		Dimension: DimensionIdentity,
		Rule:      cache.RateLimitRule{Requests: 5, Window: time.Minute, Burst: 2},
		Required:  true,
	})
	store := &fakeStore{result: cache.RateLimitResult{Allowed: true}}
	middleware, _ := testMiddleware(t, policy, store)
	rateMiddleware, _ := middleware.ForPolicy("test-policy")
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "192.0.2.8:1234"
	rateMiddleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("handler must not run") })).ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable || store.calls != 0 {
		t.Fatalf("status=%d store calls=%d", response.Code, store.calls)
	}
}

func TestRouteMiddlewareOrderAllowsAuthenticationContext(t *testing.T) {
	policy := testPolicy(FailClosed)
	policy.Dimensions = append(policy.Dimensions, DimensionPolicy{
		Dimension: DimensionIdentity,
		Rule:      cache.RateLimitRule{Requests: 5, Window: time.Minute, Burst: 2}, Required: true,
	})
	store := &fakeStore{result: cache.RateLimitResult{Allowed: true}}
	middleware, _ := testMiddleware(t, policy, store)
	rateMiddleware, _ := middleware.ForPolicy("test-policy")
	authentication := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(WithIdentity(r.Context(), "person@example.test")))
		})
	}
	router, err := httpserver.NewRouter(httpserver.Route{
		Method: http.MethodGet, Pattern: "/protected", Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }),
		Middleware: []httpserver.Middleware{authentication, rateMiddleware},
	})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodGet, "/protected", nil)
	request.RemoteAddr = "192.0.2.8:1234"
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, body=%s", response.Code, response.Body.String())
	}
	foundIdentity := false
	for _, dimension := range store.dimensions {
		if dimension.Name == string(DimensionIdentity) && dimension.Identifier == "person@example.test" {
			foundIdentity = true
		}
	}
	if !foundIdentity {
		t.Fatalf("auth context was not passed to limiter: %+v", store.dimensions)
	}
}

func TestMiddlewareRejectsUnknownPolicy(t *testing.T) {
	store := &fakeStore{}
	middleware, _ := testMiddleware(t, testPolicy(FailClosed), store)
	if _, err := middleware.ForPolicy("not-registered"); err == nil {
		t.Fatal("expected unknown policy error")
	}
}

func TestMiddlewareAddsRequestIDTo429Response(t *testing.T) {
	store := &fakeStore{result: cache.RateLimitResult{Allowed: false, RetryAfter: time.Second}}
	middleware, _ := testMiddleware(t, testPolicy(FailClosed), store)
	rateMiddleware, _ := middleware.ForPolicy("test-policy")
	router, err := httpserver.NewRouter(httpserver.Route{
		Method: http.MethodGet, Pattern: "/limited", Handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}),
		Middleware: []httpserver.Middleware{rateMiddleware},
	})
	if err != nil {
		t.Fatal(err)
	}
	handler := httpserver.RequestIDMiddleware(router)
	request := httptest.NewRequest(http.MethodGet, "/limited", nil)
	request.RemoteAddr = "192.0.2.8:1234"
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusTooManyRequests || response.Header().Get(httpserver.RequestIDHeader) == "" {
		t.Fatalf("status=%d request-id=%q", response.Code, response.Header().Get(httpserver.RequestIDHeader))
	}
}
