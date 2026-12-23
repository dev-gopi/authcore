package cache

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	redisclient "github.com/redis/go-redis/v9"
)

// RateLimitRule defines a token bucket. Requests are replenished continuously
// over Window and Burst is the maximum bucket capacity.
type RateLimitRule struct {
	Requests int
	Window   time.Duration
	Burst    int
}

// Validate checks that a rule can be represented safely by the Redis script.
func (rule RateLimitRule) Validate() error {
	_, _, err := rule.validate()
	return err
}

// RateLimitResult is the aggregate outcome across all configured dimensions.
type RateLimitResult struct {
	Allowed      bool
	Remaining    int
	Limit        int
	RetryAfter   time.Duration
	PolicyWindow time.Duration
}

// RateLimitKeyVersion is a versioned HMAC key. Secret must contain at least
// 256 bits of cryptographically random key material.
type RateLimitKeyVersion struct {
	ID     string
	Secret []byte
}

// RateLimitKeyRing enforces every configured key version. During rotation,
// keep previous versions until every bucket created with them has expired.
type RateLimitKeyRing struct {
	activeID string
	versions []RateLimitKeyVersion
}

// NewRateLimitKeyRing validates and copies the key material so callers cannot
// mutate the ring after construction.
func NewRateLimitKeyRing(
	activeID string,
	versions []RateLimitKeyVersion,
) (RateLimitKeyRing, error) {
	var ring RateLimitKeyRing

	if !validRateLimitKeyID(activeID) {
		return ring, errors.New("invalid active rate limit HMAC key ID")
	}
	if len(versions) == 0 || len(versions) > 3 {
		return ring, errors.New("rate limit HMAC key ring must contain 1 to 3 versions")
	}

	seen := make(map[string]struct{}, len(versions))
	for _, version := range versions {
		if !validRateLimitKeyID(version.ID) {
			return ring, errors.New("invalid rate limit HMAC key ID")
		}
		if len(version.Secret) < 32 || len(version.Secret) > 128 {
			return ring, fmt.Errorf("rate limit HMAC key %q must contain between 32 and 128 bytes", version.ID)
		}
		if _, exists := seen[version.ID]; exists {
			return ring, errors.New("duplicate rate limit HMAC key ID")
		}
		seen[version.ID] = struct{}{}
		ring.versions = append(ring.versions, RateLimitKeyVersion{
			ID:     version.ID,
			Secret: append([]byte(nil), version.Secret...),
		})
	}
	if _, exists := seen[activeID]; !exists {
		return ring, errors.New("active rate limit HMAC key is not present in key ring")
	}

	// Keep active first for predictable key creation and diagnostics.
	for index := range ring.versions {
		if ring.versions[index].ID == activeID {
			ring.versions[0], ring.versions[index] = ring.versions[index], ring.versions[0]
			break
		}
	}
	ring.activeID = activeID
	return ring, nil
}

// Versions returns defensive copies of the configured HMAC key versions.
func (ring RateLimitKeyRing) Versions() []RateLimitKeyVersion {
	versions := make([]RateLimitKeyVersion, 0, len(ring.versions))
	for _, version := range ring.versions {
		versions = append(versions, RateLimitKeyVersion{
			ID: version.ID, Secret: append([]byte(nil), version.Secret...),
		})
	}
	return versions
}

func validRateLimitKeyID(value string) bool {
	if len(value) < 2 || len(value) > 16 {
		return false
	}
	for index, character := range value {
		if !(character >= 'a' && character <= 'z') &&
			!(character >= '0' && character <= '9') && character != '-' && character != '_' {
			return false
		}
		if index == 0 && (character < 'a' || character > 'z') {
			return false
		}
	}
	return true
}

// RateLimitDimension is one independently enforced dimension of a policy.
// Identifier is never stored directly: it is transformed by HMAC-SHA-256.
type RateLimitDimension struct {
	Name       string
	Identifier string
	Rule       RateLimitRule
	// MaxProgressiveDelay caps the additional delay beyond the token refill time.
	MaxProgressiveDelay time.Duration
}

const (
	maxRateLimitRequests = 1_000_000_000
	maxRateLimitBurst    = 1_000_000
	maxRateLimitWindow   = 365 * 24 * time.Hour
	maxRateLimitDelay    = 5 * time.Minute
)

