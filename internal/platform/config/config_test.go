package config

import (
	"strings"
	"testing"
	"time"
)

func setValidEnvironment(t *testing.T) {
	t.Helper()

	values := map[string]string{
		"AUTHCORE_ENV": "development",

		"AUTHCORE_SERVER_ADDRESS":          "127.0.0.1:8080",
		"AUTHCORE_SERVER_READ_TIMEOUT":     "10s",
		"AUTHCORE_SERVER_WRITE_TIMEOUT":    "30s",
		"AUTHCORE_SERVER_SHUTDOWN_TIMEOUT": "20s",
		"AUTHCORE_HEALTH_CHECK_TIMEOUT":    "2s",
		"AUTHCORE_SERVER_MAX_BODY_BYTES":   "1048576",

		"AUTHCORE_DATABASE_HOST":                     "127.0.0.1",
		"AUTHCORE_DATABASE_PORT":                     "15432",
		"AUTHCORE_DATABASE_NAME":                     "authcore",
		"AUTHCORE_DB_USER":                           "authcore_app",
		"AUTHCORE_DB_PASSWORD":                       "database-test-secret",
		"AUTHCORE_DATABASE_MAX_OPEN_CONNECTIONS":     "20",
		"AUTHCORE_DATABASE_MAX_IDLE_CONNECTIONS":     "5",
		"AUTHCORE_DATABASE_CONNECTION_MAX_LIFETIME":  "30m",
		"AUTHCORE_DATABASE_CONNECTION_TIMEOUT":       "5s",
		"AUTHCORE_DATABASE_CONNECTION_MAX_IDLE_TIME": "5m",
		"AUTHCORE_DATABASE_SSL_MODE":                 "disable",
		"AUTHCORE_DATABASE_SSL_ROOT_CERT":            "",

		"AUTHCORE_REDIS_ADDRESS":                  "127.0.0.1:16379",
		"REDIS_PASSWORD":                          "redis-test-secret",
		"AUTHCORE_REDIS_KEY_PREFIX":               "authcore:test:",
		"AUTHCORE_REDIS_DIAL_TIMEOUT":             "5s",
		"AUTHCORE_REDIS_READ_TIMEOUT":             "3s",
		"AUTHCORE_REDIS_WRITE_TIMEOUT":            "3s",
		"AUTHCORE_REDIS_POOL_TIMEOUT":             "4s",
		"AUTHCORE_REDIS_POOL_SIZE":                "20",
		"AUTHCORE_REDIS_MIN_IDLE_CONNECTIONS":     "2",
		"AUTHCORE_REDIS_MAX_IDLE_CONNECTIONS":     "10",
		"AUTHCORE_REDIS_CONNECTION_MAX_IDLE_TIME": "5m",
		"AUTHCORE_REDIS_TLS_MODE":                 "disable",
		"AUTHCORE_REDIS_TLS_ROOT_CERT":            "",
		"AUTHCORE_RATE_LIMIT_HMAC_ACTIVE_KEY_ID":  "v1",
		"AUTHCORE_RATE_LIMIT_HMAC_KEYS":           "v1=YWJjZGVmZ2hpamtsbW5vcHFyc3R1dnd4eXoxMjM0NTY",
		"AUTHCORE_RATE_LIMIT_TRUSTED_PROXIES":     "",
	}

	for key, value := range values {
		t.Setenv(key, value)
	}
}

