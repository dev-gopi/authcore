package database

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dev-gopi/authcore/internal/platform/config"

	"fmt"
)

func validDatabaseConfig() config.DatabaseConfig {
	return config.DatabaseConfig{
		Host:                  "127.0.0.1",
		Port:                  15432,
		Name:                  "authcore",
		User:                  "authcore_app",
		Password:              "test-database-password",
		MaxOpenConnections:    20,
		MaxIdleConnections:    5,
		ConnectionTimeout:     5 * time.Second,
		ConnectionMaxLifetime: 30 * time.Minute,
		ConnectionMaxIdleTime: 5 * time.Minute,
		SSLMode:               "disable",
	}
}

func TestBuildPGXConfig(t *testing.T) {
	cfg := validDatabaseConfig()

	pgxConfig, err := buildPGXConfig(cfg)
	if err != nil {
		t.Fatalf("buildPGXConfig() error = %v", err)
	}

	if pgxConfig.Host != cfg.Host {
		t.Errorf("host = %q, want %q", pgxConfig.Host, cfg.Host)
	}

	if pgxConfig.Port != uint16(cfg.Port) {
		t.Errorf("port = %d, want %d", pgxConfig.Port, cfg.Port)
	}

	if pgxConfig.Database != cfg.Name {
		t.Errorf("database = %q, want %q", pgxConfig.Database, cfg.Name)
	}

	if pgxConfig.User != cfg.User {
		t.Errorf("user = %q, want %q", pgxConfig.User, cfg.User)
	}

	if pgxConfig.Password != cfg.Password {
		t.Error("parsed password does not match configured password")
	}

	if pgxConfig.ConnectTimeout != cfg.ConnectionTimeout {
		t.Errorf(
			"connect timeout = %s, want %s",
			pgxConfig.ConnectTimeout,
			cfg.ConnectionTimeout,
		)
	}

	if pgxConfig.TLSConfig != nil {
		t.Fatal("TLS should be disabled for this test configuration")
	}

	if pgxConfig.RuntimeParams["application_name"] != "authcore-api" {
		t.Error("application_name runtime parameter was not configured")
	}
}

func TestBuildPGXConfigEscapesCredentials(t *testing.T) {
	cfg := validDatabaseConfig()
	cfg.User = "user name"
	cfg.Password = "secret@with:/special?#characters%"

	pgxConfig, err := buildPGXConfig(cfg)
	if err != nil {
		t.Fatalf("buildPGXConfig() error = %v", err)
	}

	if pgxConfig.User != cfg.User {
		t.Fatalf("username = %q, want configured username", pgxConfig.User)
	}

	if pgxConfig.Password != cfg.Password {
		t.Fatal("password was not correctly URL-escaped and parsed")
	}
}

func TestBuildPGXConfigVerifyFullLoadsCACertificate(t *testing.T) {
	cfg := validDatabaseConfig()
	cfg.SSLMode = "verify-full"
	cfg.SSLRootCert = writeTestCACertificate(t)

	pgxConfig, err := buildPGXConfig(cfg)
	if err != nil {
		t.Fatalf("buildPGXConfig() error = %v", err)
	}

	if pgxConfig.TLSConfig == nil {
		t.Fatal("expected TLS configuration for verify-full")
	}
}

