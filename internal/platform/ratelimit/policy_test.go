package ratelimit

import (
	"fmt"
	"testing"
	"time"

	"github.com/dev-gopi/authcore/internal/platform/cache"
)

func TestDefaultPoliciesAreIndependentAndComplete(t *testing.T) {
	registry, err := NewRegistry(DefaultPolicies())
	if err != nil {
		t.Fatalf("NewRegistry() error = %v", err)
	}
	expected := []string{
		"login", "registration", "otp-send", "otp-verify", "password-recovery",
		"token-access", "token-refresh", "public-api", "authenticated-api", "admin-api", "super-admin-api", "internal-api",
	}
	for _, name := range expected {
		if _, ok := registry.Policy(name); !ok {
			t.Errorf("default policy %q is missing", name)
		}
	}
	login, _ := registry.Policy("login")
	registration, _ := registry.Policy("registration")
	if login.Dimensions[0].Rule == registration.Dimensions[0].Rule {
		t.Fatal("login and registration must have independent policy rules")
	}
	if _, ok := registry.Policy("otp-send"); !ok {
		t.Fatal("OTP send must have its own policy")
	}
	if _, ok := registry.Policy("otp-verify"); !ok {
		t.Fatal("OTP verification must have its own policy")
	}
}

func TestRegistryRejectsInvalidPolicies(t *testing.T) {
	valid := Policy{
		Name: "test-policy", FailureMode: FailClosed,
		Dimensions: []DimensionPolicy{{
			Dimension: DimensionIP,
			Rule:      cacheRule(), Required: true,
		}},
	}
	tests := []struct {
		name     string
		policies []Policy
	}{
		{name: "no policies"},
		{name: "invalid policy name", policies: []Policy{{Name: "Bad Name", FailureMode: FailClosed, Dimensions: valid.Dimensions}}},
		{name: "invalid failure mode", policies: []Policy{{Name: "x", FailureMode: "sometimes", Dimensions: valid.Dimensions}}},
		{name: "no dimensions", policies: []Policy{{Name: "x", FailureMode: FailClosed}}},
		{name: "duplicate policy", policies: []Policy{valid, valid}},
		{name: "duplicate dimension", policies: []Policy{{Name: "x", FailureMode: FailClosed, Dimensions: []DimensionPolicy{valid.Dimensions[0], valid.Dimensions[0]}}}},
		{name: "invalid dimension", policies: []Policy{{Name: "x", FailureMode: FailClosed, Dimensions: []DimensionPolicy{{Dimension: "country", Rule: cacheRule()}}}}},
		{name: "invalid rule", policies: []Policy{{Name: "x", FailureMode: FailClosed, Dimensions: []DimensionPolicy{{Dimension: DimensionIP}}}}},
		{name: "negative progressive delay", policies: []Policy{{Name: "x", FailureMode: FailClosed, Dimensions: []DimensionPolicy{{Dimension: DimensionIP, Rule: cacheRule(), MaxProgressiveDelay: -time.Second}}}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := NewRegistry(test.policies); err == nil {
				t.Fatal("expected registry validation error")
			}
		})
	}

	tooMany := make([]Policy, 129)
	for index := range tooMany {
		tooMany[index] = Policy{
			Name:        fmt.Sprintf("policy-%03d", index),
			FailureMode: FailClosed,
			Dimensions:  []DimensionPolicy{{Dimension: DimensionIP, Rule: cacheRule()}},
		}
	}
	if _, err := NewRegistry(tooMany); err == nil {
		t.Fatal("expected excessive policy count to be rejected")
	}
}

func TestRegistryReturnsDefensivePolicyCopy(t *testing.T) {
	registry, err := NewRegistry([]Policy{{
		Name: "test-policy", FailureMode: FailClosed,
		Dimensions: []DimensionPolicy{{Dimension: DimensionIP, Rule: cacheRule()}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	policy, _ := registry.Policy("test-policy")
	policy.Dimensions[0].Rule.Burst = 999
	stored, _ := registry.Policy("test-policy")
	if stored.Dimensions[0].Rule.Burst == 999 {
		t.Fatal("registry returned mutable internal policy data")
	}
}

func cacheRule() cache.RateLimitRule {
	return cache.RateLimitRule{Requests: 10, Window: time.Minute, Burst: 5}
}

func TestRegistryNamesAreSorted(t *testing.T) {
	registry, err := NewRegistry([]Policy{
		{Name: "zeta", FailureMode: FailClosed, Dimensions: []DimensionPolicy{{Dimension: DimensionIP, Rule: cacheRule()}}},
		{Name: "alpha", FailureMode: FailClosed, Dimensions: []DimensionPolicy{{Dimension: DimensionIP, Rule: cacheRule()}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	names := registry.Names()
	if len(names) != 2 || names[0] != "alpha" || names[1] != "zeta" {
		t.Fatalf("policy names are not sorted: %v", names)
	}
}
