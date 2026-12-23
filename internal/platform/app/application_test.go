package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/dev-gopi/authcore/internal/platform/cache"
	"github.com/dev-gopi/authcore/internal/platform/config"

	_ "github.com/jackc/pgx/v5/stdlib"
	redisclient "github.com/redis/go-redis/v9"
)

func testConfig(address string) config.Config {
	return config.Config{
		Environment: "test",
		Server: config.ServerConfig{
			Address:         address,
			ReadTimeout:     10 * time.Second,
			WriteTimeout:    30 * time.Second,
			ShutdownTimeout: 5 * time.Second,
			MaxBodyBytes:    1 << 20,
		},
		Database: config.DatabaseConfig{
			Host:     "127.0.0.1",
			Port:     15432,
			Name:     "authcore",
			User:     "authcore_app",
			Password: "test-database-password",
		},
		Redis: config.RedisConfig{
			Address:  "127.0.0.1:16379",
			Password: "test-redis-password",
		},
		Health: config.HealthConfig{
			CheckTimeout: 250 * time.Millisecond,
		},
		RateLimit: config.RateLimitConfig{
			HMACActiveKeyID: "v1",
			HMACKeys:        []config.RateLimitHMACKey{{ID: "v1", Secret: []byte("0123456789abcdef0123456789abcdef")}},
		},
	}
}

func testSQLPool(t *testing.T) *sql.DB {
	t.Helper()

	pool, err := sql.Open(
		"pgx",
		"postgres://authcore_test:authcore_test@127.0.0.1:1/authcore_test?sslmode=disable",
	)
	if err != nil {
		t.Fatalf("create test SQL pool: %v", err)
	}

	t.Cleanup(func() {
		if err := pool.Close(); err != nil {
			t.Errorf("close test SQL pool: %v", err)
		}
	})

	return pool
}

func testRedisClient(t *testing.T) *cache.Redis {
	t.Helper()

	client := redisclient.NewClient(&redisclient.Options{
		Addr: "127.0.0.1:1",
	})

	store, err := cache.NewRedis(
		client,
		"authcore:",
		"test",
	)
	if err != nil {
		_ = client.Close()
		t.Fatalf("create test Redis adapter: %v", err)
	}

	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("close test Redis adapter: %v", err)
		}
	})

	return store
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func closeHTTPResponse(t *testing.T, response *http.Response) {
	t.Helper()

	if response == nil || response.Body == nil {
		return
	}

	if _, err := io.Copy(io.Discard, response.Body); err != nil {
		t.Errorf("drain HTTP response body: %v", err)
	}

	if err := response.Body.Close(); err != nil {
		t.Errorf("close HTTP response body: %v", err)
	}
}

func TestNewDependenciesInitializesRateLimitPolicies(t *testing.T) {
	dependencies, err := NewDependencies(
		testConfig("127.0.0.1:8080"),
		testLogger(),
		testSQLPool(t),
		testRedisClient(t),
	)
	if err != nil {
		t.Fatalf("NewDependencies() error = %v", err)
	}
	if dependencies.RateLimiter == nil {
		t.Fatal("rate limit middleware was not initialized")
	}
	if _, err := dependencies.RateLimiter.ForPolicy("login"); err != nil {
		t.Fatalf("login policy was not registered: %v", err)
	}
	if _, err := dependencies.RateLimiter.ForPolicy("otp-send"); err != nil {
		t.Fatalf("OTP send policy was not registered: %v", err)
	}
}

func TestNewDependenciesRejectsNilLogger(t *testing.T) {
	_, err := NewDependencies(testConfig("127.0.0.1:8080"), nil, testSQLPool(t), testRedisClient(t))

	if err == nil {
		t.Fatal("expected error for nil logger")
	}
}

