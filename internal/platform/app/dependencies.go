package app

import (
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"github.com/dev-gopi/authcore/internal/platform/cache"
	"github.com/dev-gopi/authcore/internal/platform/config"
	"github.com/dev-gopi/authcore/internal/platform/ratelimit"
)

// Dependencies contains the infrastructure required by the application.
// The composition root owns the lifecycle of the infrastructure clients.
type Dependencies struct {
	Config      config.Config
	Logger      *slog.Logger
	Database    *sql.DB
	Redis       *cache.Redis
	RateLimiter *ratelimit.Middleware
}

func NewDependencies(
	cfg config.Config,
	logger *slog.Logger,
	database *sql.DB,
	redis *cache.Redis,
) (*Dependencies, error) {
	if logger == nil {
		return nil, errors.New("application logger is required")
	}

	if database == nil {
		return nil, errors.New("application database connection is required")
	}

	if redis == nil {
		return nil, errors.New("application Redis client is required")
	}

	if cfg.Environment == "" {
		return nil, errors.New("application environment is required")
	}

	if cfg.Server.Address == "" {
		return nil, errors.New("HTTP server address is required")
	}

	if cfg.Server.ReadTimeout <= 0 {
		return nil, errors.New("HTTP read timeout must be positive")
	}

	if cfg.Server.WriteTimeout <= 0 {
		return nil, errors.New("HTTP write timeout must be positive")
	}

	if cfg.Server.ShutdownTimeout <= 0 {
		return nil, errors.New("HTTP shutdown timeout must be positive")
	}

	if cfg.Health.CheckTimeout < 100*time.Millisecond || cfg.Health.CheckTimeout > 10*time.Second {
		return nil, errors.New("health check timeout must be between 100ms and 10s")
	}

	if cfg.Database.User == "" || cfg.Database.Password == "" {
		return nil, errors.New("database credentials are required")
	}

	if cfg.Redis.Password == "" {
		return nil, errors.New("Redis credentials are required")
	}

	rateLimitKeys := make([]cache.RateLimitKeyVersion, 0, len(cfg.RateLimit.HMACKeys))
	for _, key := range cfg.RateLimit.HMACKeys {
		rateLimitKeys = append(rateLimitKeys, cache.RateLimitKeyVersion{
			ID: key.ID, Secret: key.Secret,
		})
	}
	keyRing, err := cache.NewRateLimitKeyRing(
		cfg.RateLimit.HMACActiveKeyID,
		rateLimitKeys,
	)
	if err != nil {
		return nil, err
	}
	policies := ratelimit.DefaultPolicies()
	if cfg.RateLimit.PolicyFile != "" {
		policies, err = ratelimit.LoadPoliciesFromFile(cfg.RateLimit.PolicyFile)
		if err != nil {
			return nil, err
		}
	}
	registry, err := ratelimit.NewRegistry(policies)
	if err != nil {
		return nil, err
	}
	limiter, err := ratelimit.NewMiddleware(
		redis,
		keyRing,
		registry,
		logger,
		nil,
		cfg.RateLimit.TrustedProxies,
	)
	if err != nil {
		return nil, err
	}

	return &Dependencies{
		Config:      cfg,
		Logger:      logger,
		Database:    database,
		Redis:       redis,
		RateLimiter: limiter,
	}, nil
}
