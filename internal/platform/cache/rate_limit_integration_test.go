package cache

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dev-gopi/authcore/internal/platform/config"
)

func TestRedisRateLimitIntegration(t *testing.T) {
	if os.Getenv("AUTHCORE_RUN_REDIS_INTEGRATION") != "1" {
		t.Skip("set AUTHCORE_RUN_REDIS_INTEGRATION=1 to enable")
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("load application configuration: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	store, err := OpenRedis(ctx, cfg.Redis, cfg.Environment)
	if err != nil {
		t.Fatalf("open Redis connection: %v", err)
	}

	v1, err := NewRateLimitKeyRing("v1", []RateLimitKeyVersion{{ID: "v1", Secret: []byte(strings.Repeat("1", 32))}})
	if err != nil {
		t.Fatal(err)
	}
	v2WithPrevious, err := NewRateLimitKeyRing("v2", []RateLimitKeyVersion{
		{ID: "v1", Secret: []byte(strings.Repeat("1", 32))},
		{ID: "v2", Secret: []byte(strings.Repeat("2", 32))},
	})
	if err != nil {
		t.Fatal(err)
	}
	v2Only, err := NewRateLimitKeyRing("v2", []RateLimitKeyVersion{
		{ID: "v2", Secret: []byte(strings.Repeat("2", 32))},
	})
	if err != nil {
		t.Fatal(err)
	}

	identifier := fmt.Sprintf("rate-limit-integration-%d", time.Now().UnixNano())
	policyNames := []string{"ratelimit-capacity", "ratelimit-other", "ratelimit-concurrent", "ratelimit-multidimension", "ratelimit-rotation", "ratelimit-progressive"}
	t.Cleanup(func() {
		cleanupContext, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		for _, policy := range policyNames {
			for _, dimension := range []RateLimitDimension{
				{Name: "ip", Identifier: identifier},
				{Name: "ip", Identifier: identifier + "-concurrent"},
				{Name: "ip", Identifier: identifier + "-progressive"},
				{Name: "identity", Identifier: identifier + "-identity"},
			} {
				for _, ring := range []RateLimitKeyRing{v1, v2WithPrevious} {
					keys, keyErr := store.rateLimitRedisKeys(policy, dimension, ring)
					if keyErr != nil {
						t.Errorf("build cleanup keys: %v", keyErr)
						continue
					}
					if deleteErr := store.client.Del(cleanupContext, keys...).Err(); deleteErr != nil {
						t.Errorf("delete rate limit keys: %v", deleteErr)
					}
				}
			}
		}
		if closeErr := store.Close(); closeErr != nil {
			t.Errorf("close Redis connection: %v", closeErr)
		}
	})

	rule := RateLimitRule{Requests: 1, Window: time.Hour, Burst: 3}
	dimension := RateLimitDimension{Name: "ip", Identifier: identifier, Rule: rule}

	t.Run("enforces token bucket capacity", func(t *testing.T) {
		for index := 0; index < rule.Burst; index++ {
			result, err := store.ConsumeRateLimitDimensions(ctx, policyNames[0], []RateLimitDimension{dimension}, v1)
			if err != nil || !result.Allowed {
				t.Fatalf("request %d should be allowed; result=%+v err=%v", index+1, result, err)
			}
			expectedRemaining := rule.Burst - index - 1
			if result.Remaining != expectedRemaining {
				t.Fatalf("remaining = %d, want %d", result.Remaining, expectedRemaining)
			}
		}
		result, err := store.ConsumeRateLimitDimensions(ctx, policyNames[0], []RateLimitDimension{dimension}, v1)
		if err != nil {
			t.Fatalf("ConsumeRateLimitDimensions() error: %v", err)
		}
		if result.Allowed || result.RetryAfter <= 0 || result.Remaining != 0 {
			t.Fatalf("unexpected rejection result: %+v", result)
		}
	})

	t.Run("isolates policies for the same identity", func(t *testing.T) {
		result, err := store.ConsumeRateLimitDimensions(ctx, policyNames[1], []RateLimitDimension{dimension}, v1)
		if err != nil || !result.Allowed {
			t.Fatalf("separate policy should have a fresh bucket; result=%+v err=%v", result, err)
		}
	})

	t.Run("enforces every dimension atomically", func(t *testing.T) {
		ipRule := RateLimitRule{Requests: 1, Window: time.Hour, Burst: 2}
		identityRule := RateLimitRule{Requests: 1, Window: time.Hour, Burst: 1}
		dimensions := []RateLimitDimension{
			{Name: "ip", Identifier: identifier, Rule: ipRule},
			{Name: "identity", Identifier: identifier + "-identity", Rule: identityRule},
		}
		first, err := store.ConsumeRateLimitDimensions(ctx, policyNames[3], dimensions, v1)
		if err != nil || !first.Allowed {
			t.Fatalf("first request should pass: result=%+v err=%v", first, err)
		}
		ipKeys, err := store.rateLimitRedisKeys(policyNames[3], dimensions[0], v1)
		if err != nil {
			t.Fatalf("build IP bucket key: %v", err)
		}

		beforeRejected, err := store.client.HGet(ctx, ipKeys[0], "tokens").Float64()
		if err != nil {
			t.Fatalf("read IP bucket before rejected request: %v", err)
		}

		second, err := store.ConsumeRateLimitDimensions(ctx, policyNames[3], dimensions, v1)
		if err != nil || second.Allowed {
			t.Fatalf("identity dimension should reject second request: result=%+v err=%v", second, err)
		}

		afterRejected, err := store.client.HGet(ctx, ipKeys[0], "tokens").Float64()
		if err != nil {
			t.Fatalf("read IP bucket after rejected request: %v", err)
		}

		if afterRejected+0.000001 < beforeRejected {
			t.Fatalf(
				"IP bucket was consumed despite another dimension rejecting: before=%f after=%f",
				beforeRejected,
				afterRejected,
			)
		}
	})

	t.Run("preserves old buckets during HMAC key rotation", func(t *testing.T) {
		rotationDimension := RateLimitDimension{Name: "identity", Identifier: identifier + "-identity", Rule: rule}
		for index := 0; index < rule.Burst; index++ {
			result, err := store.ConsumeRateLimitDimensions(ctx, policyNames[4], []RateLimitDimension{rotationDimension}, v1)
			if err != nil || !result.Allowed {
				t.Fatalf("pre-rotation request %d failed: result=%+v err=%v", index+1, result, err)
			}
		}
		result, err := store.ConsumeRateLimitDimensions(ctx, policyNames[4], []RateLimitDimension{rotationDimension}, v2WithPrevious)
		if err != nil {
			t.Fatalf("post-rotation check failed: %v", err)
		}
		if result.Allowed {
			t.Fatal("old version bucket must continue enforcing during rotation overlap")
		}
		result, err = store.ConsumeRateLimitDimensions(ctx, policyNames[4], []RateLimitDimension{rotationDimension}, v2Only)
		if err != nil {
			t.Fatalf("post-rotation continuity check failed: %v", err)
		}
		if result.Allowed {
			t.Fatal("new key bucket must inherit depleted state before previous key removal")
		}
	})

	t.Run("progressive delay is bounded and reports no remaining capacity", func(t *testing.T) {
		progressive := RateLimitDimension{
			Name: "ip", Identifier: identifier + "-progressive",
			Rule:                RateLimitRule{Requests: 3600, Window: time.Hour, Burst: 1},
			MaxProgressiveDelay: 3 * time.Second,
		}
		first, err := store.ConsumeRateLimitDimensions(ctx, "ratelimit-progressive", []RateLimitDimension{progressive}, v1)
		if err != nil || !first.Allowed {
			t.Fatalf("initial request should pass: result=%+v err=%v", first, err)
		}
		second, err := store.ConsumeRateLimitDimensions(ctx, "ratelimit-progressive", []RateLimitDimension{progressive}, v1)
		if err != nil {
			t.Fatalf("second request error: %v", err)
		}
		if second.Allowed || second.RetryAfter <= 0 || second.RetryAfter > 4*time.Second || second.Remaining != 0 {
			t.Fatalf("unexpected initial progressive rejection: %+v", second)
		}
		third, err := store.ConsumeRateLimitDimensions(ctx, "ratelimit-progressive", []RateLimitDimension{progressive}, v1)
		if err != nil {
			t.Fatalf("third request error: %v", err)
		}
		if third.Allowed || third.RetryAfter <= second.RetryAfter || third.RetryAfter > 4*time.Second || third.Remaining != 0 {
			t.Fatalf("progressive delay did not increase safely: first=%s next=%+v", second.RetryAfter, third)
		}
	})

	t.Run("concurrent requests cannot exceed burst", func(t *testing.T) {
		const concurrentRequests = 64
		const concurrentBurst = 10
		concurrentDimension := RateLimitDimension{
			Name: "ip", Identifier: identifier + "-concurrent",
			Rule: RateLimitRule{Requests: 1, Window: time.Hour, Burst: concurrentBurst},
		}
		var allowed atomic.Int64
		var waitGroup sync.WaitGroup
		errorsChannel := make(chan error, concurrentRequests)
		for index := 0; index < concurrentRequests; index++ {
			waitGroup.Add(1)
			go func() {
				defer waitGroup.Done()
				result, err := store.ConsumeRateLimitDimensions(ctx, policyNames[2], []RateLimitDimension{concurrentDimension}, v1)
				if err != nil {
					errorsChannel <- err
					return
				}
				if result.Allowed {
					allowed.Add(1)
				}
			}()
		}
		waitGroup.Wait()
		close(errorsChannel)
		for err := range errorsChannel {
			t.Errorf("concurrent operation error: %v", err)
		}
		if got := allowed.Load(); got != concurrentBurst {
			t.Fatalf("concurrent allowed requests = %d, want %d", got, concurrentBurst)
		}
	})
	t.Log("Redis HMAC token buckets, key rotation, policy isolation, multidimensional atomicity and concurrency verified")
}
