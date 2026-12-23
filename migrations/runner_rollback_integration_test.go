package migrations

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"testing/fstest"
	"time"
)

func TestRunnerRollbackIntegration(t *testing.T) {
	if os.Getenv("AUTHCORE_RUN_MIGRATION_INTEGRATION") != "1" {
		t.Skip("set AUTHCORE_RUN_MIGRATION_INTEGRATION=1 to enable")
	}

	const (
		version  int64 = 999998
		name           = "failure_rollback"
		filename       = "999998_failure_rollback.up.sql"
		table          = "authcore.__migration_runner_rollback_check"
	)

	db := openRunnerIntegrationDB(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		30*time.Second,
	)
	defer cancel()

	cleanupAllowed := false

	t.Cleanup(func() {
		cleanupContext, cleanupCancel := context.WithTimeout(
			context.Background(),
			10*time.Second,
		)
		defer cleanupCancel()

		if cleanupAllowed {
			if _, err := db.ExecContext(
				cleanupContext,
				`DROP TABLE IF EXISTS `+table,
			); err != nil {
				t.Errorf("clean up rollback test table: %v", err)
			}

			if _, err := db.ExecContext(
				cleanupContext,
				`DELETE FROM authcore_meta.schema_migrations
				 WHERE version = $1 AND name = $2`,
				version,
				name,
			); err != nil {
				t.Errorf("clean up rollback test history: %v", err)
			}
		}

		if err := db.Close(); err != nil {
			t.Errorf("close rollback integration database: %v", err)
		}
	})

	if err := EnsureHistoryTable(ctx, db); err != nil {
		t.Fatalf("ensure migration history table: %v", err)
	}

	// Protect any migration record that does not belong to this test.
	var existingName string

	err := db.QueryRowContext(
		ctx,
		`SELECT name
		 FROM authcore_meta.schema_migrations
		 WHERE version = $1`,
		version,
	).Scan(&existingName)

	if err == nil && existingName != name {
		t.Fatalf(
			"reserved rollback-test version %d belongs to migration %q",
			version,
			existingName,
		)
	}

	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("inspect reserved rollback-test version: %v", err)
	}

	cleanupAllowed = true

	// Remove only artifacts belonging to this test from an interrupted run.
	if _, err := db.ExecContext(
		ctx,
		`DROP TABLE IF EXISTS `+table,
	); err != nil {
		t.Fatalf("remove stale rollback-test table: %v", err)
	}

	if _, err := db.ExecContext(
		ctx,
		`DELETE FROM authcore_meta.schema_migrations
		 WHERE version = $1 AND name = $2`,
		version,
		name,
	); err != nil {
		t.Fatalf("remove stale rollback-test history: %v", err)
	}

	t.Run("failed migration rolls back all SQL statements", func(t *testing.T) {
		failingSQL := `
CREATE TABLE authcore.__migration_runner_rollback_check (
    id BIGINT PRIMARY KEY,
    value TEXT NOT NULL
);

INSERT INTO authcore.__migration_runner_rollback_check (id, value)
VALUES (1, 'must-be-rolled-back');

SELECT 1 / 0;
`

		source := fstest.MapFS{
			filename: &fstest.MapFile{
				Data: []byte(failingSQL),
			},
		}

		runner := &Runner{
			DB:     db,
			Source: source,
		}

		_, err := runner.Run(ctx)
		if err == nil {
			t.Fatal("expected migration execution error")
		}

		var tableExists bool

		err = db.QueryRowContext(
			ctx,
			`SELECT to_regclass($1) IS NOT NULL`,
			table,
		).Scan(&tableExists)
		if err != nil {
			t.Fatalf("check rollback table: %v", err)
		}

		if tableExists {
			t.Fatal("table exists after failed migration; rollback did not work")
		}

		var historyExists bool

		err = db.QueryRowContext(
			ctx,
			`SELECT EXISTS (
				SELECT 1
				FROM authcore_meta.schema_migrations
				WHERE version = $1
			)`,
			version,
		).Scan(&historyExists)
		if err != nil {
			t.Fatalf("check failed migration history: %v", err)
		}

		if historyExists {
			t.Fatal("failed migration unexpectedly has a history record")
		}

		t.Log("Failed migration rolled back without schema or history residue")
	})

	t.Run("corrected migration can be retried", func(t *testing.T) {
		correctedSQL := `
CREATE TABLE authcore.__migration_runner_rollback_check (
    id BIGINT PRIMARY KEY,
    value TEXT NOT NULL
);

INSERT INTO authcore.__migration_runner_rollback_check (id, value)
VALUES (1, 'retry-succeeded');
`

		source := fstest.MapFS{
			filename: &fstest.MapFile{
				Data: []byte(correctedSQL),
			},
		}

		runner := &Runner{
			DB:     db,
			Source: source,
		}

		result, err := runner.Run(ctx)
		if err != nil {
			t.Fatalf("retry corrected migration: %v", err)
		}

		if len(result.Applied) != 1 {
			t.Fatalf("applied migrations = %d, want 1", len(result.Applied))
		}

		if result.Applied[0].Version != uint64(version) {
			t.Fatalf(
				"applied version = %d, want %d",
				result.Applied[0].Version,
				version,
			)
		}

		var value string

		err = db.QueryRowContext(
			ctx,
			`SELECT value FROM `+table+` WHERE id = 1`,
		).Scan(&value)
		if err != nil {
			t.Fatalf("read retried migration data: %v", err)
		}

		if value != "retry-succeeded" {
			t.Fatalf("stored value = %q, want retry-succeeded", value)
		}

		var historyCount int

		err = db.QueryRowContext(
			ctx,
			`SELECT COUNT(*)
			 FROM authcore_meta.schema_migrations
			 WHERE version = $1
			   AND name = $2`,
			version,
			name,
		).Scan(&historyCount)
		if err != nil {
			t.Fatalf("verify successful retry history: %v", err)
		}

		if historyCount != 1 {
			t.Fatalf("history records = %d, want 1", historyCount)
		}

		t.Log("Corrected migration succeeded using the same version")
	})

	t.Log("Migration rollback and retry behaviour verified")
}
