package config

import (
	"encoding/base64"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Environment string
	Logging     LoggingConfig
	Server      ServerConfig
	Database    DatabaseConfig
	Redis       RedisConfig
	RateLimit   RateLimitConfig
	Health      HealthConfig
}

type LoggingConfig struct {
	Level  string
	Format string
}

type HealthConfig struct {
	CheckTimeout time.Duration
}

type ServerConfig struct {
	Address         string
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	ShutdownTimeout time.Duration
	MaxBodyBytes    int64
}

type DatabaseConfig struct {
	Host                  string
	Port                  int
	Name                  string
	User                  string
	Password              string
	MaxOpenConnections    int
	MaxIdleConnections    int
	ConnectionTimeout     time.Duration
	ConnectionMaxLifetime time.Duration
	ConnectionMaxIdleTime time.Duration
	SSLMode               string
	SSLRootCert           string
}

type RateLimitHMACKey struct {
	ID     string
	Secret []byte
}

type RateLimitConfig struct {
	HMACActiveKeyID string
	HMACKeys        []RateLimitHMACKey
	TrustedProxies  []string
	PolicyFile      string
}

type RedisConfig struct {
	Address               string
	Password              string
	KeyPrefix             string
	DialTimeout           time.Duration
	ReadTimeout           time.Duration
	WriteTimeout          time.Duration
	PoolTimeout           time.Duration
	PoolSize              int
	MinIdleConnections    int
	MaxIdleConnections    int
	ConnectionMaxIdleTime time.Duration
	TLSMode               string
	TLSRootCert           string
}

type environmentLookup func(string) (string, bool)

func Load() (Config, error) {
	return load(os.LookupEnv)
}

