package database

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/dev-gopi/authcore/internal/platform/config"
)

func TestPostgresConnectionIntegration(t *testing.T) {
	if os.Getenv("AUTHCORE_RUN_DATABASE_INTEGRATION") != "1" {
		t.Skip("set AUTHCORE_RUN_DATABASE_INTEGRATION=1 to enable")
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("load application configuration: %v", err)
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		15*time.Second,
	)
	defer cancel()

	postgres, err := OpenPostgres(ctx, cfg.Database)
	if err != nil {
		t.Fatalf("open PostgreSQL connection: %v", err)
	}
	defer func() {
		if err := postgres.Close(); err != nil {
			t.Errorf("close PostgreSQL connection: %v", err)
		}
	}()

	if err := postgres.Ping(ctx); err != nil {
		t.Fatalf("PostgreSQL ping failed: %v", err)
	}

	var (
		currentUser     string
		currentDatabase string
		serverVersion   string
		result          int
	)

	err = postgres.Pool().QueryRowContext(
		ctx,
		`SELECT
			current_user,
			current_database(),
			current_setting('server_version'),
			1`,
	).Scan(
		&currentUser,
		&currentDatabase,
		&serverVersion,
		&result,
	)
	if err != nil {
		t.Fatalf("execute PostgreSQL read-only verification query: %v", err)
	}

	if currentUser != cfg.Database.User {
		t.Fatalf(
			"connected user = %q, expected configured application user",
			currentUser,
		)
	}

	if currentDatabase != cfg.Database.Name {
		t.Fatalf(
			"connected database = %q, expected configured database",
			currentDatabase,
		)
	}

	if serverVersion == "" {
		t.Fatal("PostgreSQL server version was empty")
	}

	if result != 1 {
		t.Fatalf("SELECT 1 returned %d, want 1", result)
	}

	transaction, err := postgres.Pool().BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatalf("begin read-only application transaction: %v", err)
	}
	var readOnly string
	if err := transaction.QueryRowContext(ctx, "SELECT current_setting('transaction_read_only')").Scan(&readOnly); err != nil {
		_ = transaction.Rollback()
		t.Fatalf("verify read-only transaction: %v", err)
	}
	if readOnly != "on" {
		_ = transaction.Rollback()
		t.Fatalf("transaction_read_only = %q, want on", readOnly)
	}
	if err := transaction.Rollback(); err != nil {
		t.Fatalf("rollback read-only verification transaction: %v", err)
	}

	stats := postgres.Pool().Stats()

	if stats.Idle > cfg.Database.MaxIdleConnections {
		t.Fatalf("idle connections = %d, exceeds configured maximum %d", stats.Idle, cfg.Database.MaxIdleConnections)
	}

	if stats.MaxOpenConnections != cfg.Database.MaxOpenConnections {
		t.Fatalf(
			"maximum open connections = %d, want %d",
			stats.MaxOpenConnections,
			cfg.Database.MaxOpenConnections,
		)
	}

	t.Logf("PostgreSQL connection verified; server version: %s", serverVersion)
	t.Logf("Connected as application role to database: %s", currentDatabase)
	t.Logf("Maximum open connections: %d", stats.MaxOpenConnections)
	t.Log("Read-only application transaction verified")
}
