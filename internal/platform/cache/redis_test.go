package cache

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	redisclient "github.com/redis/go-redis/v9"

	"github.com/dev-gopi/authcore/internal/platform/config"
)

func validRedisConfig() config.RedisConfig {
	return config.RedisConfig{
		Address:               "127.0.0.1:16379",
		Password:              "test-redis-password",
		KeyPrefix:             "authcore:test:",
		DialTimeout:           5 * time.Second,
		ReadTimeout:           3 * time.Second,
		WriteTimeout:          3 * time.Second,
		PoolTimeout:           4 * time.Second,
		PoolSize:              20,
		MinIdleConnections:    2,
		MaxIdleConnections:    10,
		ConnectionMaxIdleTime: 5 * time.Minute,
		TLSMode:               "disable",
	}
}

func TestBuildRedisOptions(t *testing.T) {
	cfg := validRedisConfig()

	options, err := buildRedisOptions(cfg)
	if err != nil {
		t.Fatalf("buildRedisOptions() error = %v", err)
	}

	if options.Addr != cfg.Address {
		t.Errorf("address = %q, want %q", options.Addr, cfg.Address)
	}

	if options.Password != cfg.Password {
		t.Error("configured Redis password was not preserved")
	}

	if options.DialTimeout != cfg.DialTimeout {
		t.Errorf("dial timeout = %s, want %s", options.DialTimeout, cfg.DialTimeout)
	}

	if options.ReadTimeout != cfg.ReadTimeout {
		t.Errorf("read timeout = %s, want %s", options.ReadTimeout, cfg.ReadTimeout)
	}

	if options.WriteTimeout != cfg.WriteTimeout {
		t.Errorf("write timeout = %s, want %s", options.WriteTimeout, cfg.WriteTimeout)
	}

	if options.PoolTimeout != cfg.PoolTimeout {
		t.Errorf("pool timeout = %s, want %s", options.PoolTimeout, cfg.PoolTimeout)
	}

	if options.PoolSize != cfg.PoolSize {
		t.Errorf("pool size = %d, want %d", options.PoolSize, cfg.PoolSize)
	}

	if options.MaxActiveConns != cfg.PoolSize {
		t.Errorf("maximum active connections = %d, want %d", options.MaxActiveConns, cfg.PoolSize)
	}

	if options.MinIdleConns != cfg.MinIdleConnections {
		t.Errorf("minimum idle connections = %d, want %d", options.MinIdleConns, cfg.MinIdleConnections)
	}

	if options.MaxIdleConns != cfg.MaxIdleConnections {
		t.Errorf("maximum idle connections = %d, want %d", options.MaxIdleConns, cfg.MaxIdleConnections)
	}

	if options.ConnMaxIdleTime != cfg.ConnectionMaxIdleTime {
		t.Errorf("maximum idle time = %s, want %s", options.ConnMaxIdleTime, cfg.ConnectionMaxIdleTime)
	}

	if !options.ContextTimeoutEnabled {
		t.Fatal("Redis context timeout support must be enabled")
	}

	if options.TLSConfig != nil {
		t.Fatal("TLS must be disabled for this configuration")
	}
}

func TestBuildRedisOptionsWithVerifiedTLS(t *testing.T) {
	cfg := validRedisConfig()
	cfg.Address = "redis.example.test:6379"
	cfg.TLSMode = "verify-full"
	cfg.TLSRootCert = writeTestRedisCACertificate(t)

	options, err := buildRedisOptions(cfg)
	if err != nil {
		t.Fatalf("buildRedisOptions() error = %v", err)
	}

	if options.TLSConfig == nil {
		t.Fatal("expected TLS configuration")
	}

	if options.TLSConfig.MinVersion != tls.VersionTLS12 {
		t.Fatal("expected TLS 1.2 minimum")
	}

	if options.TLSConfig.ServerName != "redis.example.test" {
		t.Fatalf("TLS ServerName = %q", options.TLSConfig.ServerName)
	}

	if options.TLSConfig.RootCAs == nil {
		t.Fatal("expected trusted CA certificate pool")
	}

	if options.TLSConfig.InsecureSkipVerify {
		t.Fatal("certificate verification must not be disabled")
	}
}

