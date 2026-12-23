package cache

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"
)

func testRateLimitKeyRing(t *testing.T) RateLimitKeyRing {
	t.Helper()
	ring, err := NewRateLimitKeyRing("v2", []RateLimitKeyVersion{
		{ID: "v1", Secret: []byte(strings.Repeat("a", 32))},
		{ID: "v2", Secret: []byte(strings.Repeat("b", 32))},
	})
	if err != nil {
		t.Fatalf("NewRateLimitKeyRing() error = %v", err)
	}
	return ring
}

func TestRateLimitRuleValidation(t *testing.T) {
	tests := []struct {
		name  string
		rule  RateLimitRule
		valid bool
	}{
		{name: "valid", rule: RateLimitRule{Requests: 100, Window: time.Minute, Burst: 20}, valid: true},
		{name: "minimum", rule: RateLimitRule{Requests: 1, Window: time.Millisecond, Burst: 1}, valid: true},
		{name: "zero requests", rule: RateLimitRule{Window: time.Minute, Burst: 10}},
		{name: "negative requests", rule: RateLimitRule{Requests: -1, Window: time.Minute, Burst: 10}},
		{name: "zero window", rule: RateLimitRule{Requests: 10, Burst: 10}},
		{name: "sub millisecond window", rule: RateLimitRule{Requests: 10, Window: time.Microsecond, Burst: 10}},
		{name: "negative window", rule: RateLimitRule{Requests: 10, Window: -time.Second, Burst: 10}},
		{name: "window too large", rule: RateLimitRule{Requests: 10, Window: 366 * 24 * time.Hour, Burst: 10}},
		{name: "zero burst", rule: RateLimitRule{Requests: 10, Window: time.Minute}},
		{name: "negative burst", rule: RateLimitRule{Requests: 10, Window: time.Minute, Burst: -1}},
		{name: "too many requests", rule: RateLimitRule{Requests: maxRateLimitRequests + 1, Window: time.Minute, Burst: 10}},
		{name: "too much burst", rule: RateLimitRule{Requests: 10, Window: time.Minute, Burst: maxRateLimitBurst + 1}},
		{name: "ttl overflow", rule: RateLimitRule{Requests: 1, Window: 365 * 24 * time.Hour, Burst: maxRateLimitBurst}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := test.rule.Validate()
			if test.valid && err != nil {
				t.Fatalf("Validate() error = %v", err)
			}
			if !test.valid && err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestRateLimitRuleCalculatesExpiration(t *testing.T) {
	window, ttl, err := (RateLimitRule{Requests: 10, Window: time.Minute, Burst: 20}).validate()
	if err != nil {
		t.Fatalf("validate() error = %v", err)
	}
	if window != 60000 || ttl != 120000 {
		t.Fatalf("window/ttl = %d/%d, want 60000/120000", window, ttl)
	}
}

func TestRateLimitKeyRingValidationAndDefensiveCopy(t *testing.T) {
	secret := []byte(strings.Repeat("x", 32))
	ring, err := NewRateLimitKeyRing("v1", []RateLimitKeyVersion{{ID: "v1", Secret: secret}})
	if err != nil {
		t.Fatalf("NewRateLimitKeyRing() error = %v", err)
	}
	secret[0] = 'z'
	versions := ring.Versions()
	if versions[0].Secret[0] != 'x' {
		t.Fatal("key ring must copy key material")
	}
	versions[0].Secret[0] = 'z'
	if ring.Versions()[0].Secret[0] != 'x' {
		t.Fatal("Versions() must return a defensive copy")
	}

	invalid := []struct {
		name string
		id   string
		keys []RateLimitKeyVersion
	}{
		{name: "missing active", id: "v2", keys: []RateLimitKeyVersion{{ID: "v1", Secret: make([]byte, 32)}}},
		{name: "short key", id: "v1", keys: []RateLimitKeyVersion{{ID: "v1", Secret: make([]byte, 31)}}},
		{name: "oversized key", id: "v1", keys: []RateLimitKeyVersion{{ID: "v1", Secret: make([]byte, 129)}}},
		{name: "duplicate id", id: "v1", keys: []RateLimitKeyVersion{{ID: "v1", Secret: make([]byte, 32)}, {ID: "v1", Secret: make([]byte, 32)}}},
		{name: "too many keys", id: "v1", keys: []RateLimitKeyVersion{{ID: "v1", Secret: make([]byte, 32)}, {ID: "v2", Secret: make([]byte, 32)}, {ID: "v3", Secret: make([]byte, 32)}, {ID: "v4", Secret: make([]byte, 32)}}},
	}
	for _, test := range invalid {
		t.Run(test.name, func(t *testing.T) {
			if _, err := NewRateLimitKeyRing(test.id, test.keys); err == nil {
				t.Fatal("expected key ring validation error")
			}
		})
	}
}

func TestRateLimitRedisKeysUseVersionedHMAC(t *testing.T) {
	instance := newUnconnectedRedis(t)
	ring := testRateLimitKeyRing(t)
	identifier := "private-user@example.test"
	dimension := RateLimitDimension{Name: "identity", Identifier: identifier}

	first, err := instance.rateLimitRedisKeys("login", dimension, ring)
	if err != nil {
		t.Fatalf("rateLimitRedisKeys() error = %v", err)
	}
	second, err := instance.rateLimitRedisKeys("login", dimension, ring)
	if err != nil {
		t.Fatalf("rateLimitRedisKeys() second call error = %v", err)
	}
	if len(first) != 2 || first[0] != second[0] || first[1] != second[1] {
		t.Fatal("same identity and key ring must produce stable versioned keys")
	}
	for _, key := range first {
		if strings.Contains(key, identifier) {
			t.Fatal("raw identity must not appear in Redis key")
		}
	}
	if first[0] == first[1] {
		t.Fatal("different HMAC versions must use different Redis keys")
	}

	otherPolicy, err := instance.rateLimitRedisKeys("registration", dimension, ring)
	if err != nil {
		t.Fatalf("other policy key error = %v", err)
	}
	if first[0] == otherPolicy[0] {
		t.Fatal("different policies must use different Redis keys")
	}
	otherIdentity, err := instance.rateLimitRedisKeys("login", RateLimitDimension{Name: "identity", Identifier: "other-user"}, ring)
	if err != nil {
		t.Fatalf("other identity key error = %v", err)
	}
	if first[0] == otherIdentity[0] {
		t.Fatal("different identities must use different Redis keys")
	}
	otherDimension, err := instance.rateLimitRedisKeys("login", RateLimitDimension{Name: "ip", Identifier: identifier}, ring)
	if err != nil {
		t.Fatalf("other dimension key error = %v", err)
	}
	if first[0] == otherDimension[0] {
		t.Fatal("HMAC input must be domain-separated by dimension")
	}
}

func TestRateLimitRedisKeysRejectInvalidInputs(t *testing.T) {
	instance := newUnconnectedRedis(t)
	ring := testRateLimitKeyRing(t)
	tests := []struct {
		name      string
		policy    string
		dimension RateLimitDimension
	}{
		{name: "empty policy", dimension: RateLimitDimension{Name: "ip", Identifier: "user"}},
		{name: "uppercase policy", policy: "Login", dimension: RateLimitDimension{Name: "ip", Identifier: "user"}},
		{name: "empty dimension", policy: "login", dimension: RateLimitDimension{Identifier: "user"}},
		{name: "empty identifier", policy: "login", dimension: RateLimitDimension{Name: "ip"}},
		{name: "whitespace identifier", policy: "login", dimension: RateLimitDimension{Name: "ip", Identifier: "  "}},
		{name: "oversized identifier", policy: "login", dimension: RateLimitDimension{Name: "ip", Identifier: strings.Repeat("x", 513)}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := instance.rateLimitRedisKeys(test.policy, test.dimension, ring); err == nil {
				t.Fatal("expected invalid key error")
			}
		})
	}
}

func TestConsumeRateLimitDimensionsRejectsInvalidInputs(t *testing.T) {
	instance := newUnconnectedRedis(t)
	ring := testRateLimitKeyRing(t)
	valid := RateLimitDimension{Name: "ip", Identifier: "127.0.0.1", Rule: RateLimitRule{Requests: 10, Window: time.Minute, Burst: 10}}

	var nilRedis *Redis
	if _, err := nilRedis.ConsumeRateLimitDimensions(context.Background(), "login", []RateLimitDimension{valid}, ring); err == nil {
		t.Fatal("nil Redis receiver must fail")
	}
	if _, err := instance.ConsumeRateLimitDimensions(nil, "login", []RateLimitDimension{valid}, ring); err == nil {
		t.Fatal("nil context must fail")
	}
	if _, err := instance.ConsumeRateLimitDimensions(context.Background(), "login", []RateLimitDimension{valid}, RateLimitKeyRing{}); err == nil {
		t.Fatal("missing key ring must fail")
	}
	if _, err := instance.ConsumeRateLimitDimensions(context.Background(), "login", nil, ring); err == nil {
		t.Fatal("empty dimensions must fail")
	}
	if _, err := instance.ConsumeRateLimitDimensions(context.Background(), "login", []RateLimitDimension{valid, valid}, ring); err == nil {
		t.Fatal("duplicate dimensions must fail")
	}
	if _, err := instance.ConsumeRateLimitDimensions(context.Background(), "login", []RateLimitDimension{{Name: "ip", Identifier: "127.0.0.1"}}, ring); err == nil {
		t.Fatal("invalid rule must fail before Redis access")
	}
}

func TestParseRateLimitScriptResult(t *testing.T) {
	result, err := parseRateLimitScriptResult([]interface{}{int64(1), int64(4), int64(0), int64(1200), int64(10)})
	if err != nil {
		t.Fatalf("parse result: %v", err)
	}
	if !result.Allowed || result.Remaining != 4 || result.RetryAfter != 0 || result.PolicyWindow != 1200*time.Millisecond || result.Limit != 10 {
		t.Fatalf("unexpected parsed result: %+v", result)
	}
}

func TestParseRateLimitScriptResultRejectsInvalidResponses(t *testing.T) {
	tests := []struct {
		name string
		raw  any
	}{
		{name: "wrong type", raw: "invalid"},
		{name: "missing fields", raw: []interface{}{int64(1), int64(2)}},
		{name: "bad field type", raw: []interface{}{int64(1), "two", int64(0), int64(0), int64(1)}},
		{name: "invalid allowed", raw: []interface{}{int64(2), int64(0), int64(0), int64(0), int64(1)}},
		{name: "negative remaining", raw: []interface{}{int64(1), int64(-1), int64(0), int64(0), int64(1)}},
		{name: "negative retry", raw: []interface{}{int64(0), int64(0), int64(-1), int64(0), int64(1)}},
		{name: "negative policy window", raw: []interface{}{int64(1), int64(0), int64(0), int64(-1), int64(1)}},
		{name: "zero policy window", raw: []interface{}{int64(1), int64(0), int64(0), int64(0), int64(1)}},
		{name: "negative limit", raw: []interface{}{int64(1), int64(0), int64(0), int64(1000), int64(-1)}},
		{name: "remaining above limit", raw: []interface{}{int64(1), int64(2), int64(0), int64(1000), int64(1)}},
		{name: "allowed with retry", raw: []interface{}{int64(1), int64(0), int64(1), int64(1000), int64(1)}},
		{name: "rejected without retry", raw: []interface{}{int64(0), int64(0), int64(0), int64(1000), int64(1)}},
		{name: "rejected with remaining", raw: []interface{}{int64(0), int64(1), int64(1), int64(1000), int64(1)}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := parseRateLimitScriptResult(test.raw); err == nil {
				t.Fatal("expected invalid response error")
			}
		})
	}
}

func TestRateLimitRuleTTLDoesNotOverflow(t *testing.T) {
	_, ttl, err := (RateLimitRule{Requests: 1, Window: time.Hour, Burst: 1}).validate()
	if err != nil {
		t.Fatalf("validate() error = %v", err)
	}
	if ttl <= 0 || ttl > math.MaxInt64/int64(time.Millisecond) {
		t.Fatalf("unexpected TTL: %d", ttl)
	}
}
