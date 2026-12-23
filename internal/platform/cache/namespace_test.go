package cache

import (
	"strings"
	"testing"
)

func TestEnvironmentKeyPrefix(t *testing.T) {
	tests := []struct {
		name        string
		basePrefix  string
		environment string
		expected    string
		wantError   bool
	}{
		{
			name:        "development",
			basePrefix:  "authcore:",
			environment: "development",
			expected:    "authcore:development:",
		},
		{
			name:        "test",
			basePrefix:  "authcore:",
			environment: "test",
			expected:    "authcore:test:",
		},
		{
			name:        "production",
			basePrefix:  "authcore:",
			environment: "production",
			expected:    "authcore:production:",
		},
		{
			name:        "custom base prefix",
			basePrefix:  "my-application:",
			environment: "development",
			expected:    "my-application:development:",
		},
		{
			name:        "missing colon",
			basePrefix:  "authcore",
			environment: "development",
			wantError:   true,
		},
		{
			name:        "unknown environment",
			basePrefix:  "authcore:",
			environment: "staging",
			wantError:   true,
		},
		{
			name:        "whitespace",
			basePrefix:  "authcore: ",
			environment: "development",
			wantError:   true,
		},
		{
			name:        "empty prefix",
			basePrefix:  "",
			environment: "development",
			wantError:   true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			actual, err := environmentKeyPrefix(
				test.basePrefix,
				test.environment,
			)

			if test.wantError {
				if err == nil {
					t.Fatal("expected namespace prefix error")
				}
				return
			}

			if err != nil {
				t.Fatalf("environmentKeyPrefix() error = %v", err)
			}

			if actual != test.expected {
				t.Fatalf("prefix = %q, want %q", actual, test.expected)
			}
		})
	}
}

func TestRedisKeyBuildsEnvironmentAndModuleNamespace(t *testing.T) {
	client := &Redis{
		keyPrefix: "authcore:development:",
	}

	key, err := client.Key(
		"identity",
		"session",
		"user-123",
	)
	if err != nil {
		t.Fatalf("Key() error = %v", err)
	}

	expected := "authcore:development:identity:session:user-123"

	if key != expected {
		t.Fatalf("key = %q, want %q", key, expected)
	}
}

func TestRedisKeyEscapesIdentifierSeparators(t *testing.T) {
	client := &Redis{
		keyPrefix: "authcore:development:",
	}

	key, err := client.Key(
		"identity",
		"user",
		"user:123/example@example.com",
	)
	if err != nil {
		t.Fatalf("Key() error = %v", err)
	}

	if strings.Contains(key, "user:123") {
		t.Fatal("identifier separator was not escaped")
	}

	if !strings.Contains(key, "%3A") ||
		!strings.Contains(key, "%2F") {
		t.Fatalf("identifier was not safely escaped: %q", key)
	}
}

func TestRedisKeyRejectsInvalidNamespace(t *testing.T) {
	client := &Redis{
		keyPrefix: "authcore:development:",
	}

	tests := []struct {
		name       string
		module     string
		resource   string
		identifier string
	}{
		{"empty module", "", "session", "123"},
		{"uppercase module", "Identity", "session", "123"},
		{"module with colon", "identity:other", "session", "123"},
		{"empty resource", "identity", "", "123"},
		{"resource with space", "identity", "user session", "123"},
		{"empty identifier", "identity", "session", ""},
		{"oversized identifier", "identity", "session", strings.Repeat("x", 513)},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := client.Key(
				test.module,
				test.resource,
				test.identifier,
			)

			if err == nil {
				t.Fatal("expected Redis key validation error")
			}
		})
	}
}

func TestRedisKeyRejectsNilReceiver(t *testing.T) {
	var client *Redis

	_, err := client.Key("identity", "session", "123")

	if err == nil {
		t.Fatal("expected error for nil Redis receiver")
	}
}

func TestRedisKeySeparatesEnvironments(t *testing.T) {
	development := &Redis{
		keyPrefix: "authcore:development:",
	}

	production := &Redis{
		keyPrefix: "authcore:production:",
	}

	devKey, err := development.Key("identity", "session", "user-123")
	if err != nil {
		t.Fatal(err)
	}

	prodKey, err := production.Key("identity", "session", "user-123")
	if err != nil {
		t.Fatal(err)
	}

	if devKey == prodKey {
		t.Fatal("development and production keys must be isolated")
	}
}