func load(lookup environmentLookup) (Config, error) {
	var cfg Config
	var err error

	cfg.Environment = getString(lookup, "AUTHCORE_ENV", "development")

	switch cfg.Environment {
	case "development", "test", "production":
	default:
		return cfg, fmt.Errorf(
			"AUTHCORE_ENV must be development, test or production",
		)
	}

	cfg.Logging.Level = getString(
		lookup, "AUTHCORE_LOG_LEVEL", "info",
	)

	switch cfg.Logging.Level {
	case "debug", "info", "warn", "error":
	default:
		return cfg, fmt.Errorf(
			"AUTHCORE_LOG_LEVEL must be debug, info, warn or error",
		)
	}

	cfg.Logging.Format = getString(
		lookup, "AUTHCORE_LOG_FORMAT", "json",
	)

	switch cfg.Logging.Format {
	case "json", "text":
	default:
		return cfg, fmt.Errorf(
			"AUTHCORE_LOG_FORMAT must be json or text",
		)
	}

	cfg.Server.Address = getString(
		lookup, "AUTHCORE_SERVER_ADDRESS", "127.0.0.1:8080",
	)

	if err := validateAddress("AUTHCORE_SERVER_ADDRESS", cfg.Server.Address); err != nil {
		return cfg, err
	}

	cfg.Server.ReadTimeout, err = getDuration(
		lookup, "AUTHCORE_SERVER_READ_TIMEOUT", "10s",
	)
	if err != nil {
		return cfg, err
	}

	cfg.Server.WriteTimeout, err = getDuration(
		lookup, "AUTHCORE_SERVER_WRITE_TIMEOUT", "30s",
	)
	if err != nil {
		return cfg, err
	}

	cfg.Server.ShutdownTimeout, err = getDuration(
		lookup, "AUTHCORE_SERVER_SHUTDOWN_TIMEOUT", "20s",
	)
	if err != nil {
		return cfg, err
	}

	cfg.Health.CheckTimeout, err = getDuration(
		lookup, "AUTHCORE_HEALTH_CHECK_TIMEOUT", "2s",
	)
	if err != nil {
		return cfg, err
	}
	if cfg.Health.CheckTimeout < 100*time.Millisecond || cfg.Health.CheckTimeout > 10*time.Second {
		return cfg, fmt.Errorf("AUTHCORE_HEALTH_CHECK_TIMEOUT must be between 100ms and 10s")
	}

	cfg.Server.MaxBodyBytes, err = getInt64(
		lookup, "AUTHCORE_SERVER_MAX_BODY_BYTES", "1048576",
	)
	if err != nil {
		return cfg, err
	}

	cfg.Database.Host = getString(
		lookup, "AUTHCORE_DATABASE_HOST", "127.0.0.1",
	)

	cfg.Database.Port, err = getInt(
		lookup, "AUTHCORE_DATABASE_PORT", "15432",
	)
	if err != nil {
		return cfg, err
	}

	if cfg.Database.Host == "" || cfg.Database.Port < 1 || cfg.Database.Port > 65535 {
		return cfg, fmt.Errorf("invalid PostgreSQL host or port")
	}

	cfg.Database.Name = getString(
		lookup, "AUTHCORE_DATABASE_NAME", "authcore",
	)

	if cfg.Database.Name == "" {
		return cfg, fmt.Errorf("AUTHCORE_DATABASE_NAME is required")
	}

	cfg.Database.User, err = required(lookup, "AUTHCORE_DB_USER")
	if err != nil {
		return cfg, err
	}

	cfg.Database.Password, err = required(lookup, "AUTHCORE_DB_PASSWORD")
	if err != nil {
		return cfg, err
	}

	cfg.Database.MaxOpenConnections, err = getInt(
		lookup, "AUTHCORE_DATABASE_MAX_OPEN_CONNECTIONS", "20",
	)
	if err != nil {
		return cfg, err
	}

	cfg.Database.MaxIdleConnections, err = getInt(
		lookup, "AUTHCORE_DATABASE_MAX_IDLE_CONNECTIONS", "5",
	)
	if err != nil {
		return cfg, err
	}

	if cfg.Database.MaxOpenConnections < 1 ||
		cfg.Database.MaxIdleConnections < 0 ||
		cfg.Database.MaxIdleConnections > cfg.Database.MaxOpenConnections {
		return cfg, fmt.Errorf("invalid PostgreSQL connection pool settings")
	}

	cfg.Database.ConnectionMaxLifetime, err = getDuration(
		lookup, "AUTHCORE_DATABASE_CONNECTION_MAX_LIFETIME", "30m",
	)
	if err != nil {
		return cfg, err
	}

	cfg.Database.ConnectionTimeout, err = getDuration(
		lookup, "AUTHCORE_DATABASE_CONNECTION_TIMEOUT", "5s",
	)
	if err != nil {
		return cfg, err
	}

	cfg.Database.ConnectionMaxIdleTime, err = getDuration(
		lookup, "AUTHCORE_DATABASE_CONNECTION_MAX_IDLE_TIME", "5m",
	)
	if err != nil {
		return cfg, err
	}

	defaultSSLMode := "disable"
	if cfg.Environment == "production" {
		defaultSSLMode = "verify-full"
	}

	cfg.Database.SSLMode = getString(
		lookup, "AUTHCORE_DATABASE_SSL_MODE", defaultSSLMode,
	)

	switch cfg.Database.SSLMode {
	case "disable", "verify-full":
	default:
		return cfg, fmt.Errorf(
			"AUTHCORE_DATABASE_SSL_MODE must be disable or verify-full",
		)
	}

	if cfg.Environment == "production" &&
		cfg.Database.SSLMode != "verify-full" {
		return cfg, fmt.Errorf(
			"production requires AUTHCORE_DATABASE_SSL_MODE=verify-full",
		)
	}

	cfg.Database.SSLRootCert = getString(
		lookup, "AUTHCORE_DATABASE_SSL_ROOT_CERT", "",
	)

	if cfg.Database.SSLMode == "verify-full" &&
		cfg.Database.SSLRootCert == "" {
		return cfg, fmt.Errorf(
			"AUTHCORE_DATABASE_SSL_ROOT_CERT is required when SSL mode is verify-full",
		)
	}

	cfg.Redis.Address = getString(
		lookup, "AUTHCORE_REDIS_ADDRESS", "127.0.0.1:16379",
	)

	if err := validateAddress("AUTHCORE_REDIS_ADDRESS", cfg.Redis.Address); err != nil {
		return cfg, err
	}

	cfg.Redis.Password, err = required(lookup, "REDIS_PASSWORD")
	if err != nil {
		return cfg, err
	}

	cfg.Redis.KeyPrefix = getString(
		lookup, "AUTHCORE_REDIS_KEY_PREFIX", "authcore:",
	)

	cfg.Redis.DialTimeout, err = getDuration(
		lookup, "AUTHCORE_REDIS_DIAL_TIMEOUT", "5s",
	)
	if err != nil {
		return cfg, err
	}

	cfg.Redis.ReadTimeout, err = getDuration(
		lookup, "AUTHCORE_REDIS_READ_TIMEOUT", "3s",
	)
	if err != nil {
		return cfg, err
	}

	cfg.Redis.WriteTimeout, err = getDuration(
		lookup, "AUTHCORE_REDIS_WRITE_TIMEOUT", "3s",
	)
	if err != nil {
		return cfg, err
	}

	cfg.Redis.PoolTimeout, err = getDuration(
		lookup, "AUTHCORE_REDIS_POOL_TIMEOUT", "4s",
	)
	if err != nil {
		return cfg, err
	}

	cfg.Redis.PoolSize, err = getInt(
		lookup, "AUTHCORE_REDIS_POOL_SIZE", "20",
	)
	if err != nil {
		return cfg, err
	}

	cfg.Redis.MinIdleConnections, err = getInt(
		lookup, "AUTHCORE_REDIS_MIN_IDLE_CONNECTIONS", "2",
	)
	if err != nil {
		return cfg, err
	}

	cfg.Redis.MaxIdleConnections, err = getInt(
		lookup, "AUTHCORE_REDIS_MAX_IDLE_CONNECTIONS", "10",
	)
	if err != nil {
		return cfg, err
	}

	if cfg.Redis.PoolSize < 1 ||
		cfg.Redis.MinIdleConnections < 0 ||
		cfg.Redis.MaxIdleConnections < 0 ||
		cfg.Redis.MinIdleConnections > cfg.Redis.MaxIdleConnections ||
		cfg.Redis.MaxIdleConnections > cfg.Redis.PoolSize {
		return cfg, fmt.Errorf("invalid Redis connection pool settings")
	}

	cfg.Redis.ConnectionMaxIdleTime, err = getDuration(
		lookup, "AUTHCORE_REDIS_CONNECTION_MAX_IDLE_TIME", "5m",
	)
	if err != nil {
		return cfg, err
	}

	defaultRedisTLSMode := "disable"
	if cfg.Environment == "production" {
		defaultRedisTLSMode = "verify-full"
	}

	cfg.Redis.TLSMode = getString(
		lookup, "AUTHCORE_REDIS_TLS_MODE", defaultRedisTLSMode,
	)

	switch cfg.Redis.TLSMode {
	case "disable", "verify-full":
	default:
		return cfg, fmt.Errorf(
			"AUTHCORE_REDIS_TLS_MODE must be disable or verify-full",
		)
	}

	if cfg.Environment == "production" &&
		cfg.Redis.TLSMode != "verify-full" {
		return cfg, fmt.Errorf(
			"production requires AUTHCORE_REDIS_TLS_MODE=verify-full",
		)
	}

	cfg.Redis.TLSRootCert = getString(
		lookup, "AUTHCORE_REDIS_TLS_ROOT_CERT", "",
	)

	if cfg.Redis.TLSMode == "verify-full" &&
		cfg.Redis.TLSRootCert == "" {
		return cfg, fmt.Errorf(
			"AUTHCORE_REDIS_TLS_ROOT_CERT is required when Redis TLS mode is verify-full",
		)
	}

	cfg.RateLimit.HMACActiveKeyID, err = required(
		lookup, "AUTHCORE_RATE_LIMIT_HMAC_ACTIVE_KEY_ID",
	)
	if err != nil {
		return cfg, err
	}
	encodedKeys, err := required(lookup, "AUTHCORE_RATE_LIMIT_HMAC_KEYS")
	if err != nil {
		return cfg, err
	}
	cfg.RateLimit.HMACKeys, err = parseRateLimitHMACKeys(encodedKeys)
	if err != nil {
		return cfg, err
	}
	activeFound := false
	for _, key := range cfg.RateLimit.HMACKeys {
		if key.ID == cfg.RateLimit.HMACActiveKeyID {
			activeFound = true
		}
	}
	if !activeFound {
		return cfg, fmt.Errorf("active rate limit HMAC key ID is not present in AUTHCORE_RATE_LIMIT_HMAC_KEYS")
	}
	cfg.RateLimit.PolicyFile = getString(lookup, "AUTHCORE_RATE_LIMIT_POLICY_FILE", "")
	trustedProxies := getString(lookup, "AUTHCORE_RATE_LIMIT_TRUSTED_PROXIES", "")
	if trustedProxies != "" {
		for _, cidr := range strings.Split(trustedProxies, ",") {
			cidr = strings.TrimSpace(cidr)
			_, network, err := net.ParseCIDR(cidr)
			if err != nil {
				return cfg, fmt.Errorf("AUTHCORE_RATE_LIMIT_TRUSTED_PROXIES contains an invalid CIDR")
			}
			prefix, _ := network.Mask.Size()
			if prefix == 0 {
				return cfg, fmt.Errorf("AUTHCORE_RATE_LIMIT_TRUSTED_PROXIES cannot trust a universal CIDR")
			}
			cfg.RateLimit.TrustedProxies = append(cfg.RateLimit.TrustedProxies, cidr)
		}
	}

	return cfg, nil
}

