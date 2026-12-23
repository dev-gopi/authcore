package logger

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/dev-gopi/authcore/internal/platform/config"
)

func TestNewJSONLogger(t *testing.T) {
	var output bytes.Buffer

	logger, err := New(config.LoggingConfig{
		Level:  "info",
		Format: "json",
	}, &output)

	if err != nil {
		t.Fatalf("New() returned error: %v", err)
	}

	logger.Info("application started", "service", "authcore-api")

	result := output.String()

	if !strings.Contains(result, `"msg":"application started"`) {
		t.Fatalf("unexpected JSON log: %s", result)
	}

	if !strings.Contains(result, `"service":"authcore-api"`) {
		t.Fatalf("service attribute missing: %s", result)
	}
}

func TestNewTextLogger(t *testing.T) {
	var output bytes.Buffer

	logger, err := New(config.LoggingConfig{
		Level:  "info",
		Format: "text",
	}, &output)

	if err != nil {
		t.Fatalf("New() returned error: %v", err)
	}

	logger.Info("application started")

	if !strings.Contains(output.String(), `msg="application started"`) {
		t.Fatalf("unexpected text log: %s", output.String())
	}
}

func TestLoggerFiltersLowerLevels(t *testing.T) {
	var output bytes.Buffer

	logger, err := New(config.LoggingConfig{
		Level:  "info",
		Format: "json",
	}, &output)

	if err != nil {
		t.Fatalf("New() returned error: %v", err)
	}

	logger.Debug("debug message")
	logger.Info("info message")

	result := output.String()

	if strings.Contains(result, "debug message") {
		t.Fatal("debug message should be filtered")
	}

	if !strings.Contains(result, "info message") {
		t.Fatal("info message should be recorded")
	}
}

func TestLoggerAcceptsDebugLevel(t *testing.T) {
	var output bytes.Buffer

	logger, err := New(config.LoggingConfig{
		Level:  "debug",
		Format: "json",
	}, &output)

	if err != nil {
		t.Fatalf("New() returned error: %v", err)
	}

	logger.Debug("debug message")

	if !strings.Contains(output.String(), "debug message") {
		t.Fatal("debug message should be recorded")
	}
}

func TestLoggerRejectsInvalidLevel(t *testing.T) {
	var output bytes.Buffer

	_, err := New(config.LoggingConfig{
		Level:  "verbose",
		Format: "json",
	}, &output)

	if err == nil {
		t.Fatal("expected invalid logging level error")
	}
}

func TestLoggerRejectsInvalidFormat(t *testing.T) {
	var output bytes.Buffer

	_, err := New(config.LoggingConfig{
		Level:  "info",
		Format: "xml",
	}, &output)

	if err == nil {
		t.Fatal("expected invalid logging format error")
	}
}

func TestLoggerRejectsNilOutput(t *testing.T) {
	_, err := New(config.LoggingConfig{
		Level:  "info",
		Format: "json",
	}, nil)

	if err == nil {
		t.Fatal("expected nil output error")
	}
}

func TestRedactsSensitiveAttributes(t *testing.T) {
	var output bytes.Buffer

	logger, err := New(config.LoggingConfig{
		Level:  "info",
		Format: "json",
	}, &output)

	if err != nil {
		t.Fatalf("New() returned error: %v", err)
	}

	secrets := []string{
		"database-password-secret",
		"access-token-secret",
		"refresh-token-secret",
		"authorization-header-secret",
		"api-key-secret",
		"private-key-secret",
	}

	logger.Info(
		"security event",
		"password", secrets[0],
		"access_token", secrets[1],
		"refresh-token", secrets[2],
		"Authorization", secrets[3],
		"api_key", secrets[4],
		"private_key", secrets[5],
		"username", "alice",
	)

	result := output.String()

	for _, secret := range secrets {
		if strings.Contains(result, secret) {
			t.Errorf("log output exposed sensitive value")
		}
	}

	if !strings.Contains(result, "[REDACTED]") {
		t.Error("expected redaction marker in log output")
	}

	if !strings.Contains(result, `"username":"alice"`) {
		t.Error("non-sensitive username should remain visible")
	}
}

func TestRedactsNestedGroups(t *testing.T) {
	var output bytes.Buffer

	logger, err := New(config.LoggingConfig{
		Level:  "info",
		Format: "json",
	}, &output)

	if err != nil {
		t.Fatalf("New() returned error: %v", err)
	}

	logger.Info(
		"OAuth event",
		slog.Group(
			"request",
			slog.String("request_id", "req-123"),
			slog.Group(
				"oauth",
				slog.String("refresh_token", "nested-refresh-secret"),
			),
		),
	)

	result := output.String()

	if strings.Contains(result, "nested-refresh-secret") {
		t.Fatal("nested refresh token was exposed")
	}

	if !strings.Contains(result, "req-123") {
		t.Fatal("non-sensitive request ID was removed")
	}

	if !strings.Contains(result, "[REDACTED]") {
		t.Fatal("expected nested redaction marker")
	}
}

func TestRedactsLoggerWithAttributes(t *testing.T) {
	var output bytes.Buffer

	logger, err := New(config.LoggingConfig{
		Level:  "info",
		Format: "json",
	}, &output)

	if err != nil {
		t.Fatalf("New() returned error: %v", err)
	}

	logger.With(
		"client_secret", "configured-client-secret",
	).Info("client event")

	if strings.Contains(output.String(), "configured-client-secret") {
		t.Fatal("preconfigured logger attribute exposed a secret")
	}

	if !strings.Contains(output.String(), "[REDACTED]") {
		t.Fatal("expected redaction marker")
	}
}

func TestRedactsLoggerWithSensitiveGroup(t *testing.T) {
	var output bytes.Buffer

	logger, err := New(config.LoggingConfig{
		Level:  "info",
		Format: "json",
	}, &output)

	if err != nil {
		t.Fatalf("New() returned error: %v", err)
	}

	logger.WithGroup("credentials").Info(
		"credential event",
		"username", "alice",
		"password", "group-password-secret",
	)

	result := output.String()

	if strings.Contains(result, "alice") {
		t.Fatal("sensitive credentials group was not fully redacted")
	}

	if strings.Contains(result, "group-password-secret") {
		t.Fatal("credential group exposed a password")
	}

	if !strings.Contains(result, "[REDACTED]") {
		t.Fatal("expected group redaction marker")
	}
}

func TestRedactionWorksInTextFormat(t *testing.T) {
	var output bytes.Buffer

	logger, err := New(config.LoggingConfig{
		Level:  "info",
		Format: "text",
	}, &output)

	if err != nil {
		t.Fatalf("New() returned error: %v", err)
	}

	logger.Info(
		"authentication event",
		"access_token", "text-format-secret",
	)

	result := output.String()

	if strings.Contains(result, "text-format-secret") {
		t.Fatal("text logger exposed an access token")
	}

	if !strings.Contains(result, "[REDACTED]") {
		t.Fatal("expected text redaction marker")
	}
}
