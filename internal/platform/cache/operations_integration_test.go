package cache

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/dev-gopi/authcore/internal/platform/config"
)

func TestRedisDataOperationsIntegration(t *testing.T) {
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

	store, err := OpenRedis(ctx, cfg.Redis, cfg.Environment)
	if err != nil {
		t.Fatalf("open Redis connection: %v", err)
	}

	defer func() {
		if err := store.Close(); err != nil {
			t.Errorf("close Redis connection: %v", err)
		}
	}()

	module := "integration"
	resource := "cache"
	identifier := fmt.Sprintf(
		"redis-operations-%d",
		time.Now().UnixNano(),
	)

	t.Run("missing key", func(t *testing.T) {
		_, err := store.Get(ctx, module, resource, identifier)

		if !errors.Is(err, ErrCacheMiss) {
			t.Fatalf("Get() error = %v, want ErrCacheMiss", err)
		}
	})

	payload := []byte("authcore-redis-integration-test")

	t.Run("set and get", func(t *testing.T) {
		if err := store.Set(
			ctx,
			module,
			resource,
			identifier,
			payload,
			time.Minute,
		); err != nil {
			t.Fatalf("Set() error: %v", err)
		}

		actual, err := store.Get(
			ctx,
			module,
			resource,
			identifier,
		)
		if err != nil {
			t.Fatalf("Get() error: %v", err)
		}

		if !bytes.Equal(actual, payload) {
			t.Fatalf("retrieved value = %q, want %q", actual, payload)
		}
	})

	t.Run("delete", func(t *testing.T) {
		if err := store.Delete(
			ctx,
			module,
			resource,
			identifier,
		); err != nil {
			t.Fatalf("Delete() error: %v", err)
		}

		_, err := store.Get(ctx, module, resource, identifier)

		if !errors.Is(err, ErrCacheMiss) {
			t.Fatalf("Get() error after deletion = %v, want ErrCacheMiss", err)
		}
	})

	expiringIdentifier := identifier + "-expiration"

	t.Run("automatic expiration", func(t *testing.T) {
		if err := store.Set(
			ctx,
			module,
			resource,
			expiringIdentifier,
			payload,
			100*time.Millisecond,
		); err != nil {
			t.Fatalf("Set() with expiration error: %v", err)
		}

		time.Sleep(200 * time.Millisecond)

		_, err := store.Get(
			ctx,
			module,
			resource,
			expiringIdentifier,
		)

		if !errors.Is(err, ErrCacheMiss) {
			t.Fatalf("Get() after expiration = %v, want ErrCacheMiss", err)
		}
	})

	t.Log("Redis Get, Set, Delete and expiration verified")
}
