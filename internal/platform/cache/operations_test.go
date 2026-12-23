package cache

import (
	"context"
	"testing"
	"time"

	redisclient "github.com/redis/go-redis/v9"
)

func newUnconnectedRedis(t *testing.T) *Redis {
	t.Helper()

	rawClient := redisclient.NewClient(&redisclient.Options{
		Addr: "127.0.0.1:1",
	})

	instance, err := NewRedis(
		rawClient,
		"authcore:",
		"test",
	)
	if err != nil {
		_ = rawClient.Close()
		t.Fatalf("create Redis adapter: %v", err)
	}

	t.Cleanup(func() {
		if err := instance.Close(); err != nil {
			t.Errorf("close Redis adapter: %v", err)
		}
	})

	return instance
}

func TestRedisOperationsRejectNilReceiver(t *testing.T) {
	var instance *Redis
	ctx := context.Background()

	if _, err := instance.Get(
		ctx,
		"identity",
		"session",
		"123",
	); err == nil {
		t.Fatal("Get() expected an initialization error")
	}

	if err := instance.Set(
		ctx,
		"identity",
		"session",
		"123",
		[]byte("value"),
		time.Minute,
	); err == nil {
		t.Fatal("Set() expected an initialization error")
	}

	if err := instance.Delete(
		ctx,
		"identity",
		"session",
		"123",
	); err == nil {
		t.Fatal("Delete() expected an initialization error")
	}
}

func TestRedisOperationsRejectNilContext(t *testing.T) {
	instance := newUnconnectedRedis(t)

	if _, err := instance.Get(
		nil,
		"identity",
		"session",
		"123",
	); err == nil {
		t.Fatal("Get() expected a context error")
	}

	if err := instance.Set(
		nil,
		"identity",
		"session",
		"123",
		[]byte("value"),
		time.Minute,
	); err == nil {
		t.Fatal("Set() expected a context error")
	}

	if err := instance.Delete(
		nil,
		"identity",
		"session",
		"123",
	); err == nil {
		t.Fatal("Delete() expected a context error")
	}
}

func TestRedisOperationsRejectUninitializedClient(t *testing.T) {
	instance := &Redis{
		keyPrefix: "authcore:test:",
	}
	ctx := context.Background()

	if _, err := instance.Get(
		ctx,
		"identity",
		"session",
		"123",
	); err == nil {
		t.Fatal("Get() expected a client initialization error")
	}

	if err := instance.Set(
		ctx,
		"identity",
		"session",
		"123",
		[]byte("value"),
		time.Minute,
	); err == nil {
		t.Fatal("Set() expected a client initialization error")
	}

	if err := instance.Delete(
		ctx,
		"identity",
		"session",
		"123",
	); err == nil {
		t.Fatal("Delete() expected a client initialization error")
	}
}

func TestRedisSetRequiresPositiveTTL(t *testing.T) {
	instance := newUnconnectedRedis(t)
	ctx := context.Background()

	tests := []struct {
		name string
		ttl  time.Duration
	}{
		{
			name: "zero TTL",
			ttl:  0,
		},
		{
			name: "negative TTL",
			ttl:  -time.Second,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := instance.Set(
				ctx,
				"identity",
				"session",
				"123",
				[]byte("value"),
				test.ttl,
			)

			if err == nil {
				t.Fatal("expected TTL validation error")
			}
		})
	}
}

func TestRedisOperationsRejectInvalidNamespace(t *testing.T) {
	instance := newUnconnectedRedis(t)
	ctx := context.Background()

	if _, err := instance.Get(
		ctx,
		"Identity",
		"session",
		"123",
	); err == nil {
		t.Fatal("Get() expected invalid namespace error")
	}

	if err := instance.Set(
		ctx,
		"Identity",
		"session",
		"123",
		[]byte("value"),
		time.Minute,
	); err == nil {
		t.Fatal("Set() expected invalid namespace error")
	}

	if err := instance.Delete(
		ctx,
		"Identity",
		"session",
		"123",
	); err == nil {
		t.Fatal("Delete() expected invalid namespace error")
	}
}