func TestLoadReturnsValidatedConfiguration(t *testing.T) {
	setValidEnvironment(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned unexpected error: %v", err)
	}

	if cfg.Environment != "development" {
		t.Errorf("unexpected environment: %s", cfg.Environment)
	}

	if cfg.Logging.Level != "info" {
		t.Errorf("unexpected logging level: %s", cfg.Logging.Level)
	}

	if cfg.Logging.Format != "json" {
		t.Errorf("unexpected logging format: %s", cfg.Logging.Format)
	}

	if cfg.Server.Address != "127.0.0.1:8080" {
		t.Errorf("unexpected server address: %s", cfg.Server.Address)
	}

	if cfg.Database.User != "authcore_app" {
		t.Errorf("unexpected database user: %s", cfg.Database.User)
	}

	if cfg.Database.MaxOpenConnections != 20 {
		t.Errorf("unexpected max open connections: %d", cfg.Database.MaxOpenConnections)
	}

	if cfg.Redis.KeyPrefix != "authcore:test:" {
		t.Errorf("unexpected Redis prefix: %s", cfg.Redis.KeyPrefix)
	}

	if cfg.Redis.DialTimeout != 5*time.Second {
		t.Errorf("Redis dial timeout = %s, want 5s", cfg.Redis.DialTimeout)
	}

	if cfg.Redis.ReadTimeout != 3*time.Second {
		t.Errorf("Redis read timeout = %s, want 3s", cfg.Redis.ReadTimeout)
	}

	if cfg.Redis.WriteTimeout != 3*time.Second {
		t.Errorf("Redis write timeout = %s, want 3s", cfg.Redis.WriteTimeout)
	}

	if cfg.Redis.PoolTimeout != 4*time.Second {
		t.Errorf("Redis pool timeout = %s, want 4s", cfg.Redis.PoolTimeout)
	}

	if cfg.Redis.PoolSize != 20 ||
		cfg.Redis.MinIdleConnections != 2 ||
		cfg.Redis.MaxIdleConnections != 10 {
		t.Errorf("unexpected Redis pool settings: %+v", cfg.Redis)
	}

	if cfg.Redis.ConnectionMaxIdleTime != 5*time.Minute {
		t.Errorf("Redis maximum idle time = %s, want 5m", cfg.Redis.ConnectionMaxIdleTime)
	}

	if cfg.Redis.TLSMode != "disable" {
		t.Errorf("development Redis TLS mode = %q, want disable", cfg.Redis.TLSMode)
	}
}

func TestLoadUsesSafeDefaults(t *testing.T) {
	setValidEnvironment(t)

	defaults := []string{
		"AUTHCORE_ENV",
		"AUTHCORE_LOG_LEVEL",
		"AUTHCORE_LOG_FORMAT",
		"AUTHCORE_SERVER_ADDRESS",
		"AUTHCORE_SERVER_READ_TIMEOUT",
		"AUTHCORE_SERVER_WRITE_TIMEOUT",
		"AUTHCORE_SERVER_SHUTDOWN_TIMEOUT",
		"AUTHCORE_HEALTH_CHECK_TIMEOUT",
		"AUTHCORE_SERVER_MAX_BODY_BYTES",
		"AUTHCORE_DATABASE_HOST",
		"AUTHCORE_DATABASE_PORT",
		"AUTHCORE_DATABASE_NAME",
		"AUTHCORE_DATABASE_MAX_OPEN_CONNECTIONS",
		"AUTHCORE_DATABASE_MAX_IDLE_CONNECTIONS",
		"AUTHCORE_DATABASE_CONNECTION_MAX_LIFETIME",
		"AUTHCORE_DATABASE_CONNECTION_TIMEOUT",
		"AUTHCORE_DATABASE_CONNECTION_MAX_IDLE_TIME",
		"AUTHCORE_DATABASE_SSL_MODE",
		"AUTHCORE_DATABASE_SSL_ROOT_CERT",
		"AUTHCORE_REDIS_ADDRESS",
		"AUTHCORE_REDIS_KEY_PREFIX",
		"AUTHCORE_REDIS_DIAL_TIMEOUT",
		"AUTHCORE_REDIS_READ_TIMEOUT",
		"AUTHCORE_REDIS_WRITE_TIMEOUT",
		"AUTHCORE_REDIS_POOL_TIMEOUT",
		"AUTHCORE_REDIS_POOL_SIZE",
		"AUTHCORE_REDIS_MIN_IDLE_CONNECTIONS",
		"AUTHCORE_REDIS_MAX_IDLE_CONNECTIONS",
		"AUTHCORE_REDIS_CONNECTION_MAX_IDLE_TIME",
		"AUTHCORE_REDIS_TLS_MODE",
		"AUTHCORE_REDIS_TLS_ROOT_CERT",
	}

	for _, key := range defaults {
		t.Setenv(key, "")
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned unexpected error: %v", err)
	}

	if cfg.Server.Address != "127.0.0.1:8080" {
		t.Errorf("unexpected server default: %s", cfg.Server.Address)
	}

	if cfg.Server.ReadTimeout != 10*time.Second {
		t.Errorf("unexpected read timeout: %s", cfg.Server.ReadTimeout)
	}

	if cfg.Health.CheckTimeout != 2*time.Second {
		t.Errorf("health check timeout = %s, want 2s", cfg.Health.CheckTimeout)
	}

	if cfg.Server.MaxBodyBytes != 1048576 {
		t.Errorf("unexpected maximum request body size: %d", cfg.Server.MaxBodyBytes)
	}

	if cfg.Database.MaxOpenConnections != 20 {
		t.Errorf("unexpected database pool default: %d", cfg.Database.MaxOpenConnections)
	}

	if cfg.Database.ConnectionTimeout != 5*time.Second {
		t.Errorf("unexpected database connection timeout: %s", cfg.Database.ConnectionTimeout)
	}

	if cfg.Database.ConnectionMaxIdleTime != 5*time.Minute {
		t.Errorf("unexpected database maximum idle time: %s", cfg.Database.ConnectionMaxIdleTime)
	}

	if cfg.Database.SSLMode != "disable" {
		t.Errorf("unexpected development SSL mode: %s", cfg.Database.SSLMode)
	}

	if cfg.Database.SSLRootCert != "" {
		t.Errorf("unexpected default SSL root certificate: %q", cfg.Database.SSLRootCert)
	}
}