func getString(
	lookup environmentLookup,
	key string,
	defaultValue string,
) string {
	value, exists := lookup(key)

	if !exists || strings.TrimSpace(value) == "" {
		return defaultValue
	}

	return strings.TrimSpace(value)
}

func required(lookup environmentLookup, key string) (string, error) {
	value, exists := lookup(key)

	if !exists || strings.TrimSpace(value) == "" {
		return "", fmt.Errorf("%s is required", key)
	}

	return value, nil
}

func getInt(
	lookup environmentLookup,
	key string,
	defaultValue string,
) (int, error) {
	value := getString(lookup, key, defaultValue)

	result, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer", key)
	}

	return result, nil
}

func getDuration(
	lookup environmentLookup,
	key string,
	defaultValue string,
) (time.Duration, error) {
	value := getString(lookup, key, defaultValue)

	result, err := time.ParseDuration(value)
	if err != nil || result <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration", key)
	}

	return result, nil
}

func validateAddress(key string, address string) error {
	host, portText, err := net.SplitHostPort(address)
	if err != nil || host == "" {
		return fmt.Errorf("%s must be a valid host:port address", key)
	}

	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("%s must contain a valid port", key)
	}

	return nil
}

func parseRateLimitHMACKeys(value string) ([]RateLimitHMACKey, error) {
	parts := strings.Split(value, ";")
	if len(parts) == 0 || len(parts) > 3 {
		return nil, fmt.Errorf("AUTHCORE_RATE_LIMIT_HMAC_KEYS must contain 1 to 3 key versions")
	}
	keys := make([]RateLimitHMACKey, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, part := range parts {
		pair := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(pair) != 2 || len(pair[0]) < 2 || len(pair[0]) > 16 {
			return nil, fmt.Errorf("AUTHCORE_RATE_LIMIT_HMAC_KEYS has an invalid key entry")
		}
		id := pair[0]
		encodedSecret := strings.TrimSpace(pair[1])
		for index, character := range id {
			valid := character >= 'a' && character <= 'z' || character >= '0' && character <= '9' || character == '-' || character == '_'
			if !valid || index == 0 && (character < 'a' || character > 'z') {
				return nil, fmt.Errorf("AUTHCORE_RATE_LIMIT_HMAC_KEYS has an invalid key ID")
			}
		}
		if _, exists := seen[id]; exists {
			return nil, fmt.Errorf("AUTHCORE_RATE_LIMIT_HMAC_KEYS contains a duplicate key ID")
		}
		seen[id] = struct{}{}
		secret, err := base64.RawURLEncoding.DecodeString(encodedSecret)
		if err != nil || len(secret) < 32 || len(secret) > 128 {
			return nil, fmt.Errorf("rate limit HMAC key %q must be valid base64url encoding of between 32 and 128 bytes", id)
		}
		keys = append(keys, RateLimitHMACKey{ID: id, Secret: secret})
	}
	return keys, nil
}

// SafeSummary deliberately excludes all credentials.
func (cfg Config) SafeSummary() string {
	return fmt.Sprintf(
		"environment=%s server=%s database=%s:%d/%s redis=%s credentials=[REDACTED]",
		cfg.Environment,
		cfg.Server.Address,
		cfg.Database.Host,
		cfg.Database.Port,
		cfg.Database.Name,
		cfg.Redis.Address,
	)
}

func getInt64(
	lookup environmentLookup,
	key string,
	defaultValue string,
) (int64, error) {
	value := getString(lookup, key, defaultValue)

	result, err := strconv.ParseInt(value, 10, 64)
	if err != nil || result < 1 || result > 10*1024*1024 {
		return 0, fmt.Errorf(
			"%s must be between 1 and 10485760 bytes",
			key,
		)
	}

	return result, nil
}
