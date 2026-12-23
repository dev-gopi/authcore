package config

import (
	"fmt"
	"os"
	"strings"
)

// LoadMigratorDatabase loads only the PostgreSQL configuration required
// by the dedicated migration executable.
//
// It deliberately does not require application database credentials,
// Redis credentials, or HTTP server configuration.
func LoadMigratorDatabase() (DatabaseConfig, error) {
	return loadMigratorDatabase(os.LookupEnv)
}

func loadMigratorDatabase(lookup environmentLookup) (DatabaseConfig, error) {
	var cfg DatabaseConfig
	var err error

	cfg.Host = getString(
		lookup,
		"AUTHCORE_DATABASE_HOST",
		"127.0.0.1",
	)

	if strings.TrimSpace(cfg.Host) == "" ||
		strings.TrimSpace(cfg.Host) != cfg.Host ||
		strings.ContainsAny(cfg.Host, " \t\r\n/") {
		return cfg, fmt.Errorf("AUTHCORE_DATABASE_HOST is invalid")
	}

	defaultPort := getString(lookup, "POSTGRES_PORT", "15432")

	cfg.Port, err = getInt(
		lookup,
		"AUTHCORE_DATABASE_PORT",
		defaultPort,
	)
	if err != nil {
		return cfg, err
	}

	if cfg.Port < 1 || cfg.Port > 65535 {
		return cfg, fmt.Errorf(
			"AUTHCORE_DATABASE_PORT must be between 1 and 65535",
		)
	}

	defaultDatabase := getString(lookup, "POSTGRES_DB", "authcore")

	cfg.Name = getString(
		lookup,
		"AUTHCORE_DATABASE_NAME",
		defaultDatabase,
	)

	if strings.TrimSpace(cfg.Name) == "" {
		return cfg, fmt.Errorf("AUTHCORE_DATABASE_NAME is required")
	}

	cfg.User, err = required(lookup, "AUTHCORE_MIGRATOR_USER")
	if err != nil {
		return cfg, err
	}

	cfg.Password, err = required(lookup, "AUTHCORE_MIGRATOR_PASSWORD")
	if err != nil {
		return cfg, err
	}

	environment := getString(
		lookup,
		"AUTHCORE_ENV",
		"development",
	)

	switch environment {
	case "development", "test", "production":
	default:
		return cfg, fmt.Errorf(
			"AUTHCORE_ENV must be development, test or production",
		)
	}

	cfg.MaxOpenConnections = 1
	cfg.MaxIdleConnections = 1

	cfg.ConnectionTimeout, err = getDuration(
		lookup,
		"AUTHCORE_DATABASE_CONNECTION_TIMEOUT",
		"5s",
	)
	if err != nil {
		return cfg, err
	}

	cfg.ConnectionMaxLifetime, err = getDuration(
		lookup,
		"AUTHCORE_DATABASE_CONNECTION_MAX_LIFETIME",
		"30m",
	)
	if err != nil {
		return cfg, err
	}

	cfg.ConnectionMaxIdleTime, err = getDuration(
		lookup,
		"AUTHCORE_DATABASE_CONNECTION_MAX_IDLE_TIME",
		"5m",
	)
	if err != nil {
		return cfg, err
	}

	defaultSSLMode := "disable"
	if environment == "production" {
		defaultSSLMode = "verify-full"
	}

	cfg.SSLMode = getString(
		lookup,
		"AUTHCORE_DATABASE_SSL_MODE",
		defaultSSLMode,
	)

	switch cfg.SSLMode {
	case "disable", "verify-full":
	default:
		return cfg, fmt.Errorf(
			"AUTHCORE_DATABASE_SSL_MODE must be disable or verify-full",
		)
	}

	if environment == "production" && cfg.SSLMode != "verify-full" {
		return cfg, fmt.Errorf(
			"production requires AUTHCORE_DATABASE_SSL_MODE=verify-full",
		)
	}

	cfg.SSLRootCert = getString(
		lookup,
		"AUTHCORE_DATABASE_SSL_ROOT_CERT",
		"",
	)

	if cfg.SSLMode == "verify-full" && cfg.SSLRootCert == "" {
		return cfg, fmt.Errorf(
			"AUTHCORE_DATABASE_SSL_ROOT_CERT is required when SSL mode is verify-full",
		)
	}

	return cfg, nil
}