func TestLoadUsesSecureProductionTLSDefaults(t *testing.T) {
	setValidEnvironment(t)

	t.Setenv("AUTHCORE_ENV", "production")
	t.Setenv("AUTHCORE_REDIS_TLS_MODE", "")
	t.Setenv("AUTHCORE_DATABASE_SSL_MODE", "")
	t.Setenv(
		"AUTHCORE_DATABASE_SSL_ROOT_CERT",
		"/etc/ssl/certs/ca-certificates.crt",
	)
	t.Setenv(
		"AUTHCORE_REDIS_TLS_ROOT_CERT",
		"/etc/ssl/certs/ca-certificates.crt",
	)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned unexpected error: %v", err)
	}

	if cfg.Database.SSLMode != "verify-full" {
		t.Fatalf("production database SSL mode = %q, want verify-full", cfg.Database.SSLMode)
	}

	if cfg.Redis.TLSMode != "verify-full" {
		t.Fatalf("production Redis TLS mode = %q, want verify-full", cfg.Redis.TLSMode)
	}
}

func TestLoadRejectsInsecureProductionTLS(t *testing.T) {
	setValidEnvironment(t)

	t.Setenv("AUTHCORE_ENV", "production")
	t.Setenv("AUTHCORE_DATABASE_SSL_MODE", "disable")

	_, err := Load()
	if err == nil {
		t.Fatal("expected production TLS validation error")
	}

	if !strings.Contains(err.Error(), "production requires") {
		t.Fatalf("unexpected validation error: %v", err)
	}
}

func TestLoadRejectsVerifyFullWithoutRootCertificate(t *testing.T) {
	setValidEnvironment(t)

	t.Setenv("AUTHCORE_DATABASE_SSL_MODE", "verify-full")
	t.Setenv("AUTHCORE_DATABASE_SSL_ROOT_CERT", "")

	_, err := Load()
	if err == nil {
		t.Fatal("expected missing SSL root certificate error")
	}

	if !strings.Contains(err.Error(), "AUTHCORE_DATABASE_SSL_ROOT_CERT") {
		t.Fatalf("unexpected validation error: %v", err)
	}
}

func TestLoadRejectsInsecureProductionRedisTLS(t *testing.T) {
	setValidEnvironment(t)

	t.Setenv("AUTHCORE_ENV", "production")
	t.Setenv("AUTHCORE_DATABASE_SSL_MODE", "verify-full")
	t.Setenv("AUTHCORE_DATABASE_SSL_ROOT_CERT", "/tmp/database-ca.pem")
	t.Setenv("AUTHCORE_REDIS_TLS_MODE", "disable")

	_, err := Load()
	if err == nil {
		t.Fatal("expected production Redis TLS validation error")
	}

	if !strings.Contains(err.Error(), "AUTHCORE_REDIS_TLS_MODE") {
		t.Fatalf("unexpected validation error: %v", err)
	}
}

func TestLoadRejectsRedisVerifyFullWithoutRootCertificate(t *testing.T) {
	setValidEnvironment(t)

	t.Setenv("AUTHCORE_REDIS_TLS_MODE", "verify-full")
	t.Setenv("AUTHCORE_REDIS_TLS_ROOT_CERT", "")

	_, err := Load()
	if err == nil {
		t.Fatal("expected missing Redis CA certificate error")
	}

	if !strings.Contains(err.Error(), "AUTHCORE_REDIS_TLS_ROOT_CERT") {
		t.Fatalf("unexpected validation error: %v", err)
	}
}