func TestBuildRedisOptionsRejectsInvalidSettings(t *testing.T) {
	tests := []struct {
		name   string
		modify func(*config.RedisConfig)
	}{
		{
			name: "invalid address",
			modify: func(cfg *config.RedisConfig) {
				cfg.Address = "invalid address"
			},
		},
		{
			name: "invalid port",
			modify: func(cfg *config.RedisConfig) {
				cfg.Address = "127.0.0.1:70000"
			},
		},
		{
			name: "missing password",
			modify: func(cfg *config.RedisConfig) {
				cfg.Password = ""
			},
		},
		{
			name: "missing key prefix",
			modify: func(cfg *config.RedisConfig) {
				cfg.KeyPrefix = ""
			},
		},
		{
			name: "zero dial timeout",
			modify: func(cfg *config.RedisConfig) {
				cfg.DialTimeout = 0
			},
		},
		{
			name: "negative read timeout",
			modify: func(cfg *config.RedisConfig) {
				cfg.ReadTimeout = -time.Second
			},
		},
		{
			name: "zero write timeout",
			modify: func(cfg *config.RedisConfig) {
				cfg.WriteTimeout = 0
			},
		},
		{
			name: "zero pool timeout",
			modify: func(cfg *config.RedisConfig) {
				cfg.PoolTimeout = 0
			},
		},
		{
			name: "zero pool size",
			modify: func(cfg *config.RedisConfig) {
				cfg.PoolSize = 0
			},
		},
		{
			name: "negative minimum idle",
			modify: func(cfg *config.RedisConfig) {
				cfg.MinIdleConnections = -1
			},
		},
		{
			name: "maximum idle exceeds pool",
			modify: func(cfg *config.RedisConfig) {
				cfg.MaxIdleConnections = 21
			},
		},
		{
			name: "minimum idle exceeds maximum",
			modify: func(cfg *config.RedisConfig) {
				cfg.MinIdleConnections = 11
				cfg.MaxIdleConnections = 10
			},
		},
		{
			name: "zero maximum idle time",
			modify: func(cfg *config.RedisConfig) {
				cfg.ConnectionMaxIdleTime = 0
			},
		},
		{
			name: "unsupported TLS mode",
			modify: func(cfg *config.RedisConfig) {
				cfg.TLSMode = "prefer"
			},
		},
		{
			name: "verified TLS without certificate",
			modify: func(cfg *config.RedisConfig) {
				cfg.TLSMode = "verify-full"
				cfg.TLSRootCert = ""
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := validRedisConfig()
			test.modify(&cfg)

			_, err := buildRedisOptions(cfg)
			if err == nil {
				t.Fatal("expected Redis configuration error")
			}
		})
	}
}

func TestBuildRedisOptionsRejectsMissingCACertificate(t *testing.T) {
	cfg := validRedisConfig()
	cfg.TLSMode = "verify-full"
	cfg.TLSRootCert = filepath.Join(t.TempDir(), "missing-ca.pem")

	_, err := buildRedisOptions(cfg)
	if err == nil {
		t.Fatal("expected missing CA certificate error")
	}
}

func TestBuildRedisOptionsRejectsInvalidCACertificate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "invalid-ca.pem")

	if err := os.WriteFile(path, []byte("not a certificate"), 0600); err != nil {
		t.Fatalf("write invalid certificate: %v", err)
	}

	cfg := validRedisConfig()
	cfg.TLSMode = "verify-full"
	cfg.TLSRootCert = path

	_, err := buildRedisOptions(cfg)
	if err == nil {
		t.Fatal("expected invalid CA certificate error")
	}
}

func TestBuildRedisOptionsDoesNotExposePassword(t *testing.T) {
	cfg := validRedisConfig()
	cfg.Password = "highly-sensitive-redis-password"
	cfg.PoolSize = 0

	_, err := buildRedisOptions(cfg)
	if err == nil {
		t.Fatal("expected validation error")
	}

	if strings.Contains(err.Error(), cfg.Password) {
		t.Fatal("Redis validation error exposed password")
	}
}

func TestNewRedisRejectsNilClient(t *testing.T) {
	_, err := NewRedis(nil, "authcore:", "test")
	if err == nil {
		t.Fatal("expected nil Redis client error")
	}
}

func TestNewRedisAppliesEnvironmentNamespace(t *testing.T) {
	client := redisclient.NewClient(&redisclient.Options{
		Addr: "127.0.0.1:1",
	})

	store, err := NewRedis(client, "authcore:", "test")
	if err != nil {
		_ = client.Close()
		t.Fatalf("NewRedis() error = %v", err)
	}
	defer store.Close()

	if got := store.KeyPrefix(); got != "authcore:test:" {
		t.Fatalf("key prefix = %q, want authcore:test:", got)
	}

	if store.PoolStats() == nil {
		t.Fatal("expected Redis pool statistics")
	}
}

func TestOpenRedisRejectsNilContext(t *testing.T) {
	_, err := OpenRedis(nil, validRedisConfig(), "test")
	if err == nil {
		t.Fatal("expected nil context error")
	}
}

func TestRedisNilReceiverMethods(t *testing.T) {
	var client *Redis

	if client.PoolStats() != nil {
		t.Fatal("nil Redis PoolStats() should return nil")
	}

	if client.KeyPrefix() != "" {
		t.Fatal("nil Redis KeyPrefix() should be empty")
	}

	if err := client.Ping(context.Background()); err == nil {
		t.Fatal("nil Redis Ping() should return an error")
	}

	if err := client.Close(); err != nil {
		t.Fatalf("nil Redis Close() error = %v", err)
	}
}

func writeTestRedisCACertificate(t *testing.T) string {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate test CA key: %v", err)
	}

	now := time.Now()

	template := &x509.Certificate{
		SerialNumber:          bigIntOne(),
		Subject:               pkix.Name{CommonName: "AuthCore Redis Test CA"},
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

	path := filepath.Join(t.TempDir(), "redis-test-ca.pem")

	if err := os.WriteFile(path, certificatePEM, 0600); err != nil {
		t.Fatalf("write test CA certificate: %v", err)
	}

	return path
}

func bigIntOne() *big.Int {
	return big.NewInt(1)
}
