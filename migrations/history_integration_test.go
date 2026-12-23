package migrations

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestMigrationHistoryIntegration(t *testing.T) {
	if os.Getenv("AUTHCORE_RUN_MIGRATION_INTEGRATION") != "1" {
		t.Skip("set AUTHCORE_RUN_MIGRATION_INTEGRATION=1 to enable")
	}

	migratorUser := os.Getenv("AUTHCORE_MIGRATOR_USER")
	migratorPassword := os.Getenv("AUTHCORE_MIGRATOR_PASSWORD")
	databaseName := os.Getenv("POSTGRES_DB")

	if migratorUser == "" {
		t.Fatal("AUTHCORE_MIGRATOR_USER is required")
	}

	if migratorPassword == "" {
		t.Fatal("AUTHCORE_MIGRATOR_PASSWORD is required")
	}

	if databaseName == "" {
		t.Fatal("POSTGRES_DB is required")
	}

	host := os.Getenv("AUTHCORE_DATABASE_HOST")
	if host == "" {
		host = "127.0.0.1"
	}

	portText := os.Getenv("POSTGRES_PORT")
	if portText == "" {
		portText = os.Getenv("AUTHCORE_DATABASE_PORT")
	}
	if portText == "" {
		portText = "15432"
	}

	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		t.Fatalf("invalid PostgreSQL port: %q", portText)
	}

	connectionURL := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(migratorUser, migratorPassword),
		Host:   net.JoinHostPort(host, strconv.Itoa(port)),
		Path:   "/" + databaseName,
	}

	query := connectionURL.Query()
	sslMode := os.Getenv("AUTHCORE_DATABASE_SSL_MODE")
	if sslMode == "" {
		sslMode = "disable"
	}
	query.Set("sslmode", sslMode)

	if sslMode == "verify-full" {
		rootCert := os.Getenv("AUTHCORE_DATABASE_SSL_ROOT_CERT")
		if rootCert == "" {
			t.Fatal("AUTHCORE_DATABASE_SSL_ROOT_CERT is required for verify-full")
		}
		query.Set("sslrootcert", rootCert)
	}

	connectionURL.RawQuery = query.Encode()

	db, err := sql.Open("pgx", connectionURL.String())
	if err != nil {
		t.Fatalf("open migration database connection: %v", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Errorf("close migration database connection: %v", err)
		}
	}()

	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(1 * time.Minute)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		15*time.Second,
	)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("connect using migration account: %v", err)
	}

	var currentUser, currentDatabase string
	if err := db.QueryRowContext(
		ctx,
		"SELECT current_user, current_database()",
	).Scan(&currentUser, &currentDatabase); err != nil {
		t.Fatalf("verify migration database identity: %v", err)
	}

	if currentUser != migratorUser {
		t.Fatalf(
			"connected as %q, expected migration role %q",
			currentUser,
			migratorUser,
		)
	}

	if currentDatabase != databaseName {
		t.Fatalf(
			"connected to %q, expected database %q",
			currentDatabase,
			databaseName,
		)
	}

	// Creation must be idempotent.
	if err := EnsureHistoryTable(ctx, db); err != nil {
		t.Fatalf("create migration history table: %v", err)
	}

	if err := EnsureHistoryTable(ctx, db); err != nil {
		t.Fatalf("repeat migration history table creation: %v", err)
	}

	applied, err := LoadAppliedMigrations(ctx, db)
	if err != nil {
		t.Fatalf("load migration history: %v", err)
	}

	var (
		tableOwner     string
		appSchemaUsage bool
		appTableSelect bool
		columnCount    int
	)

	err = db.QueryRowContext(ctx, `
		SELECT
			pg_get_userbyid(c.relowner),
			has_schema_privilege(
				'authcore_app', 'authcore_meta', 'USAGE'
			),
			has_table_privilege(
				'authcore_app', c.oid, 'SELECT'
			)
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'authcore_meta'
		  AND c.relname = 'schema_migrations'
		  AND c.relkind = 'r'
	`).Scan(
		&tableOwner,
		&appSchemaUsage,
		&appTableSelect,
	)
	if err != nil {
		t.Fatalf("verify migration history table ownership: %v", err)
	}

	if tableOwner != migratorUser {
		t.Fatalf(
			"history table owner = %q, want %q",
			tableOwner,
			migratorUser,
		)
	}

	if appSchemaUsage || appTableSelect {
		t.Fatal("application role unexpectedly has access to migration history")
	}

	err = db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM information_schema.columns
		WHERE table_schema = 'authcore_meta'
		  AND table_name = 'schema_migrations'
	`).Scan(&columnCount)
	if err != nil {
		t.Fatalf("verify migration history columns: %v", err)
	}

	if columnCount != 5 {
		t.Fatalf("history table has %d columns, want 5", columnCount)
	}

	t.Log("Migration history table created and loaded")
	t.Logf("Connected database: %s", currentDatabase)
	t.Logf("Migration role: %s", currentUser)
	t.Logf("History table owner: %s", tableOwner)
	t.Logf("History column count: %d", columnCount)
	t.Logf("Applied migration records: %d", len(applied))
	t.Log(fmt.Sprintf("Application history access: schema=%t, select=%t",
		appSchemaUsage, appTableSelect))
}
