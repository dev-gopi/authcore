package httptransport

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/dev-gopi/authcore/internal/platform/cache"
	"github.com/dev-gopi/authcore/internal/platform/config"
	"github.com/dev-gopi/authcore/internal/platform/database"
	"github.com/dev-gopi/authcore/internal/platform/httpserver"
)

func TestHealthEndpointsIntegration(t *testing.T) {
	if os.Getenv("AUTHCORE_RUN_HEALTH_INTEGRATION") != "1" {
		t.Skip("set AUTHCORE_RUN_HEALTH_INTEGRATION=1 to enable")
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("load application configuration: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	postgres, err := database.OpenPostgres(ctx, cfg.Database)
	if err != nil {
		t.Fatalf("open PostgreSQL: %v", err)
	}
	defer func() {
		if err := postgres.Close(); err != nil {
			t.Errorf("close PostgreSQL: %v", err)
		}
	}()

	redis, err := cache.OpenRedis(ctx, cfg.Redis, cfg.Environment)
	if err != nil {
		t.Fatalf("open Redis: %v", err)
	}
	defer func() {
		if err := redis.Close(); err != nil {
			t.Errorf("close Redis: %v", err)
		}
	}()

	controller, err := NewHealthController(postgres.Ping, redis.Ping, cfg.Health.CheckTimeout)
	if err != nil {
		t.Fatalf("create health controller: %v", err)
	}
	router, err := httpserver.NewRouter(controller.Routes()...)
	if err != nil {
		t.Fatalf("create health router: %v", err)
	}

	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("readiness status = %d, want %d; body=%s", response.Code, http.StatusOK, response.Body.String())
	}

	var body healthResponse
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode readiness response: %v", err)
	}
	if body.Status != healthStatusReady || body.Checks["postgres"] != dependencyHealthy || body.Checks["redis"] != dependencyHealthy {
		t.Fatalf("unexpected readiness response: %+v", body)
	}
	t.Log("PostgreSQL and Redis readiness verified through HTTP health endpoint")
}
