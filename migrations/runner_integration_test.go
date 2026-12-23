package migrations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const (
	runnerIntegrationVersion int64 = 999999
	runnerIntegrationName          = "runner_integration"
	runnerIntegrationTable         = "authcore.__migration_runner_integration_check"
)

const runnerIntegrationSQL = `
CREATE TABLE authcore.__migration_runner_integration_check (
    id BIGINT PRIMARY KEY,
    value TEXT NOT NULL
);

INSERT INTO authcore.__migration_runner_integration_check (id, value)
VALUES (1, 'migration-applied');
`

func openRunnerIntegrationDB(t *testing.T) *sql.DB {
	t.Helper()

	migratorUser := os.Getenv("AUTHCORE_MIGRATOR_USER")
	migratorPassword := os.Getenv("AUTHCORE_MIGRATOR_PASSWORD")
	databaseName := os.Getenv("POSTGRES_DB")

	if migratorUser == "" || migratorPassword == "" || databaseName == "" {
		t.Fatal("migration database credentials and database name are required")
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
		t.Fatalf("open migration database: %v", err)
	}

	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		15*time.Second,
	)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		t.Fatalf("connect using migration account: %v", err)
	}

	var currentUser string
	if err := db.QueryRowContext(ctx, `SELECT current_user`).Scan(&currentUser); err != nil {
		_ = db.Close()
		t.Fatalf("verify migration database identity: %v", err)
	}

	if currentUser != migratorUser {
		_ = db.Close()
		t.Fatalf("connected as %q, want %q", currentUser, migratorUser)
	}

	return db
}