// rateLimitScript updates every dimension and every active/previous HMAC key
// bucket atomically. Key-version buckets are synchronized to the most restrictive
// state so removing an expired previous key cannot reset a depleted bucket. If any
// dimension rejects, no logical dimension consumes a token. Progressive penalties
// increase Retry-After after repeated rejected bursts.
var rateLimitScript = redisclient.NewScript(`
local time_parts = redis.call('TIME')
local now = tonumber(time_parts[1]) * 1000 + math.floor(tonumber(time_parts[2]) / 1000)
local states = {}
local groups = {}
local group_count = 0
local all_allowed = 1
local max_retry_after = 0

for i = 1, #KEYS do
    local arg = (i - 1) * 6
    local capacity = tonumber(ARGV[arg + 1])
    local requests = tonumber(ARGV[arg + 2])
    local window_ms = tonumber(ARGV[arg + 3])
    local ttl_ms = tonumber(ARGV[arg + 4])
    local max_delay_ms = tonumber(ARGV[arg + 5])
    local group_id = tonumber(ARGV[arg + 6])
    local policy_window_ms = ttl_ms
    group_count = math.max(group_count, group_id)

    local state = redis.call('HMGET', KEYS[i], 'tokens', 'updated_at', 'blocked_until', 'penalty', 'block_started_at', 'base_retry_ms')
    local tokens = tonumber(state[1])
    local updated_at = tonumber(state[2])
    local blocked_until = tonumber(state[3]) or 0
    local penalty = tonumber(state[4]) or 0
    local block_started_at = tonumber(state[5]) or 0
    local base_retry_ms = tonumber(state[6]) or 0

    if not tokens or not updated_at then
        tokens = capacity
        updated_at = now
    end

    local effective_now = math.max(now, updated_at)
    local elapsed = effective_now - updated_at
    local refill_rate = requests / window_ms
    tokens = math.min(capacity, tokens + elapsed * refill_rate)

    local retry_after_ms = 0
    local denied = false

    if effective_now < blocked_until then
        denied = true
        if max_delay_ms > 0 and block_started_at > 0 and base_retry_ms > 0 then
            penalty = math.min(penalty + 1, 16)
            local multiplier = 2 ^ (penalty - 1)
            local progressive_extra = math.min(base_retry_ms * (multiplier - 1), max_delay_ms)
            local progressive_until = block_started_at + base_retry_ms + progressive_extra
            blocked_until = math.max(blocked_until, progressive_until)
            ttl_ms = math.max(ttl_ms, base_retry_ms + max_delay_ms + 1000)
        end
        retry_after_ms = blocked_until - effective_now
    elseif tokens < 1 then
        denied = true
        retry_after_ms = math.ceil((1 - tokens) / refill_rate)
        if max_delay_ms > 0 then
            penalty = math.min(penalty + 1, 16)
            block_started_at = effective_now
            base_retry_ms = retry_after_ms
            local multiplier = 2 ^ (penalty - 1)
            local progressive_extra = math.min(base_retry_ms * (multiplier - 1), max_delay_ms)
            retry_after_ms = base_retry_ms + progressive_extra
            blocked_until = effective_now + retry_after_ms
            ttl_ms = math.max(ttl_ms, base_retry_ms + max_delay_ms + 1000)
        end
    else
        penalty = 0
        blocked_until = 0
        block_started_at = 0
        base_retry_ms = 0
    end

    if denied then all_allowed = 0 end

    max_retry_after = math.max(max_retry_after, retry_after_ms)

    states[i] = {
        group_id = group_id,
        tokens = tokens,
        updated_at = effective_now,
        blocked_until = blocked_until,
        penalty = penalty,
        block_started_at = block_started_at,
        base_retry_ms = base_retry_ms,
        retry_after_ms = retry_after_ms,
        ttl_ms = ttl_ms
    }

    local group = groups[group_id]
    if not group then
        groups[group_id] = {
            tokens = tokens,
            updated_at = effective_now,
            blocked_until = blocked_until,
            penalty = penalty,
            block_started_at = block_started_at,
            base_retry_ms = base_retry_ms,
            retry_after_ms = retry_after_ms,
            capacity = capacity,
            ttl_ms = ttl_ms,
            policy_window_ms = policy_window_ms,
            denied = denied
        }
    else
        group.tokens = math.min(group.tokens, tokens)
        group.updated_at = math.max(group.updated_at, effective_now)
        if blocked_until > group.blocked_until then
            group.blocked_until = blocked_until
            group.block_started_at = block_started_at
            group.base_retry_ms = base_retry_ms
        end
        group.penalty = math.max(group.penalty, penalty)
        group.retry_after_ms = math.max(group.retry_after_ms, retry_after_ms)
        group.capacity = math.min(group.capacity, capacity)
        group.ttl_ms = math.max(group.ttl_ms, ttl_ms)
        group.policy_window_ms = math.max(group.policy_window_ms, policy_window_ms)
        group.denied = group.denied or denied
    end
end

local selected_group = nil
local selected_score = 2
for group_id = 1, group_count do
    local group = groups[group_id]
    local score = group.tokens / group.capacity
    local choose = false
    if not selected_group then
        choose = true
    elseif group.denied and not selected_group.denied then
        choose = true
    elseif group.denied == selected_group.denied and group.denied then
        choose = group.retry_after_ms > selected_group.retry_after_ms or
            (group.retry_after_ms == selected_group.retry_after_ms and score < selected_score)
    elseif not group.denied and score < selected_score then
        choose = true
    end
    if choose then
        selected_group = group
        selected_score = score
    end
end

local consumed = 0
if all_allowed == 1 then consumed = 1 end
local available = math.floor(math.max(0, selected_group.tokens - consumed) + 0.000000001)
if all_allowed == 0 then available = 0 end

for i = 1, #KEYS do
    local state = states[i]
    local group = groups[state.group_id]
    local tokens = group.tokens
    local penalty = group.penalty
    local blocked_until = group.blocked_until
    local block_started_at = group.block_started_at
    local base_retry_ms = group.base_retry_ms

    if all_allowed == 1 then
        tokens = math.max(0, tokens - 1)
        penalty = 0
        blocked_until = 0
        block_started_at = 0
        base_retry_ms = 0
    end

    redis.call('HSET', KEYS[i],
        'tokens', tostring(tokens),
        'updated_at', tostring(group.updated_at),
        'blocked_until', tostring(blocked_until),
        'penalty', tostring(penalty),
        'block_started_at', tostring(block_started_at),
        'base_retry_ms', tostring(base_retry_ms))
    redis.call('PEXPIRE', KEYS[i], group.ttl_ms)
end

return {all_allowed, available, max_retry_after, selected_group.policy_window_ms, selected_group.capacity}
`)

