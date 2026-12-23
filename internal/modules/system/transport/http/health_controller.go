package httptransport

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/dev-gopi/authcore/internal/platform/httpserver"
)

const (
	healthServiceName    = "authcore-api"
	healthStatusAlive    = "alive"
	healthStatusReady    = "ready"
	healthStatusNotReady = "not_ready"
	dependencyHealthy    = "ok"
	dependencyDown       = "unavailable"
)

// DependencyCheck verifies that one required runtime dependency can serve a
// bounded, read-only health request. Implementations must honor the context.
type DependencyCheck func(context.Context) error

// HealthController exposes liveness and readiness endpoints. Liveness never
// checks dependencies; readiness checks all required dependencies concurrently.
type HealthController struct {
	postgresCheck DependencyCheck
	redisCheck    DependencyCheck
	checkTimeout  time.Duration
}

type healthResponse struct {
	Service string            `json:"service"`
	Status  string            `json:"status"`
	Checks  map[string]string `json:"checks,omitempty"`
}

// NewHealthController creates a health controller with required dependency
// probes and one shared timeout for each readiness request.
func NewHealthController(
	postgresCheck DependencyCheck,
	redisCheck DependencyCheck,
	checkTimeout time.Duration,
) (HealthController, error) {
	if postgresCheck == nil {
		return HealthController{}, errors.New("PostgreSQL health check is required")
	}
	if redisCheck == nil {
		return HealthController{}, errors.New("Redis health check is required")
	}
	if checkTimeout <= 0 {
		return HealthController{}, errors.New("health check timeout must be positive")
	}

	return HealthController{
		postgresCheck: postgresCheck,
		redisCheck:    redisCheck,
		checkTimeout:  checkTimeout,
	}, nil
}

// Routes returns health routes owned by the system module.
func (c HealthController) Routes() []httpserver.Route {
	return []httpserver.Route{
		{
			Method:  http.MethodGet,
			Pattern: "/health/live",
			Handler: http.HandlerFunc(c.GetLiveness),
		},
		{
			Method:  http.MethodGet,
			Pattern: "/health/ready",
			Handler: http.HandlerFunc(c.GetReadiness),
		},
	}
}

// GetLiveness reports only whether the API process can handle an HTTP request.
// It intentionally does not touch PostgreSQL or Redis.
func (c HealthController) GetLiveness(w http.ResponseWriter, _ *http.Request) {
	writeHealthResponse(w, http.StatusOK, healthResponse{
		Service: healthServiceName,
		Status:  healthStatusAlive,
	})
}

// GetReadiness reports ready only when both required dependencies respond.
// Dependency errors are intentionally not returned to callers.
func (c HealthController) GetReadiness(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), c.checkTimeout)
	defer cancel()

	type checkResult struct {
		name string
		err  error
	}

	results := make(chan checkResult, 2)
	go func() {
		results <- checkResult{name: "postgres", err: c.postgresCheck(ctx)}
	}()
	go func() {
		results <- checkResult{name: "redis", err: c.redisCheck(ctx)}
	}()

	checks := map[string]string{
		"postgres": dependencyDown,
		"redis":    dependencyDown,
	}

	remaining := 2
	for remaining > 0 {
		select {
		case result := <-results:
			remaining--
			if result.err == nil && ctx.Err() == nil {
				checks[result.name] = dependencyHealthy
			}
		case <-ctx.Done():
			// Any dependency that has not completed by the shared deadline
			// remains unavailable. The bounded channel prevents late probe
			// results from blocking their goroutines.
			remaining = 0
		}
	}

	statusCode := http.StatusOK
	status := healthStatusReady
	if checks["postgres"] != dependencyHealthy || checks["redis"] != dependencyHealthy {
		statusCode = http.StatusServiceUnavailable
		status = healthStatusNotReady
	}

	writeHealthResponse(w, statusCode, healthResponse{
		Service: healthServiceName,
		Status:  status,
		Checks:  checks,
	})
}

func writeHealthResponse(w http.ResponseWriter, statusCode int, response healthResponse) {
	payload, err := json.Marshal(response)
	if err != nil {
		// healthResponse contains only strings and a string map; this is a
		// defensive fallback that must not disclose the encoding error.
		http.Error(w, "health response unavailable", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(statusCode)
	_, _ = w.Write(append(payload, '\n'))
}