func TestRunnerIntegration(t *testing.T) {
	if os.Getenv("AUTHCORE_RUN_MIGRATION_INTEGRATION") != "1" {
		t.Skip("set AUTHCORE_RUN_MIGRATION_INTEGRATION=1 to enable")
	}

	db := openRunnerIntegrationDB(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		30*time.Second,
	)
	defer cancel()

	if err := EnsureHistoryTable(ctx, db); err != nil {
		_ = db.Close()
		t.Fatalf("ensure migration history table: %v", err)
	}

	var existingName string
	err := db.QueryRowContext(
		ctx,
		`SELECT name
		 FROM authcore_meta.schema_migrations
		 WHERE version = $1`,
		runnerIntegrationVersion,
	).Scan(&existingName)

	if err == nil && existingName != runnerIntegrationName {
		_ = db.Close()
		t.Fatalf(
			"reserved integration version %d belongs to migration %q",
			runnerIntegrationVersion,
			existingName,
		)
	}

	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		_ = db.Close()
		t.Fatalf("inspect reserved integration migration version: %v", err)
	}

	// Remove stale artifacts from an interrupted previous test run,
	// but never remove a migration with a different recorded name.
	if _, err := db.ExecContext(
		ctx,
		`DROP TABLE IF EXISTS `+runnerIntegrationTable,
	); err != nil {
		_ = db.Close()
		t.Fatalf("remove stale integration table: %v", err)
	}

	if _, err := db.ExecContext(
		ctx,
		`DELETE FROM authcore_meta.schema_migrations
		 WHERE version = $1 AND name = $2`,
		runnerIntegrationVersion,
		runnerIntegrationName,
	); err != nil {
		_ = db.Close()
		t.Fatalf("remove stale integration history: %v", err)
	}

	t.Cleanup(func() {
		cleanupContext, cleanupCancel := context.WithTimeout(
			context.Background(),
			10*time.Second,
		)
		defer cleanupCancel()

		if _, err := db.ExecContext(
			cleanupContext,
			`DROP TABLE IF EXISTS `+runnerIntegrationTable,
		); err != nil {
			t.Errorf("clean up integration table: %v", err)
		}

		if _, err := db.ExecContext(
			cleanupContext,
			`DELETE FROM authcore_meta.schema_migrations
			 WHERE version = $1 AND name = $2`,
			runnerIntegrationVersion,
			runnerIntegrationName,
		); err != nil {
			t.Errorf("clean up integration history: %v", err)
		}

		if err := db.Close(); err != nil {
			t.Errorf("close integration database: %v", err)
		}
	})

	source := fstest.MapFS{
		"999999_runner_integration.up.sql": &fstest.MapFile{
			Data: []byte(runnerIntegrationSQL),
		},
	}

	runner := &Runner{
		DB:     db,
		Source: source,
	}

	t.Run("concurrent runners apply once", func(t *testing.T) {
		start := make(chan struct{})
		type response struct {
			result RunResult
			err    error
		}

		responses := make(chan response, 2)
		var waitGroup sync.WaitGroup

		for index := 0; index < 2; index++ {
			waitGroup.Add(1)

			go func() {
				defer waitGroup.Done()
				<-start

				result, err := runner.Run(ctx)
				responses <- response{
					result: result,
					err:    err,
				}
			}()
		}

		close(start)
		waitGroup.Wait()
		close(responses)

		totalApplied := 0
		totalAlreadyApplied := 0

		for item := range responses {
			if item.err != nil {
				t.Fatalf("concurrent migration run failed: %v", item.err)
			}

			totalApplied += len(item.result.Applied)
			totalAlreadyApplied += item.result.AlreadyApplied
		}

		if totalApplied != 1 {
			t.Fatalf("total applied migrations = %d, want 1", totalApplied)
		}

		if totalAlreadyApplied != 1 {
			t.Fatalf(
				"total already-applied migrations = %d, want 1",
				totalAlreadyApplied,
			)
		}
	})

	t.Run("multiple SQL statements committed", func(t *testing.T) {
		var value string

		err := db.QueryRowContext(
			ctx,
			`SELECT value
			 FROM `+runnerIntegrationTable+`
			 WHERE id = 1`,
		).Scan(&value)

		if err != nil {
			t.Fatalf("read migration-created record: %v", err)
		}

		if value != "migration-applied" {
			t.Fatalf("migration-created value = %q", value)
		}
	})

	t.Run("second run does not reapply", func(t *testing.T) {
		result, err := runner.Run(ctx)
		if err != nil {
			t.Fatalf("repeat migration run: %v", err)
		}

		if len(result.Applied) != 0 {
			t.Fatalf("applied count = %d, want 0", len(result.Applied))
		}

		if result.AlreadyApplied != 1 {
			t.Fatalf(
				"already-applied count = %d, want 1",
				result.AlreadyApplied,
			)
		}
	})

	t.Run("late lower version is rejected", func(t *testing.T) {
		outOfOrderTable := "authcore.__migration_runner_out_of_order_check"

		source := fstest.MapFS{
			"999998_late_added.up.sql": &fstest.MapFile{
				Data: []byte(
					"CREATE TABLE " + outOfOrderTable + " (id BIGINT PRIMARY KEY);",
				),
			},
			"999999_runner_integration.up.sql": &fstest.MapFile{
				Data: []byte(runnerIntegrationSQL),
			},
		}

		outOfOrderRunner := &Runner{
			DB:     db,
			Source: source,
		}

		_, err := outOfOrderRunner.Run(ctx)
		if err == nil {
			t.Fatal("expected out-of-order migration error")
		}

		if !containsRunnerError(err, "older than latest applied migration") {
			t.Fatalf("unexpected migration ordering error: %v", err)
		}

		var tableExists bool

		err = db.QueryRowContext(
			ctx,
			`SELECT to_regclass($1) IS NOT NULL`,
			outOfOrderTable,
		).Scan(&tableExists)
		if err != nil {
			t.Fatalf("verify out-of-order migration was not executed: %v", err)
		}

		if tableExists {
			t.Fatal("out-of-order migration unexpectedly created its table")
		}
	})

	t.Run("checksum drift is rejected", func(t *testing.T) {
		modifiedSource := fstest.MapFS{
			"999999_runner_integration.up.sql": &fstest.MapFile{
				Data: []byte(runnerIntegrationSQL + "\n-- changed content\n"),
			},
		}

		modifiedRunner := &Runner{
			DB:     db,
			Source: modifiedSource,
		}

		_, err := modifiedRunner.Run(ctx)
		if err == nil {
			t.Fatal("expected checksum mismatch error")
		}

		if !containsRunnerError(err, "checksum mismatch") {
			t.Fatalf("unexpected checksum drift error: %v", err)
		}
	})

	t.Run("missing applied migration is rejected", func(t *testing.T) {
		emptyRunner := &Runner{
			DB: db,
			Source: fstest.MapFS{
				"README.md": &fstest.MapFile{
					Data: []byte("# Empty migration set"),
				},
			},
		}

		_, err := emptyRunner.Run(ctx)
		if err == nil {
			t.Fatal("expected missing migration error")
		}

		if !containsRunnerError(err, "missing from the migration source") {
			t.Fatalf("unexpected missing migration error: %v", err)
		}
	})

	t.Log(fmt.Sprintf(
		"Migration runner verified with advisory lock ID %d",
		migrationAdvisoryLockID,
	))
}

func containsRunnerError(err error, expected string) bool {
	if err == nil {
		return false
	}

	for current := err; current != nil; current = errors.Unwrap(current) {
		if containsText(current.Error(), expected) {
			return true
		}
	}

	return false
}

func containsText(value, expected string) bool {
	return len(value) >= len(expected) &&
		(value == expected ||
			len(value) > len(expected) &&
				(value[:len(expected)] == expected ||
					containsText(value[1:], expected)))
}