func TestLoadRequiresCredentials(t *testing.T) {
	requiredKeys := []string{
		"AUTHCORE_DB_USER",
		"AUTHCORE_DB_PASSWORD",
		"REDIS_PASSWORD",
	}

	for _, key := range requiredKeys {
		t.Run(key, func(t *testing.T) {
			setValidEnvironment(t)
			t.Setenv(key, "")

			_, err := Load()
			if err == nil {
				t.Fatalf("expected missing credential error for %s", key)
			}

			if !strings.Contains(err.Error(), key) {
				t.Errorf("error should identify %s", key)
			}
		})
	}
}

func TestLoadRejectsInvalidSettings(t *testing.T) {
	tests := []struct {
		name  string
		key   string
		value string
	}{
		{"invalid environment", "AUTHCORE_ENV", "unknown"},
		{"invalid logging level", "AUTHCORE_LOG_LEVEL", "verbose"},
		{"invalid logging format", "AUTHCORE_LOG_FORMAT", "xml"},
		{"invalid server address", "AUTHCORE_SERVER_ADDRESS", "invalid-address"},
		{"invalid database port", "AUTHCORE_DATABASE_PORT", "invalid"},
		{"invalid Redis address", "AUTHCORE_REDIS_ADDRESS", "invalid-address"},
		{"invalid timeout", "AUTHCORE_SERVER_READ_TIMEOUT", "-5s"},
		{"health timeout below minimum", "AUTHCORE_HEALTH_CHECK_TIMEOUT", "50ms"},
		{"health timeout above maximum", "AUTHCORE_HEALTH_CHECK_TIMEOUT", "11s"},
		{"invalid health timeout", "AUTHCORE_HEALTH_CHECK_TIMEOUT", "invalid"},
		{"zero request body limit", "AUTHCORE_SERVER_MAX_BODY_BYTES", "0"},
		{"negative request body limit", "AUTHCORE_SERVER_MAX_BODY_BYTES", "-1"},
		{"request body limit too large", "AUTHCORE_SERVER_MAX_BODY_BYTES", "10485761"},
		{"invalid request body limit", "AUTHCORE_SERVER_MAX_BODY_BYTES", "invalid"},
		{"invalid connection pool", "AUTHCORE_DATABASE_MAX_IDLE_CONNECTIONS", "30"},
		{"invalid Redis dial timeout", "AUTHCORE_REDIS_DIAL_TIMEOUT", "-1s"},
		{"invalid Redis read timeout", "AUTHCORE_REDIS_READ_TIMEOUT", "invalid"},
		{"invalid Redis write timeout", "AUTHCORE_REDIS_WRITE_TIMEOUT", "0s"},
		{"invalid Redis pool timeout", "AUTHCORE_REDIS_POOL_TIMEOUT", "-1s"},
		{"zero Redis pool size", "AUTHCORE_REDIS_POOL_SIZE", "0"},
		{"negative Redis minimum idle connections", "AUTHCORE_REDIS_MIN_IDLE_CONNECTIONS", "-1"},
		{"Redis idle connections exceed pool", "AUTHCORE_REDIS_MAX_IDLE_CONNECTIONS", "30"},
		{"Redis minimum idle exceeds maximum", "AUTHCORE_REDIS_MIN_IDLE_CONNECTIONS", "11"},
		{"invalid Redis idle time", "AUTHCORE_REDIS_CONNECTION_MAX_IDLE_TIME", "-1m"},
		{"unsupported Redis TLS mode", "AUTHCORE_REDIS_TLS_MODE", "prefer"},
		{"invalid connection timeout", "AUTHCORE_DATABASE_CONNECTION_TIMEOUT", "invalid"},
		{"negative connection idle time", "AUTHCORE_DATABASE_CONNECTION_MAX_IDLE_TIME", "-5m"},
		{"unsupported SSL mode", "AUTHCORE_DATABASE_SSL_MODE", "prefer"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			setValidEnvironment(t)
			t.Setenv(test.key, test.value)

			_, err := Load()
			if err == nil {
				t.Fatalf("expected validation error for %s", test.key)
			}
		})
	}
}

