package httptransport

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dev-gopi/authcore/internal/platform/httpserver"
)

func newTestHealthController(t *testing.T, postgres, redis DependencyCheck, timeout time.Duration) HealthController {
	t.Helper()
	controller, err := NewHealthController(postgres, redis, timeout)
	if err != nil {
		t.Fatalf("NewHealthController() error = %v", err)
	}
	return controller
}

func TestNewHealthControllerRejectsMissingDependencies(t *testing.T) {
	check := func(context.Context) error { return nil }
	if _, err := NewHealthController(nil, check, time.Second); err == nil {
		t.Fatal("expected missing PostgreSQL check error")
	}
	if _, err := NewHealthController(check, nil, time.Second); err == nil {
		t.Fatal("expected missing Redis check error")
	}
	if _, err := NewHealthController(check, check, 0); err == nil {
		t.Fatal("expected invalid health timeout error")
	}
}

func TestHealthControllerRegistersRoutes(t *testing.T) {
	check := func(context.Context) error { return nil }
	controller := newTestHealthController(t, check, check, time.Second)
	routes := controller.Routes()
	if len(routes) != 2 {
		t.Fatalf("health route count = %d, want 2", len(routes))
	}
	if routes[0].Pattern != "/health/live" || routes[1].Pattern != "/health/ready" {
		t.Fatalf("unexpected health routes: %q, %q", routes[0].Pattern, routes[1].Pattern)
	}
}

func TestLivenessDoesNotCallDependencies(t *testing.T) {
	var calls atomic.Int32
	check := func(context.Context) error {
		calls.Add(1)
		return errors.New("dependency must not be called")
	}
	controller := newTestHealthController(t, check, check, time.Second)
	router, err := httpserver.NewRouter(controller.Routes()...)
	if err != nil {
		t.Fatalf("create health router: %v", err)
	}

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/health/live", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("liveness status = %d, want %d", response.Code, http.StatusOK)
	}
	if calls.Load() != 0 {
		t.Fatalf("liveness invoked dependency checks %d times", calls.Load())
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}

	var body healthResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode liveness response: %v", err)
	}
	if body.Status != healthStatusAlive || len(body.Checks) != 0 {
		t.Fatalf("unexpected liveness response: %+v", body)
	}
}

func TestReadinessReturnsReadyWhenDependenciesAreHealthy(t *testing.T) {
	check := func(context.Context) error { return nil }
	controller := newTestHealthController(t, check, check, time.Second)
	router, err := httpserver.NewRouter(controller.Routes()...)
	if err != nil {
		t.Fatalf("create health router: %v", err)
	}

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("readiness status = %d, want %d", response.Code, http.StatusOK)
	}

	var body healthResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode readiness response: %v", err)
	}
	if body.Status != healthStatusReady {
		t.Fatalf("readiness status body = %q, want ready", body.Status)
	}
	if body.Checks["postgres"] != dependencyHealthy || body.Checks["redis"] != dependencyHealthy {
		t.Fatalf("unexpected readiness checks: %+v", body.Checks)
	}
}

func TestReadinessReturns503WithoutExposingDependencyErrors(t *testing.T) {
	postgresErr := errors.New("dial tcp 127.0.0.1:5432: connection refused; password=secret")
	controller := newTestHealthController(
		t,
		func(context.Context) error { return postgresErr },
		func(context.Context) error { return nil },
		time.Second,
	)
	router, err := httpserver.NewRouter(controller.Routes()...)
	if err != nil {
		t.Fatalf("create health router: %v", err)
	}

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("readiness status = %d, want %d", response.Code, http.StatusServiceUnavailable)
	}
	body := response.Body.String()
	if strings.Contains(body, postgresErr.Error()) || strings.Contains(body, "secret") {
		t.Fatalf("readiness response disclosed dependency error: %s", body)
	}
	if !strings.Contains(body, `"postgres":"unavailable"`) || !strings.Contains(body, `"redis":"ok"`) {
		t.Fatalf("readiness response does not identify component state: %s", body)
	}
}

func TestReadinessUsesOneSharedBoundedTimeoutAndRunsChecksConcurrently(t *testing.T) {
	var calls atomic.Int32
	blocking := func(ctx context.Context) error {
		calls.Add(1)
		<-ctx.Done()
		return ctx.Err()
	}
	controller := newTestHealthController(t, blocking, blocking, 60*time.Millisecond)
	router, err := httpserver.NewRouter(controller.Routes()...)
	if err != nil {
		t.Fatalf("create health router: %v", err)
	}

	started := time.Now()
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	elapsed := time.Since(started)

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("readiness status = %d, want %d", response.Code, http.StatusServiceUnavailable)
	}
	if calls.Load() != 2 {
		t.Fatalf("dependency check calls = %d, want 2", calls.Load())
	}
	if elapsed > 250*time.Millisecond {
		t.Fatalf("readiness exceeded bounded timeout: %s", elapsed)
	}
}

func TestHealthControllerRejectsUnsupportedMethod(t *testing.T) {
	check := func(context.Context) error { return nil }
	controller := newTestHealthController(t, check, check, time.Second)
	router, err := httpserver.NewRouter(controller.Routes()...)
	if err != nil {
		t.Fatalf("create health router: %v", err)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/health/live", nil))
	if response.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /health/live status = %d, want %d", response.Code, http.StatusMethodNotAllowed)
	}
}
