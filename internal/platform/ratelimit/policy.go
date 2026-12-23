package ratelimit

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/dev-gopi/authcore/internal/platform/cache"
)

type FailureMode string

const (
	FailClosed FailureMode = "closed"
	FailOpen   FailureMode = "open"
)

type Dimension string

const (
	DimensionIP       Dimension = "ip"
	DimensionIdentity Dimension = "identity"
	DimensionClient   Dimension = "client"
	DimensionTenant   Dimension = "tenant"
	DimensionDevice   Dimension = "device"
	DimensionSession  Dimension = "session"
	DimensionGlobal   Dimension = "global"
)

// DimensionPolicy defines one independent bucket in a route-group policy.
// Required means that absence of the trusted context value is a policy error.
type DimensionPolicy struct {
	Dimension Dimension
	Rule      cache.RateLimitRule
	Required  bool
	// MaxProgressiveDelay caps the additional wait beyond the base token refill time.
	MaxProgressiveDelay time.Duration
}

type Policy struct {
	Name        string
	FailureMode FailureMode
	Dimensions  []DimensionPolicy
}

type Registry struct {
	policies map[string]Policy
}

func NewRegistry(policies []Policy) (*Registry, error) {
	if len(policies) == 0 || len(policies) > 128 {
		return nil, errors.New("rate limit registry must contain 1 to 128 policies")
	}
	registry := &Registry{policies: make(map[string]Policy, len(policies))}
	for _, policy := range policies {
		if !validPolicyName(policy.Name) {
			return nil, fmt.Errorf("invalid rate limit policy name %q", policy.Name)
		}
		if policy.FailureMode != FailClosed && policy.FailureMode != FailOpen {
			return nil, fmt.Errorf("rate limit policy %q has invalid failure mode", policy.Name)
		}
		if _, exists := registry.policies[policy.Name]; exists {
			return nil, fmt.Errorf("duplicate rate limit policy %q", policy.Name)
		}
		if len(policy.Dimensions) == 0 || len(policy.Dimensions) > 16 {
			return nil, fmt.Errorf("rate limit policy %q must contain 1 to 16 dimensions", policy.Name)
		}
		seen := make(map[Dimension]struct{}, len(policy.Dimensions))
		for _, dimension := range policy.Dimensions {
			if !validDimension(dimension.Dimension) {
				return nil, fmt.Errorf("rate limit policy %q has invalid dimension", policy.Name)
			}
			if _, exists := seen[dimension.Dimension]; exists {
				return nil, fmt.Errorf("rate limit policy %q has duplicate dimension %q", policy.Name, dimension.Dimension)
			}
			seen[dimension.Dimension] = struct{}{}
			if err := dimension.Rule.Validate(); err != nil {
				return nil, fmt.Errorf("rate limit policy %q dimension %q: %w", policy.Name, dimension.Dimension, err)
			}
			if dimension.MaxProgressiveDelay < 0 || dimension.MaxProgressiveDelay > 5*time.Minute {
				return nil, fmt.Errorf("rate limit policy %q dimension %q has invalid progressive delay", policy.Name, dimension.Dimension)
			}
		}
		policy.Dimensions = append([]DimensionPolicy(nil), policy.Dimensions...)
		registry.policies[policy.Name] = policy
	}
	return registry, nil
}

func (r *Registry) Policy(name string) (Policy, bool) {
	if r == nil {
		return Policy{}, false
	}
	policy, ok := r.policies[name]
	if !ok {
		return Policy{}, false
	}
	policy.Dimensions = append([]DimensionPolicy(nil), policy.Dimensions...)
	return policy, true
}

