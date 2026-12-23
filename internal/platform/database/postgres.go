package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/dev-gopi/authcore/internal/platform/config"
)

// Postgres owns the PostgreSQL connection pool.
type Postgres struct {
	pool      *sql.DB
	closeOnce sync.Once
	closeErr  error
}

// OpenPostgres creates the API PostgreSQL pool.
func OpenPostgres(
	ctx context.Context,
	cfg config.DatabaseConfig,
) (*Postgres, error) {
	return OpenPostgresWithApplicationName(ctx, cfg, "authcore-api")
}

// OpenPostgresWithApplicationName creates a PostgreSQL pool with an explicit
// connection application name.
func OpenPostgresWithApplicationName(
	ctx context.Context,
	cfg config.DatabaseConfig,
	applicationName string,
) (*Postgres, error) {
	if err := validatePostgresApplicationName(applicationName); err != nil {
		return nil, err
	}
	if ctx == nil {
		return nil, errors.New("PostgreSQL initialization context is required")
	}

	pgxConfig, err := buildPGXConfig(cfg)
	if err != nil {
		return nil, err
	}

	pgxConfig.RuntimeParams["application_name"] = applicationName

	pool := stdlib.OpenDB(*pgxConfig)

	pool.SetMaxOpenConns(cfg.MaxOpenConnections)
	pool.SetMaxIdleConns(cfg.MaxIdleConnections)
	pool.SetConnMaxLifetime(cfg.ConnectionMaxLifetime)
	pool.SetConnMaxIdleTime(cfg.ConnectionMaxIdleTime)

	postgres := &Postgres{
		pool: pool,
	}

	pingContext, cancel := context.WithTimeout(
		ctx,
		cfg.ConnectionTimeout,
	)
	defer cancel()

	if err := postgres.Ping(pingContext); err != nil {
		_ = postgres.Close()
		return nil, fmt.Errorf("initialize PostgreSQL connection pool: %w", err)
	}

	return postgres, nil
}

// Pool returns the underlying database/sql connection pool.
func (p *Postgres) Pool() *sql.DB {
	if p == nil {
		return nil
	}

	return p.pool
}

// Ping verifies that PostgreSQL is reachable.
func (p *Postgres) Ping(ctx context.Context) error {
	if p == nil || p.pool == nil {
		return errors.New("PostgreSQL connection pool is not initialized")
	}

	if ctx == nil {
		return errors.New("PostgreSQL health-check context is required")
	}

	if err := p.pool.PingContext(ctx); err != nil {
		return fmt.Errorf("ping PostgreSQL: %w", err)
	}

	return nil
}

// Close releases the PostgreSQL connection pool.
// It is safe to call Close more than once.
func (p *Postgres) Close() error {
	if p == nil || p.pool == nil {
		return nil
	}

	p.closeOnce.Do(func() {
		p.closeErr = p.pool.Close()
	})

	return p.closeErr
}

func validatePostgresApplicationName(name string) error {
	if name == "" || len(name) > 63 {
		return errors.New("PostgreSQL application name is invalid")
	}

	for _, character := range name {
		valid := character >= 'a' && character <= 'z' ||
			character >= 'A' && character <= 'Z' ||
			character >= '0' && character <= '9' ||
			character == '-' ||
			character == '_'

		if !valid {
			return errors.New("PostgreSQL application name is invalid")
		}
	}

	return nil
}

func buildPGXConfig(
	cfg config.DatabaseConfig,
) (*pgx.ConnConfig, error) {
	if err := validateDatabaseConfig(cfg); err != nil {
		return nil, err
	}

	connectionURL := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(cfg.User, cfg.Password),
		Host:   net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)),
		Path:   "/" + cfg.Name,
	}

	query := connectionURL.Query()
	query.Set("sslmode", cfg.SSLMode)

	if cfg.SSLMode == "verify-full" {
		query.Set("sslrootcert", cfg.SSLRootCert)
	}

	connectionURL.RawQuery = query.Encode()

	pgxConfig, err := pgx.ParseConfig(connectionURL.String())
	if err != nil {
		// Never include the connection URL in the error.
		return nil, errors.New("invalid PostgreSQL connection configuration")
	}

	pgxConfig.ConnectTimeout = cfg.ConnectionTimeout

	if pgxConfig.RuntimeParams == nil {
		pgxConfig.RuntimeParams = make(map[string]string)
	}

	pgxConfig.RuntimeParams["application_name"] = "authcore-api"

	return pgxConfig, nil
}

func validateDatabaseConfig(cfg config.DatabaseConfig) error {
	if strings.TrimSpace(cfg.Host) == "" {
		return errors.New("PostgreSQL host is required")
	}

	if strings.ContainsAny(cfg.Host, " \t\r\n/") {
		return errors.New("PostgreSQL host is invalid")
	}

	if cfg.Port < 1 || cfg.Port > 65535 {
		return errors.New("PostgreSQL port must be between 1 and 65535")
	}

	if strings.TrimSpace(cfg.Name) == "" {
		return errors.New("PostgreSQL database name is required")
	}

	if strings.TrimSpace(cfg.User) == "" {
		return errors.New("PostgreSQL username is required")
	}

	if strings.TrimSpace(cfg.Password) == "" {
		return errors.New("PostgreSQL password is required")
	}

	if cfg.MaxOpenConnections < 1 {
		return errors.New("PostgreSQL maximum open connections must be positive")
	}

	if cfg.MaxIdleConnections < 0 ||
		cfg.MaxIdleConnections > cfg.MaxOpenConnections {
		return errors.New("PostgreSQL idle connection limit is invalid")
	}

	if cfg.ConnectionTimeout <= 0 {
		return errors.New("PostgreSQL connection timeout must be positive")
	}

	if cfg.ConnectionMaxLifetime <= 0 {
		return errors.New("PostgreSQL maximum connection lifetime must be positive")
	}

	if cfg.ConnectionMaxIdleTime <= 0 {
		return errors.New("PostgreSQL maximum idle connection time must be positive")
	}

	switch cfg.SSLMode {
	case "disable":
	case "verify-full":
		if strings.TrimSpace(cfg.SSLRootCert) == "" {
			return errors.New("PostgreSQL CA certificate path is required for verify-full")
		}
	default:
		return errors.New("PostgreSQL SSL mode must be disable or verify-full")
	}

	return nil
}
