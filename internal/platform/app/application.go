package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	systemhttp "github.com/dev-gopi/authcore/internal/modules/system/transport/http"
	"github.com/dev-gopi/authcore/internal/platform/httpserver"
)

type Application struct {
	server          *httpserver.Server
	dependencies    *Dependencies
	shutdownTimeout time.Duration
}

func New(dependencies *Dependencies) (*Application, error) {
	if dependencies == nil {
		return nil, errors.New("application dependencies are required")
	}

	if dependencies.Logger == nil {
		return nil, errors.New("application logger is required")
	}

	if dependencies.Database == nil {
		return nil, errors.New("application database connection is required")
	}

	if dependencies.Redis == nil {
		return nil, errors.New("application Redis client is required")
	}

	// Register status and dependency-aware health routes owned by the system module.
	statusController := systemhttp.NewStatusController()
	healthController, err := systemhttp.NewHealthController(
		dependencies.Database.PingContext,
		dependencies.Redis.Ping,
		dependencies.Config.Health.CheckTimeout,
	)
	if err != nil {
		return nil, fmt.Errorf("create health controller: %w", err)
	}

	routes := append(statusController.Routes(), healthController.Routes()...)
	router, err := httpserver.NewRouter(routes...)
	if err != nil {
		return nil, fmt.Errorf("create HTTP router: %w", err)
	}

	recoveryMiddleware, err := httpserver.NewRecoveryMiddleware(
		dependencies.Logger,
	)
	if err != nil {
		return nil, err
	}

	bodyLimitMiddleware, err := httpserver.NewRequestBodyLimitMiddleware(
		dependencies.Config.Server.MaxBodyBytes,
	)
	if err != nil {
		return nil, err
	}

	requestLoggingMiddleware, err := httpserver.NewRequestLoggingMiddleware(
		dependencies.Logger,
	)
	if err != nil {
		return nil, err
	}

	// Middleware order is intentional:
	// request ID -> logging -> security headers -> recovery
	// -> body limit -> router.
	handler := requestLoggingMiddleware(
		httpserver.SecurityHeadersMiddleware(
			recoveryMiddleware(
				bodyLimitMiddleware(router),
			),
		),
	)

	server, err := httpserver.New(
		dependencies.Config.Server,
		handler,
	)
	if err != nil {
		return nil, err
	}

	return &Application{
		server:          server,
		dependencies:    dependencies,
		shutdownTimeout: dependencies.Config.Server.ShutdownTimeout,
	}, nil
}

func (a *Application) Run(ctx context.Context) error {
	if a == nil || a.dependencies == nil {
		return errors.New("application is not initialized")
	}

	a.dependencies.Logger.Info(
		"Starting AuthCore API",
		"environment", a.dependencies.Config.Environment,
		"address", a.dependencies.Config.Server.Address,
	)

	return a.server.Run(
		ctx,
		a.shutdownTimeout,
		a.dependencies.Logger,
	)
}