func TestBuildPGXConfigRejectsInvalidSettings(t *testing.T) {
	tests := []struct {
		name   string
		modify func(*config.DatabaseConfig)
	}{
		{
			name: "missing host",
			modify: func(cfg *config.DatabaseConfig) {
				cfg.Host = ""
			},
		},
		{
			name: "invalid host",
			modify: func(cfg *config.DatabaseConfig) {
				cfg.Host = "invalid host"
			},
		},
		{
			name: "invalid port",
			modify: func(cfg *config.DatabaseConfig) {
				cfg.Port = 70000
			},
		},
		{
			name: "missing database",
			modify: func(cfg *config.DatabaseConfig) {
				cfg.Name = ""
			},
		},
		{
			name: "missing username",
			modify: func(cfg *config.DatabaseConfig) {
				cfg.User = ""
			},
		},
		{
			name: "missing password",
			modify: func(cfg *config.DatabaseConfig) {
				cfg.Password = ""
			},
		},
		{
			name: "zero maximum connections",
			modify: func(cfg *config.DatabaseConfig) {
				cfg.MaxOpenConnections = 0
			},
		},
		{
			name: "negative idle connections",
			modify: func(cfg *config.DatabaseConfig) {
				cfg.MaxIdleConnections = -1
			},
		},
		{
			name: "idle greater than open",
			modify: func(cfg *config.DatabaseConfig) {
				cfg.MaxIdleConnections = 21
			},
		},
		{
			name: "zero connection timeout",
			modify: func(cfg *config.DatabaseConfig) {
				cfg.ConnectionTimeout = 0
			},
		},
		{
			name: "zero maximum lifetime",
			modify: func(cfg *config.DatabaseConfig) {
				cfg.ConnectionMaxLifetime = 0
			},
		},
		{
			name: "zero maximum idle time",
			modify: func(cfg *config.DatabaseConfig) {
				cfg.ConnectionMaxIdleTime = 0
			},
		},
		{
			name: "unsupported SSL mode",
			modify: func(cfg *config.DatabaseConfig) {
				cfg.SSLMode = "prefer"
			},
		},
		{
			name: "verify full without CA",
			modify: func(cfg *config.DatabaseConfig) {
				cfg.SSLMode = "verify-full"
				cfg.SSLRootCert = ""
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := validDatabaseConfig()
			test.modify(&cfg)

			_, err := buildPGXConfig(cfg)
			if err == nil {
				t.Fatal("expected configuration validation error")
			}
		})
	}
}

func TestBuildPGXConfigRejectsMissingCACertificateFile(t *testing.T) {
	cfg := validDatabaseConfig()
	cfg.SSLMode = "verify-full"
	cfg.SSLRootCert = filepath.Join(t.TempDir(), "missing-ca.pem")

	_, err := buildPGXConfig(cfg)
	if err == nil {
		t.Fatal("expected missing CA certificate error")
	}
}

func TestBuildPGXConfigDoesNotExposePasswordInValidationError(t *testing.T) {
	cfg := validDatabaseConfig()
	cfg.Password = "highly-sensitive-test-password"
	cfg.SSLMode = "invalid"

	_, err := buildPGXConfig(cfg)
	if err == nil {
		t.Fatal("expected validation error")
	}

	if strings.Contains(err.Error(), cfg.Password) {
		t.Fatal("validation error exposed database password")
	}
}

func TestOpenPostgresRejectsNilContext(t *testing.T) {
	_, err := OpenPostgres(nil, validDatabaseConfig())
	if err == nil {
		t.Fatal("expected nil context error")
	}
}

func TestPostgresNilReceiverMethods(t *testing.T) {
	var postgres *Postgres

	if postgres.Pool() != nil {
		t.Fatal("nil Postgres Pool() should return nil")
	}

	if err := postgres.Ping(context.Background()); err == nil {
		t.Fatal("nil Postgres Ping() should return an error")
	}

	if err := postgres.Close(); err != nil {
		t.Fatalf("nil Postgres Close() error = %v", err)
	}
}

func writeTestCACertificate(t *testing.T) string {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate test CA key: %v", err)
	}

	now := time.Now()

	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "AuthCore Test CA"},
		NotBefore:             now.Add(-time.Minute),
		NotAfter:              now.Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}

	certificateDER, err := x509.CreateCertificate(
		rand.Reader,
		template,
		template,
		&key.PublicKey,
		key,
	)
	if err != nil {
		t.Fatalf("create test CA certificate: %v", err)
	}

	certificatePEM := pem.EncodeToMemory(&pem.Block{
		Type:  "CERTIFICATE",
		Bytes: certificateDER,
	})

	path := filepath.Join(t.TempDir(), "test-ca.pem")

	if err := os.WriteFile(path, certificatePEM, 0600); err != nil {
		t.Fatalf("write test CA certificate: %v", err)
	}

	return path
}

func TestValidatePostgresApplicationName(t *testing.T) {
	validNames := []string{
		"authcore-api",
		"authcore-migrate",
	}

	for _, name := range validNames {
		t.Run(name, func(t *testing.T) {
			if err := validatePostgresApplicationName(name); err != nil {
				t.Fatalf("valid application name rejected: %v", err)
			}
		})
	}

	invalidNames := []string{
		"",
		" authcore",
		"authcore ",
		"authcore migrate",
		"authcore\napi",
		strings.Repeat("a", 64),
	}

	for index, name := range invalidNames {
		t.Run(fmt.Sprintf("invalid_%d", index), func(t *testing.T) {
			if err := validatePostgresApplicationName(name); err == nil {
				t.Fatal("expected invalid application name error")
			}
		})
	}
}
