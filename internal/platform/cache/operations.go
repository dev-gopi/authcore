package cache

import (
	"context"
	"errors"
	"fmt"
	"time"

	redisclient "github.com/redis/go-redis/v9"
)

// ErrCacheMiss indicates that a requested cache entry does not exist
// or has expired.
var ErrCacheMiss = errors.New("cache entry not found")

func (r *Redis) validateOperation(ctx context.Context) error {
	if r == nil || r.client == nil {
		return errors.New("Redis client is not initialized")
	}

	if ctx == nil {
		return errors.New("Redis operation context is required")
	}

	return nil
}

// Get retrieves a value using its environment-scoped namespace.
//
// It returns ErrCacheMiss when the key does not exist or has expired.
func (r *Redis) Get(
	ctx context.Context,
	module string,
	resource string,
	identifier string,
) ([]byte, error) {
	if err := r.validateOperation(ctx); err != nil {
		return nil, err
	}

	key, err := r.Key(module, resource, identifier)
	if err != nil {
		return nil, err
	}

	value, err := r.client.Get(ctx, key).Bytes()
	if errors.Is(err, redisclient.Nil) {
		return nil, ErrCacheMiss
	}

	if err != nil {
		return nil, fmt.Errorf("get Redis cache value: %w", err)
	}

	return value, nil
}

// Set stores a value using its environment-scoped namespace.
//
// A positive TTL is mandatory to prevent accidentally creating
// persistent cache entries.
func (r *Redis) Set(
	ctx context.Context,
	module string,
	resource string,
	identifier string,
	value []byte,
	ttl time.Duration,
) error {
	if err := r.validateOperation(ctx); err != nil {
		return err
	}

	if ttl <= 0 {
		return errors.New("Redis cache TTL must be positive")
	}

	key, err := r.Key(module, resource, identifier)
	if err != nil {
		return err
	}

	if err := r.client.Set(ctx, key, value, ttl).Err(); err != nil {
		return fmt.Errorf("set Redis cache value: %w", err)
	}

	return nil
}

// Delete removes a value using its environment-scoped namespace.
//
// Deleting a key that does not exist is not considered an error.
func (r *Redis) Delete(
	ctx context.Context,
	module string,
	resource string,
	identifier string,
) error {
	if err := r.validateOperation(ctx); err != nil {
		return err
	}

	key, err := r.Key(module, resource, identifier)
	if err != nil {
		return err
	}

	if err := r.client.Del(ctx, key).Err(); err != nil {
		return fmt.Errorf("delete Redis cache value: %w", err)
	}

	return nil
}