func TestNewDependenciesRejectsMissingEnvironment(t *testing.T) {
	cfg := testConfig("127.0.0.1:8080")
	cfg.Environment = ""

	_, err := NewDependencies(cfg, testLogger(), testSQLPool(t), testRedisClient(t))

	if err == nil {
		t.Fatal("expected error for missing environment")
	}
}

func TestNewDependenciesRejectsInvalidHealthTimeout(t *testing.T) {
	cfg := testConfig("127.0.0.1:8080")
	cfg.Health.CheckTimeout = 11 * time.Second

	_, err := NewDependencies(cfg, testLogger(), testSQLPool(t), testRedisClient(t))
	if err == nil {
		t.Fatal("expected error for health timeout above the supported maximum")
	}
}

func TestNewDependenciesRejectsNilDatabase(t *testing.T) {
	_, err := NewDependencies(
		testConfig("127.0.0.1:8080"),
		testLogger(),
		nil,
		testRedisClient(t),
	)

	if err == nil {
		t.Fatal("expected error for nil database")
	}
}

func TestNewDependenciesRejectsNilRedisClient(t *testing.T) {
	_, err := NewDependencies(
		testConfig("127.0.0.1:8080"),
		testLogger(),
		testSQLPool(t),
		nil,
	)

	if err == nil {
		t.Fatal("expected error for nil Redis client")
	}
}

func TestNewRejectsNilDependencies(t *testing.T) {
	_, err := New(nil)

	if err == nil {
		t.Fatal("expected error for nil dependencies")
	}
}

func TestNewRejectsInvalidRequestBodyLimit(t *testing.T) {
	cfg := testConfig("127.0.0.1:8080")
	cfg.Server.MaxBodyBytes = 0

	dependencies, err := NewDependencies(cfg, testLogger(), testSQLPool(t), testRedisClient(t))
	if err != nil {
		t.Fatalf("unexpected dependency error: %v", err)
	}

	_, err = New(dependencies)
	if err == nil {
		t.Fatal("expected invalid request body limit error")
	}
}