func TestSafeSummaryDoesNotExposeCredentials(t *testing.T) {
	setValidEnvironment(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() returned unexpected error: %v", err)
	}

	summary := cfg.SafeSummary()

	secrets := []string{
		"database-test-secret",
		"redis-test-secret",
	}

	for _, secret := range secrets {
		if strings.Contains(summary, secret) {
			t.Errorf("configuration summary exposed a secret")
		}
	}

	if !strings.Contains(summary, "[REDACTED]") {
		t.Error("configuration summary should indicate redacted credentials")
	}
}

func TestLoadParsesRateLimitSecurityConfiguration(t *testing.T) {
	setValidEnvironment(t)
	t.Setenv("AUTHCORE_RATE_LIMIT_TRUSTED_PROXIES", "10.0.0.0/8, 192.0.2.0/24")
	t.Setenv("AUTHCORE_RATE_LIMIT_POLICY_FILE", "/etc/authcore/rate-limits.json")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.RateLimit.HMACActiveKeyID != "v1" || len(cfg.RateLimit.HMACKeys) != 1 {
		t.Fatalf("unexpected HMAC key configuration: %+v", cfg.RateLimit)
	}
	if len(cfg.RateLimit.HMACKeys[0].Secret) != 32 {
		t.Fatalf("HMAC key length = %d, want 32", len(cfg.RateLimit.HMACKeys[0].Secret))
	}
	if len(cfg.RateLimit.TrustedProxies) != 2 {
		t.Fatalf("trusted proxies = %+v", cfg.RateLimit.TrustedProxies)
	}
	if cfg.RateLimit.PolicyFile != "/etc/authcore/rate-limits.json" {
		t.Fatalf("policy file = %q", cfg.RateLimit.PolicyFile)
	}
}

func TestLoadRequiresRateLimitHMACConfiguration(t *testing.T) {
	setValidEnvironment(t)
	t.Setenv("AUTHCORE_RATE_LIMIT_HMAC_KEYS", "")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "AUTHCORE_RATE_LIMIT_HMAC_KEYS") {
		t.Fatalf("expected missing HMAC key configuration error, got %v", err)
	}
}

func TestLoadRejectsMalformedRateLimitHMACConfiguration(t *testing.T) {
	tests := []struct {
		name   string
		active string
		keys   string
	}{
		{name: "invalid base64", active: "v1", keys: "v1=not-base64!"},
		{name: "short key", active: "v1", keys: "v1=YWJj"},
		{name: "duplicate ID", active: "v1", keys: "v1=YWJjZGVmZ2hpamtsbW5vcHFyc3R1dnd4eXoxMjM0NTY;v1=YWJjZGVmZ2hpamtsbW5vcHFyc3R1dnd4eXoxMjM0NTY"},
		{name: "active not present", active: "v2", keys: "v1=YWJjZGVmZ2hpamtsbW5vcHFyc3R1dnd4eXoxMjM0NTY"},
		{name: "too many versions", active: "v1", keys: "v1=YWJjZGVmZ2hpamtsbW5vcHFyc3R1dnd4eXoxMjM0NTY;v2=YWJjZGVmZ2hpamtsbW5vcHFyc3R1dnd4eXoxMjM0NTY;v3=YWJjZGVmZ2hpamtsbW5vcHFyc3R1dnd4eXoxMjM0NTY;v4=YWJjZGVmZ2hpamtsbW5vcHFyc3R1dnd4eXoxMjM0NTY"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			setValidEnvironment(t)
			t.Setenv("AUTHCORE_RATE_LIMIT_HMAC_ACTIVE_KEY_ID", test.active)
			t.Setenv("AUTHCORE_RATE_LIMIT_HMAC_KEYS", test.keys)
			if _, err := Load(); err == nil {
				t.Fatal("expected invalid HMAC configuration error")
			}
		})
	}
}

func TestLoadRejectsInvalidTrustedProxyCIDR(t *testing.T) {
	setValidEnvironment(t)
	t.Setenv("AUTHCORE_RATE_LIMIT_TRUSTED_PROXIES", "10.0.0.0/8,not-a-cidr")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "AUTHCORE_RATE_LIMIT_TRUSTED_PROXIES") {
		t.Fatalf("expected trusted proxy validation error, got %v", err)
	}
}
