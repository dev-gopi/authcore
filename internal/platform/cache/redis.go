package cache

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"

	// "time"

	redisclient "github.com/redis/go-redis/v9"

	"github.com/dev-gopi/authcore/internal/platform/config"
)

// Redis owns a standalone Redis client and its connection pool.
type Redis struct {
	client    *redisclient.Client
	keyPrefix string

	closeOnce sync.Once
	closeErr  error
}

// OpenRedis creates a Redis client, configures its connection pool,
// and verifies connectivity before returning it.
func OpenRedis(
	ctx context.Context,
	cfg config.RedisConfig,
	environment string,
) (*Redis, error) {
	if ctx == nil {
		return nil, errors.New("Redis initialization context is required")
	}

	options, err := buildRedisOptions(cfg)
	if err != nil {
		return nil, err
	}

	client := redisclient.NewClient(options)

	instance, err := NewRedis(client, cfg.KeyPrefix, environment)
	if err != nil {
		_ = client.Close()
		return nil, err
	}

	pingContext, cancel := context.WithTimeout(ctx, cfg.DialTimeout)
	defer cancel()

	if err := instance.Ping(pingContext); err != nil {
		_ = instance.Close()
		return nil, fmt.Errorf("initialize Redis connection: %w", err)
	}

	return instance, nil
}

// NewRedis wraps an already configured Redis client.
//
// Ownership of the client transfers to the returned Redis adapter.
// The adapter is responsible for closing it.
func NewRedis(
	client *redisclient.Client,
	basePrefix string,
	environment string,
) (*Redis, error) {
	if client == nil {
		return nil, errors.New("Redis client is required")
	}

	keyPrefix, err := environmentKeyPrefix(basePrefix, environment)
	if err != nil {
		return nil, err
	}

	return &Redis{
		client:    client,
		keyPrefix: keyPrefix,
	}, nil
}

// PoolStats exposes connection-pool metrics without exposing Redis commands.
func (r *Redis) PoolStats() *redisclient.PoolStats {
	if r == nil || r.client == nil {
		return nil
	}

	return r.client.PoolStats()
}

// KeyPrefix returns the configured application key prefix.
func (r *Redis) KeyPrefix() string {
	if r == nil {
		return ""
	}

	return r.keyPrefix
}

// Ping verifies Redis connectivity.
func (r *Redis) Ping(ctx context.Context) error {
	if r == nil || r.client == nil {
		return errors.New("Redis client is not initialized")
	}

	if ctx == nil {
		return errors.New("Redis health-check context is required")
	}

	if err := r.client.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("ping Redis: %w", err)
	}

	return nil
}

// Close releases the Redis connection pool.
// Repeated calls are safe.
func (r *Redis) Close() error {
	if r == nil || r.client == nil {
		return nil
	}

	r.closeOnce.Do(func() {
		r.closeErr = r.client.Close()
	})

	return r.closeErr
}

func buildRedisOptions(cfg config.RedisConfig) (*redisclient.Options, error) {
	if err := validateRedisConfig(cfg); err != nil {
		return nil, err
	}

	options := &redisclient.Options{
		Addr:                  cfg.Address,
		Password:              cfg.Password,
		DialTimeout:           cfg.DialTimeout,
		ReadTimeout:           cfg.ReadTimeout,
		WriteTimeout:          cfg.WriteTimeout,
		PoolTimeout:           cfg.PoolTimeout,
		PoolSize:              cfg.PoolSize,
		MinIdleConns:          cfg.MinIdleConnections,
		MaxIdleConns:          cfg.MaxIdleConnections,
		MaxActiveConns:        cfg.PoolSize,
		ConnMaxIdleTime:       cfg.ConnectionMaxIdleTime,
		ContextTimeoutEnabled: true,
	}

	if cfg.TLSMode == "verify-full" {
		tlsConfig, err := buildRedisTLSConfig(cfg)
		if err != nil {
			return nil, err
		}

		options.TLSConfig = tlsConfig
	}

	return options, nil
}

func validateRedisConfig(cfg config.RedisConfig) error {
	host, portText, err := net.SplitHostPort(cfg.Address)
	if err != nil || host == "" {
		return errors.New("Redis address must be a valid host:port address")
	}

	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return errors.New("Redis address must contain a valid port")
	}

	if strings.TrimSpace(cfg.Password) == "" {
		return errors.New("Redis password is required")
	}

	if strings.TrimSpace(cfg.KeyPrefix) == "" {
		return errors.New("Redis key prefix is required")
	}

	if cfg.DialTimeout <= 0 {
		return errors.New("Redis dial timeout must be positive")
	}

	if cfg.ReadTimeout <= 0 {
		return errors.New("Redis read timeout must be positive")
	}

	if cfg.WriteTimeout <= 0 {
		return errors.New("Redis write timeout must be positive")
	}

	if cfg.PoolTimeout <= 0 {
		return errors.New("Redis pool timeout must be positive")
	}

	if cfg.PoolSize < 1 {
		return errors.New("Redis pool size must be positive")
	}

	if cfg.MinIdleConnections < 0 ||
		cfg.MaxIdleConnections < 0 ||
		cfg.MinIdleConnections > cfg.MaxIdleConnections ||
		cfg.MaxIdleConnections > cfg.PoolSize {
		return errors.New("Redis connection pool settings are invalid")
	}

	if cfg.ConnectionMaxIdleTime <= 0 {
		return errors.New("Redis maximum idle time must be positive")
	}

	switch cfg.TLSMode {
	case "disable":
	case "verify-full":
		if strings.TrimSpace(cfg.TLSRootCert) == "" {
			return errors.New("Redis CA certificate path is required for verify-full")
		}
	default:
		return errors.New("Redis TLS mode must be disable or verify-full")
	}

	return nil
}

func buildRedisTLSConfig(cfg config.RedisConfig) (*tls.Config, error) {
	host, _, err := net.SplitHostPort(cfg.Address)
	if err != nil || host == "" {
		return nil, errors.New("invalid Redis TLS server address")
	}

	certificatePEM, err := os.ReadFile(cfg.TLSRootCert)
	if err != nil {
		return nil, fmt.Errorf("read Redis CA certificate: %w", err)
	}

	roots, err := x509.SystemCertPool()
	if err != nil {
		return nil, fmt.Errorf("load system certificate pool: %w", err)
	}

	if roots == nil {
		roots = x509.NewCertPool()
	}

	if ok := roots.AppendCertsFromPEM(certificatePEM); !ok {
		return nil, errors.New("Redis CA certificate contains no valid certificates")
	}

	return &tls.Config{
		MinVersion: tls.VersionTLS12,
		RootCAs:    roots,
		ServerName: host,
	}, nil
}
