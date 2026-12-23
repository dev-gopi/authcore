package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/dev-gopi/authcore/internal/platform/app"
	"github.com/dev-gopi/authcore/internal/platform/cache"
	"github.com/dev-gopi/authcore/internal/platform/config"
	"github.com/dev-gopi/authcore/internal/platform/database"
	authlogger "github.com/dev-gopi/authcore/internal/platform/logger"
)

func main() {
	if err := run(); err != nil {
		slog.Error(
			"AuthCore API terminated with an error",
			"error", err,
		)

		os.Exit(1)
	}
}

func run() (runErr error) {
	// Load and validate environment configuration.
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	// Create the centralized, redacting application logger.
	applicationLogger, err := authlogger.New(
		cfg.Logging,
		os.Stdout,
	)
	if err != nil {
		return err
	}

	slog.SetDefault(applicationLogger)

	// Establish signal handling before infrastructure initialization.
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	// Initialize PostgreSQL using a bounded startup context.
	databaseStartupContext, cancelDatabaseStartup := context.WithTimeout(
		ctx,
		cfg.Database.ConnectionTimeout,
	)

	postgres, err := database.OpenPostgres(
		databaseStartupContext,
		cfg.Database,
	)

	cancelDatabaseStartup()

	if err != nil {
		return fmt.Errorf("initialize PostgreSQL: %w", err)
	}

	// PostgreSQL remains open until application shutdown.
	defer func() {
		if closeErr := postgres.Close(); closeErr != nil {
			runErr = errors.Join(
				runErr,
				fmt.Errorf("close PostgreSQL connection pool: %w", closeErr),
			)
			return
		}

		applicationLogger.Info("PostgreSQL connection pool closed")
	}()

	// Initialize Redis using its own bounded startup context.
	redisStartupContext, cancelRedisStartup := context.WithTimeout(
		ctx,
		cfg.Redis.DialTimeout,
	)

	redisStore, err := cache.OpenRedis(
		redisStartupContext,
		cfg.Redis,
		cfg.Environment,
	)

	cancelRedisStartup()

	if err != nil {
		return fmt.Errorf("initialize Redis: %w", err)
	}

	// Redis closes before PostgreSQL because deferred calls execute
	// in last-in, first-out order.
	defer func() {
		if closeErr := redisStore.Close(); closeErr != nil {
			runErr = errors.Join(
				runErr,
				fmt.Errorf("close Redis connection pool: %w", closeErr),
			)
			return
		}

		applicationLogger.Info("Redis connection pool closed")
	}()

	applicationLogger.Info(
		"Infrastructure connections initialized",
		"postgres_address", cfg.Database.Host,
		"redis_address", cfg.Redis.Address,
	)

	// Inject both verified infrastructure clients.
	dependencies, err := app.NewDependencies(
		cfg,
		applicationLogger,
		postgres.Pool(),
		redisStore,
	)
	if err != nil {
		return err
	}

	application, err := app.New(dependencies)
	if err != nil {
		return err
	}

	// HTTP graceful shutdown completes before the infrastructure
	// cleanup functions above execute.
	return application.Run(ctx)
}
