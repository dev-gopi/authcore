package config

import (
	"strings"
	"testing"
	"time"
)

func migrationEnvironment(values map[string]string) environmentLookup {
	return func(key string) (string, bool) {
		value, exists := values[key]
		return value, exists
	}
}

func TestLoadMigratorDatabase(t *testing.T) {
	values := map[string]string{
		"AUTHCORE_MIGRATOR_USER":     "authcore_migrator",
		"AUTHCORE_MIGRATOR_PASSWORD": "migration-test-secret",
		"POSTGRES_DB":                "authcore",
		"POSTGRES_PORT":              "15432",
	}

	cfg, err := loadMigratorDatabase(migrationEnvironment(values))
	if err != nil {
		t.Fatalf("loadMigratorDatabase() error = %v", err)
	}

	if cfg.User != "authcore_migrator" {
		t.Errorf("user = %q", cfg.User)
	}

	if cfg.Name != "authcore" {
		t.Errorf("database = %q", cfg.Name)
	}

	if cfg.Port != 15432 {
		t.Errorf("port = %d", cfg.Port)
	}

	if cfg.MaxOpenConnections != 1 {
		t.Errorf("maximum open connections = %d, want 1", cfg.MaxOpenConnections)
	}

	if cfg.MaxIdleConnections != 1 {
		t.Errorf("maximum idle connections = %d, want 1", cfg.MaxIdleConnections)
	}

	if cfg.SSLMode != "disable" {
		t.Errorf("SSL mode = %q, want disable", cfg.SSLMode)
	}

	if cfg.Password != "migration-test-secret" {
		t.Error("migration password was not preserved")
	}
}

func TestLoadMigratorDatabaseDoesNotRequireAPIOrRedisCredentials(t *testing.T) {
	values := map[string]string{
		"AUTHCORE_MIGRATOR_USER":     "authcore_migrator",
		"AUTHCORE_MIGRATOR_PASSWORD": "migration-test-secret",
	}

	_, err := loadMigratorDatabase(migrationEnvironment(values))
	if err != nil {
		t.Fatalf(
			"migration configuration unexpectedly requires API or Redis settings: %v",
			err,
		)
	}
}

func TestLoadMigratorDatabaseRequiresMigratorCredentials(t *testing.T) {
	tests := []struct {
		name   string
		values map[string]string
	}{
		{
			name: "missing username",
			values: map[string]string{
				"AUTHCORE_MIGRATOR_PASSWORD": "secret",
			},
		},
		{
			name: "missing password",
			values: map[string]string{
				"AUTHCORE_MIGRATOR_USER": "authcore_migrator",
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := loadMigratorDatabase(
				migrationEnvironment(test.values),
			)

			if err == nil {
				t.Fatal("expected missing migration credential error")
			}
		})
	}
}

func TestLoadMigratorDatabasePrefersExplicitDatabaseSettings(t *testing.T) {
	values := map[string]string{
		"AUTHCORE_MIGRATOR_USER":     "authcore_migrator",
		"AUTHCORE_MIGRATOR_PASSWORD": "secret",
		"POSTGRES_DB":                "fallback_database",
		"POSTGRES_PORT":              "15432",
		"AUTHCORE_DATABASE_NAME":     "authcore_custom",
		"AUTHCORE_DATABASE_PORT":     "25432",
	}

	cfg, err := loadMigratorDatabase(migrationEnvironment(values))
	if err != nil {
		t.Fatalf("loadMigratorDatabase() error = %v", err)
	}

	if cfg.Name != "authcore_custom" {
		t.Errorf("database = %q, want authcore_custom", cfg.Name)
	}

	if cfg.Port != 25432 {
		t.Errorf("port = %d, want 25432", cfg.Port)
	}
}

func TestLoadMigratorDatabaseProductionRequiresVerifiedTLS(t *testing.T) {
	values := map[string]string{
		"AUTHCORE_MIGRATOR_USER":     "authcore_migrator",
		"AUTHCORE_MIGRATOR_PASSWORD": "secret",
		"AUTHCORE_ENV":               "production",
		"AUTHCORE_DATABASE_SSL_MODE": "disable",
	}

	_, err := loadMigratorDatabase(migrationEnvironment(values))
	if err == nil {
		t.Fatal("expected production TLS validation error")
	}

	if !strings.Contains(err.Error(), "production requires") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLoadMigratorDatabaseRequiresCACertificateForVerifiedTLS(t *testing.T) {
	values := map[string]string{
		"AUTHCORE_MIGRATOR_USER":     "authcore_migrator",
		"AUTHCORE_MIGRATOR_PASSWORD": "secret",
		"AUTHCORE_DATABASE_SSL_MODE": "verify-full",
	}

	_, err := loadMigratorDatabase(migrationEnvironment(values))
	if err == nil {
		t.Fatal("expected CA certificate validation error")
	}

	if !strings.Contains(err.Error(), "AUTHCORE_DATABASE_SSL_ROOT_CERT") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLoadMigratorDatabaseRejectsInvalidSettings(t *testing.T) {
	tests := []struct {
		name  string
		key   string
		value string
	}{
		{"invalid port", "AUTHCORE_DATABASE_PORT", "invalid"},
		{"out of range port", "AUTHCORE_DATABASE_PORT", "70000"},
		{"invalid environment", "AUTHCORE_ENV", "staging"},
		{"unsupported SSL mode", "AUTHCORE_DATABASE_SSL_MODE", "prefer"},
		{"invalid host", "AUTHCORE_DATABASE_HOST", "invalid host"},
		{"invalid connection timeout", "AUTHCORE_DATABASE_CONNECTION_TIMEOUT", "-5s"},
		{"invalid connection lifetime", "AUTHCORE_DATABASE_CONNECTION_MAX_LIFETIME", "invalid"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			values := map[string]string{
				"AUTHCORE_MIGRATOR_USER":     "authcore_migrator",
				"AUTHCORE_MIGRATOR_PASSWORD": "secret",
				test.key:                     test.value,
			}

			_, err := loadMigratorDatabase(
				migrationEnvironment(values),
			)

			if err == nil {
				t.Fatal("expected configuration validation error")
			}
		})
	}
}

func TestLoadMigratorDatabaseUsesExpectedTimeoutDefaults(t *testing.T) {
	values := map[string]string{
		"AUTHCORE_MIGRATOR_USER":     "authcore_migrator",
		"AUTHCORE_MIGRATOR_PASSWORD": "secret",
	}

	cfg, err := loadMigratorDatabase(migrationEnvironment(values))
	if err != nil {
		t.Fatal(err)
	}

	if cfg.ConnectionTimeout != 5*time.Second {
		t.Errorf("connection timeout = %s", cfg.ConnectionTimeout)
	}

	if cfg.ConnectionMaxLifetime != 30*time.Minute {
		t.Errorf("connection lifetime = %s", cfg.ConnectionMaxLifetime)
	}

	if cfg.ConnectionMaxIdleTime != 5*time.Minute {
		t.Errorf("connection idle time = %s", cfg.ConnectionMaxIdleTime)
	}
}