func (r *Registry) Names() []string {
	if r == nil {
		return nil
	}
	names := make([]string, 0, len(r.policies))
	for name := range r.policies {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func validPolicyName(value string) bool {
	if len(value) < 1 || len(value) > 64 || strings.TrimSpace(value) != value {
		return false
	}
	for index, character := range value {
		valid := character >= 'a' && character <= 'z' || character >= '0' && character <= '9' || character == '_' || character == '-'
		if !valid || (index == 0 && (character < 'a' || character > 'z')) {
			return false
		}
	}
	return true
}

func validDimension(value Dimension) bool {
	switch value {
	case DimensionIP, DimensionIdentity, DimensionClient, DimensionTenant, DimensionDevice, DimensionSession, DimensionGlobal:
		return true
	default:
		return false
	}
}

func rule(requests int, window time.Duration, burst int) cache.RateLimitRule {
	return cache.RateLimitRule{Requests: requests, Window: window, Burst: burst}
}

// DefaultPolicies returns independent policy groups for AuthCore's security
// sensitive and general API surfaces. Applications can replace or extend this
// list through NewRegistry without changing the Redis engine or middleware.
func DefaultPolicies() []Policy {
	minute := time.Minute
	hour := time.Hour
	return []Policy{
		{Name: "login", FailureMode: FailClosed, Dimensions: []DimensionPolicy{
			{Dimension: DimensionIP, Rule: rule(20, minute, 10), Required: true, MaxProgressiveDelay: 30 * time.Second},
			{Dimension: DimensionIdentity, Rule: rule(10, minute, 5), MaxProgressiveDelay: 60 * time.Second},
			{Dimension: DimensionGlobal, Rule: rule(1200, minute, 300), Required: true},
		}},
		{Name: "registration", FailureMode: FailClosed, Dimensions: []DimensionPolicy{
			{Dimension: DimensionIP, Rule: rule(5, hour, 3), Required: true, MaxProgressiveDelay: 60 * time.Second},
			{Dimension: DimensionGlobal, Rule: rule(300, hour, 100), Required: true},
		}},
		{Name: "otp-send", FailureMode: FailClosed, Dimensions: []DimensionPolicy{
			{Dimension: DimensionIP, Rule: rule(5, hour, 2), Required: true, MaxProgressiveDelay: 60 * time.Second},
			{Dimension: DimensionIdentity, Rule: rule(3, hour, 2), MaxProgressiveDelay: 2 * time.Minute},
			{Dimension: DimensionGlobal, Rule: rule(600, hour, 100), Required: true},
		}},
		{Name: "otp-verify", FailureMode: FailClosed, Dimensions: []DimensionPolicy{
			{Dimension: DimensionIP, Rule: rule(10, minute, 5), Required: true, MaxProgressiveDelay: 30 * time.Second},
			{Dimension: DimensionIdentity, Rule: rule(5, minute, 3), MaxProgressiveDelay: 60 * time.Second},
		}},
		{Name: "password-recovery", FailureMode: FailClosed, Dimensions: []DimensionPolicy{
			{Dimension: DimensionIP, Rule: rule(5, hour, 3), Required: true, MaxProgressiveDelay: 60 * time.Second},
			{Dimension: DimensionIdentity, Rule: rule(3, hour, 2), MaxProgressiveDelay: 2 * time.Minute},
		}},
		{Name: "token-access", FailureMode: FailClosed, Dimensions: []DimensionPolicy{
			{Dimension: DimensionIP, Rule: rule(120, minute, 40), Required: true},
			{Dimension: DimensionClient, Rule: rule(300, minute, 100)},
		}},
		{Name: "token-refresh", FailureMode: FailClosed, Dimensions: []DimensionPolicy{
			{Dimension: DimensionIP, Rule: rule(30, minute, 10), Required: true, MaxProgressiveDelay: 30 * time.Second},
			{Dimension: DimensionClient, Rule: rule(60, minute, 20)},
			{Dimension: DimensionSession, Rule: rule(20, minute, 8), MaxProgressiveDelay: 60 * time.Second},
		}},
		{Name: "public-api", FailureMode: FailOpen, Dimensions: []DimensionPolicy{
			{Dimension: DimensionIP, Rule: rule(120, minute, 60), Required: true},
			{Dimension: DimensionGlobal, Rule: rule(10000, minute, 2000), Required: true},
		}},
		{Name: "authenticated-api", FailureMode: FailClosed, Dimensions: []DimensionPolicy{
			{Dimension: DimensionIP, Rule: rule(600, minute, 200)},
			{Dimension: DimensionIdentity, Rule: rule(300, minute, 100), Required: true},
			{Dimension: DimensionTenant, Rule: rule(3000, minute, 1000), Required: true},
			{Dimension: DimensionDevice, Rule: rule(300, minute, 100)},
			{Dimension: DimensionSession, Rule: rule(300, minute, 100)},
		}},
		{Name: "admin-api", FailureMode: FailClosed, Dimensions: []DimensionPolicy{
			{Dimension: DimensionIdentity, Rule: rule(120, minute, 40), Required: true},
			{Dimension: DimensionTenant, Rule: rule(1000, minute, 300), Required: true},
			{Dimension: DimensionIP, Rule: rule(300, minute, 100)},
		}},
		{Name: "super-admin-api", FailureMode: FailClosed, Dimensions: []DimensionPolicy{
			{Dimension: DimensionIdentity, Rule: rule(120, minute, 40), Required: true},
			{Dimension: DimensionIP, Rule: rule(300, minute, 100)},
			{Dimension: DimensionGlobal, Rule: rule(600, minute, 200), Required: true},
		}},
		{Name: "internal-api", FailureMode: FailClosed, Dimensions: []DimensionPolicy{
			{Dimension: DimensionClient, Rule: rule(3000, minute, 1000), Required: true},
			{Dimension: DimensionGlobal, Rule: rule(100000, minute, 20000), Required: true},
		}},
	}
}