func TestApplicationStartsRegistersRoutesAndShutsDown(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve test port: %v", err)
	}

	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatalf("release test port: %v", err)
	}

	dependencies, err := NewDependencies(testConfig(address), testLogger(), testSQLPool(t), testRedisClient(t))
	if err != nil {
		t.Fatalf("create dependencies: %v", err)
	}

	application, err := New(dependencies)
	if err != nil {
		t.Fatalf("create application: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)

	go func() {
		done <- application.Run(ctx)
	}()

	client := &http.Client{
		Timeout: 500 * time.Millisecond,
	}

	baseURL := "http://" + address
	deadline := time.Now().Add(5 * time.Second)

	var rootResponse *http.Response

	for time.Now().Before(deadline) {
		response, requestErr := client.Get(baseURL + "/")
		if requestErr == nil {
			if response.StatusCode == http.StatusOK {
				rootResponse = response
				break
			}

			response.Body.Close()
		}

		select {
		case runErr := <-done:
			t.Fatalf("application stopped unexpectedly: %v", runErr)
		default:
		}

		time.Sleep(50 * time.Millisecond)
	}

	if rootResponse == nil {
		t.Fatal("HTTP server did not register or serve GET /")
	}

	if got := rootResponse.Header.Get("Content-Type"); got != "application/json; charset=utf-8" {
		closeHTTPResponse(t, rootResponse)
		t.Fatalf("Content-Type = %q", got)
	}

	if got := rootResponse.Header.Get("Cache-Control"); got != "no-store" {
		closeHTTPResponse(t, rootResponse)
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}

	if got := rootResponse.Header.Get("X-Request-ID"); got == "" {
		closeHTTPResponse(t, rootResponse)
		t.Fatal("expected X-Request-ID response header")
	}

	var statusBody struct {
		Service string `json:"service"`
		Status  string `json:"status"`
	}

	if err := json.NewDecoder(rootResponse.Body).Decode(&statusBody); err != nil {
		closeHTTPResponse(t, rootResponse)
		t.Fatalf("decode status response: %v", err)
	}

	closeHTTPResponse(t, rootResponse)

	if statusBody.Service != "authcore-api" {
		t.Errorf("service = %q, want authcore-api", statusBody.Service)
	}

	if statusBody.Status != "running" {
		t.Errorf("status = %q, want running", statusBody.Status)
	}

	// Liveness must remain independent of PostgreSQL and Redis availability.
	liveResponse, err := client.Get(baseURL + "/health/live")
	if err != nil {
		t.Fatalf("send liveness request: %v", err)
	}
	if liveResponse.StatusCode != http.StatusOK {
		closeHTTPResponse(t, liveResponse)
		t.Fatalf("liveness status = %d, want %d", liveResponse.StatusCode, http.StatusOK)
	}
	var liveBody struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(liveResponse.Body).Decode(&liveBody); err != nil {
		closeHTTPResponse(t, liveResponse)
		t.Fatalf("decode liveness response: %v", err)
	}
	closeHTTPResponse(t, liveResponse)
	if liveBody.Status != "alive" {
		t.Fatalf("liveness status body = %q, want alive", liveBody.Status)
	}

	// The test adapters point at a closed local port, so readiness must fail
	// safely without exposing dependency error details.
	readyResponse, err := client.Get(baseURL + "/health/ready")
	if err != nil {
		t.Fatalf("send readiness request: %v", err)
	}
	if readyResponse.StatusCode != http.StatusServiceUnavailable {
		closeHTTPResponse(t, readyResponse)
		t.Fatalf("readiness status = %d, want %d", readyResponse.StatusCode, http.StatusServiceUnavailable)
	}
	readyBytes, err := io.ReadAll(readyResponse.Body)
	closeHTTPResponse(t, readyResponse)
	if err != nil {
		t.Fatalf("read readiness response: %v", err)
	}
	if strings.Contains(string(readyBytes), "connection refused") || strings.Contains(string(readyBytes), "test-database-password") {
		t.Fatal("readiness response exposed internal dependency details")
	}

	// Verify the router rejects unsupported methods.
	postRequest, err := http.NewRequest(
		http.MethodPost,
		baseURL+"/",
		nil,
	)
	if err != nil {
		t.Fatalf("create POST request: %v", err)
	}

	postResponse, err := client.Do(postRequest)
	if err != nil {
		t.Fatalf("send POST request: %v", err)
	}

	if postResponse.StatusCode != http.StatusMethodNotAllowed {
		closeHTTPResponse(t, postResponse)
		t.Fatalf(
			"POST / status = %d, want %d",
			postResponse.StatusCode,
			http.StatusMethodNotAllowed,
		)
	}

	if !strings.Contains(postResponse.Header.Get("Allow"), http.MethodGet) {
		closeHTTPResponse(t, postResponse)
		t.Fatalf("Allow header does not contain GET: %q",
			postResponse.Header.Get("Allow"))
	}

	closeHTTPResponse(t, postResponse)

	// Verify unknown routes return 404.
	unknownResponse, err := client.Get(baseURL + "/unknown")
	if err != nil {
		t.Fatalf("send unknown route request: %v", err)
	}

	if unknownResponse.StatusCode != http.StatusNotFound {
		closeHTTPResponse(t, unknownResponse)
		t.Fatalf(
			"unknown route status = %d, want %d",
			unknownResponse.StatusCode,
			http.StatusNotFound,
		)
	}

	closeHTTPResponse(t, unknownResponse)

	// Close idle client connections before requesting server shutdown.
	client.CloseIdleConnections()

	// Verify graceful application shutdown.
	cancel()

	select {
	case runErr := <-done:
		if runErr != nil {
			t.Fatalf("application shutdown failed: %v", runErr)
		}

	case <-time.After(6 * time.Second):
		t.Fatal("application shutdown timed out")
	}
}