func (rule RateLimitRule) validate() (int64, int64, error) {
	if rule.Requests < 1 || rule.Requests > maxRateLimitRequests {
		return 0, 0, errors.New("rate limit requests must be between 1 and 1000000000")
	}
	if rule.Window < time.Millisecond || rule.Window > maxRateLimitWindow {
		return 0, 0, errors.New("rate limit window must be between 1ms and 365 days")
	}
	if rule.Burst < 1 || rule.Burst > maxRateLimitBurst {
		return 0, 0, errors.New("rate limit burst must be between 1 and 1000000")
	}

	windowMS := rule.Window.Milliseconds()
	numerator := int64(rule.Burst) * windowMS
	ttlMS := (numerator + int64(rule.Requests) - 1) / int64(rule.Requests)
	if ttlMS < 1 || ttlMS > int64((time.Duration(1<<63-1))/time.Millisecond) {
		return 0, 0, errors.New("rate limit bucket expiration exceeds supported duration")
	}
	return windowMS, ttlMS, nil
}

func (r *Redis) rateLimitRedisKeys(
	policy string,
	dimension RateLimitDimension,
	keyRing RateLimitKeyRing,
) ([]string, error) {
	if !validNamespaceSegment(policy) || !validNamespaceSegment(dimension.Name) {
		return nil, errors.New("invalid rate limit policy or dimension name")
	}
	if dimension.Identifier == "" || strings.TrimSpace(dimension.Identifier) == "" || len(dimension.Identifier) > 512 {
		return nil, errors.New("rate limit identifier must contain 1 to 512 bytes")
	}
	if len(keyRing.versions) == 0 || keyRing.activeID == "" {
		return nil, errors.New("rate limit HMAC key ring is not initialized")
	}

	keys := make([]string, 0, len(keyRing.versions))
	for _, version := range keyRing.versions {
		mac := hmac.New(sha256.New, version.Secret)
		_, _ = mac.Write([]byte("authcore/rate-limit/v1\x00"))
		_, _ = mac.Write([]byte(policy))
		_, _ = mac.Write([]byte{0})
		_, _ = mac.Write([]byte(dimension.Name))
		_, _ = mac.Write([]byte{0})
		_, _ = mac.Write([]byte(dimension.Identifier))
		digest := hex.EncodeToString(mac.Sum(nil))

		key, err := r.Key(
			"rate_limit",
			policy,
			dimension.Name+":"+version.ID+":"+digest,
		)
		if err != nil {
			return nil, err
		}
		keys = append(keys, key)
	}
	return keys, nil
}

