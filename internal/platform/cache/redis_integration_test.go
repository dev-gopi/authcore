package cache

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/dev-gopi/authcore/internal/platform/config"
)

func TestRedisConnectionIntegration(t *testing.T) {
	if os.Getenv("AUTHCORE_RUN_REDIS_INTEGRATION") != "1" {
		t.Skip("set AUTHCORE_RUN_REDIS_INTEGRATION=1 to enable")
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("load application configuration: %v", err)
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		15*time.Second,
	)
	defer cancel()

	client, err := OpenRedis(ctx, cfg.Redis, cfg.Environment)
	if err != nil {
		t.Fatalf("open Redis connection: %v", err)
	}

	defer func() {
		if err := client.Close(); err != nil {
			t.Errorf("close Redis connection: %v", err)
		}
	}()

	if err := client.Ping(ctx); err != nil {
		t.Fatalf("Redis ping failed: %v", err)
	}

	if client.KeyPrefix() != cfg.Redis.KeyPrefix+cfg.Environment+":" {
		t.Fatalf(
			"key prefix = %q, expected environment-scoped prefix",
			client.KeyPrefix(),
		)
	}

	poolStats := client.PoolStats()

	t.Log("Redis connectivity verified")
	t.Logf("Redis address: %s", cfg.Redis.Address)
	t.Logf("Configured pool size: %d", cfg.Redis.PoolSize)
	t.Logf("Pool total connections: %d", poolStats.TotalConns)
}
