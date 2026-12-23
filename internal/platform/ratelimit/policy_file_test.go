package ratelimit

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writePolicyFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "rate-limits.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadPoliciesFromFile(t *testing.T) {
	path := writePolicyFile(t, `{"policies":[{"name":"login","failure_mode":"closed","dimensions":[{"dimension":"ip","requests":10,"window":"1m","burst":5,"required":true,"max_progressive_delay":"10s"},{"dimension":"identity","requests":5,"window":"1m","burst":2,"required":false}]}]}`)
	policies, err := LoadPoliciesFromFile(path)
	if err != nil {
		t.Fatalf("LoadPoliciesFromFile() error = %v", err)
	}
	if len(policies) != 1 || policies[0].Name != "login" || len(policies[0].Dimensions) != 2 {
		t.Fatalf("unexpected policies: %+v", policies)
	}
	if policies[0].Dimensions[0].Rule.Window != time.Minute || policies[0].Dimensions[0].MaxProgressiveDelay != 10*time.Second {
		t.Fatalf("durations were not parsed: %+v", policies[0].Dimensions[0])
	}
}

func TestLoadPoliciesFromFileRejectsInvalidConfiguration(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{name: "invalid JSON", content: "{"},
		{name: "unknown field", content: `{"policies":[],"unexpected":true}`},
		{name: "trailing JSON", content: `{"policies":[]} {}`},
		{name: "empty policies", content: `{"policies":[]}`},
		{name: "invalid duration", content: `{"policies":[{"name":"login","failure_mode":"closed","dimensions":[{"dimension":"ip","requests":1,"window":"sometimes","burst":1,"required":true}]}]}`},
		{name: "invalid rule", content: `{"policies":[{"name":"login","failure_mode":"closed","dimensions":[{"dimension":"ip","requests":0,"window":"1m","burst":1,"required":true}]}]}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := LoadPoliciesFromFile(writePolicyFile(t, test.content)); err == nil {
				t.Fatal("expected policy file validation error")
			}
		})
	}
}