// ConsumeRateLimitDimensions atomically enforces every supplied dimension
// using all HMAC key versions in the ring. It never stores raw identifiers.
func (r *Redis) ConsumeRateLimitDimensions(
	ctx context.Context,
	policy string,
	dimensions []RateLimitDimension,
	keyRing RateLimitKeyRing,
) (RateLimitResult, error) {
	var result RateLimitResult
	if err := r.validateOperation(ctx); err != nil {
		return result, err
	}
	if !validNamespaceSegment(policy) {
		return result, errors.New("invalid rate limit policy name")
	}
	if len(dimensions) == 0 || len(dimensions) > 16 {
		return result, errors.New("rate limit policy must contain 1 to 16 dimensions")
	}
	if len(keyRing.versions) == 0 {
		return result, errors.New("rate limit HMAC key ring is not initialized")
	}

	keys := make([]string, 0, len(dimensions)*len(keyRing.versions))
	arguments := make([]any, 0, len(dimensions)*len(keyRing.versions)*6)
	seen := make(map[string]struct{}, len(dimensions))
	for dimensionIndex, dimension := range dimensions {
		if _, exists := seen[dimension.Name]; exists {
			return result, errors.New("duplicate rate limit dimension")
		}
		seen[dimension.Name] = struct{}{}
		windowMS, ttlMS, err := dimension.Rule.validate()
		if err != nil {
			return result, fmt.Errorf("validate rate limit dimension %q: %w", dimension.Name, err)
		}
		if dimension.MaxProgressiveDelay < 0 || dimension.MaxProgressiveDelay > maxRateLimitDelay {
			return result, errors.New("progressive rate limit delay must be between 0 and 5 minutes")
		}
		if dimension.MaxProgressiveDelay > 0 {
			delayMS := dimension.MaxProgressiveDelay.Milliseconds()
			if ttlMS < delayMS+1000 {
				ttlMS = delayMS + 1000
			}
		}
		bucketKeys, err := r.rateLimitRedisKeys(policy, dimension, keyRing)
		if err != nil {
			return result, err
		}
		for index := range bucketKeys {
			keys = append(keys, bucketKeys[index])
			arguments = append(arguments,
				dimension.Rule.Burst,
				dimension.Rule.Requests,
				windowMS,
				ttlMS,
				dimension.MaxProgressiveDelay.Milliseconds(),
				dimensionIndex+1,
			)
		}
	}

	raw, err := rateLimitScript.Run(ctx, r.client, keys, arguments...).Result()
	if err != nil {
		return result, fmt.Errorf("execute Redis rate limit operation: %w", err)
	}
	return parseRateLimitScriptResult(raw)
}

func parseRateLimitScriptResult(raw any) (RateLimitResult, error) {
	var result RateLimitResult
	values, ok := raw.([]interface{})
	if !ok || len(values) != 5 {
		return result, errors.New("invalid Redis rate limit script response")
	}
	var numbers [5]int64
	for index, value := range values {
		number, ok := value.(int64)
		if !ok {
			return result, errors.New("invalid Redis rate limit script response")
		}
		numbers[index] = number
	}
	if (numbers[0] != 0 && numbers[0] != 1) ||
		numbers[1] < 0 || numbers[2] < 0 || numbers[3] <= 0 || numbers[4] <= 0 ||
		numbers[1] > numbers[4] {
		return result, errors.New("invalid Redis rate limit script values")
	}
	if numbers[0] == 1 && numbers[2] != 0 {
		return result, errors.New("allowed rate limit response cannot include a retry delay")
	}
	if numbers[0] == 0 && (numbers[1] != 0 || numbers[2] == 0) {
		return result, errors.New("rejected rate limit response must include a retry delay and zero remaining quota")
	}
	result.Allowed = numbers[0] == 1
	result.Remaining = int(numbers[1])
	result.RetryAfter = time.Duration(numbers[2]) * time.Millisecond
	result.PolicyWindow = time.Duration(numbers[3]) * time.Millisecond
	result.Limit = int(numbers[4])
	return result, nil
}
