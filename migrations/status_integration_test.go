package migrations

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestMigrationStatusIntegration(t *testing.T) {
	if testing.Short() || integrationDisabled() {
		t.Skip("set AUTHCORE_RUN_MIGRATION_INTEGRATION=1 to enable")
	}

	const (
		version         uint64 = 999997
		name                   = "status_integration"
		filename               = "999997_status_integration.up.sql"
		pendingFilename        = "999998_add_status_pending.up.sql"
	)

	db := openRunnerIntegrationDB(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		15*time.Second,
	)
	defer cancel()

	var historyExists bool
	if err := db.QueryRowContext(
		ctx,
		`SELECT to_regclass('authcore_meta.schema_migrations') IS NOT NULL`,
	).Scan(&historyExists); err != nil {
		t.Fatalf("inspect migration history table: %v", err)
	}

	if !historyExists {
		t.Fatal("migration history table must already exist; status must not create it")
	}

	// Protect unrelated migration history.
	var existingName string
	err := db.QueryRowContext(
		ctx,
		`SELECT name
		 FROM authcore_meta.schema_migrations
		 WHERE version = $1`,
		int64(version),
	).Scan(&existingName)

	if err == nil && existingName != name {
		t.Fatalf(
			"reserved status-test version %06d belongs to migration %q",
			version,
			existingName,
		)
	}

	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("inspect reserved status-test version: %v", err)
	}

	cleanup := func(cleanupContext context.Context) error {
		_, err := db.ExecContext(
			cleanupContext,
			`DELETE FROM authcore_meta.schema_migrations
			 WHERE version = $1 AND name = $2`,
			int64(version),
			name,
		)
		return err
	}

	if err := cleanup(ctx); err != nil {
		t.Fatalf("remove stale status-test history: %v", err)
	}

	t.Cleanup(func() {
		cleanupContext, cleanupCancel := context.WithTimeout(
			context.Background(),
			5*time.Second,
		)
		defer cleanupCancel()

		if err := cleanup(cleanupContext); err != nil {
			t.Errorf("clean up status-test history: %v", err)
		}

		if err := db.Close(); err != nil {
			t.Errorf("close status integration database: %v", err)
		}
	})

	appliedSQL := "SELECT 1;"
	pendingSQL := "SELECT 2;"

	source := fstest.MapFS{
		filename: &fstest.MapFile{
			Data: []byte(appliedSQL),
		},
		pendingFilename: &fstest.MapFile{
			Data: []byte(pendingSQL),
		},
	}

	discovered, err := Discover(source)
	if err != nil {
		t.Fatalf("discover status-test migrations: %v", err)
	}

	if len(discovered) != 2 {
		t.Fatalf("discovered migrations = %d, want 2", len(discovered))
	}

	// Seed exactly one applied migration record.
	_, err = db.ExecContext(
		ctx,
		`INSERT INTO authcore_meta.schema_migrations (
			version,
			name,
			checksum,
			execution_time_ms
		)
		VALUES ($1, $2, $3, $4)`,
		int64(version),
		name,
		discovered[0].Checksum,
		int64(12),
	)
	if err != nil {
		t.Fatalf("create status-test migration history: %v", err)
	}

	t.Run("reports applied and pending migrations", func(t *testing.T) {
		report, err := Inspect(ctx, db, source)
		if err != nil {
			t.Fatalf("Inspect() error: %v", err)
		}

		if !report.HistoryTablePresent {
			t.Fatal("history table should be present")
		}

		if report.AppliedCount != 1 {
			t.Fatalf("applied count = %d, want 1", report.AppliedCount)
		}

		if report.PendingCount != 1 {
			t.Fatalf("pending count = %d, want 1", report.PendingCount)
		}

		if len(report.Migrations) != 2 {
			t.Fatalf("migration count = %d, want 2", len(report.Migrations))
		}

		if report.Migrations[0].State != MigrationApplied {
			t.Fatalf("first migration state = %q", report.Migrations[0].State)
		}

		if report.Migrations[1].State != MigrationPending {
			t.Fatalf("second migration state = %q", report.Migrations[1].State)
		}

		if report.LatestApplied == nil {
			t.Fatal("expected latest applied migration")
		}

		if report.LatestApplied.Migration.Version != version {
			t.Fatalf(
				"latest applied version = %d, want %d",
				report.LatestApplied.Migration.Version,
				version,
			)
		}

		if report.LatestApplied.ExecutionTimeMS != 12 {
			t.Fatalf(
				"execution time = %d, want 12",
				report.LatestApplied.ExecutionTimeMS,
			)
		}

		if report.LatestApplied.AppliedAt.IsZero() {
			t.Fatal("expected migration application timestamp")
		}
	})

	t.Run("rejects checksum drift", func(t *testing.T) {
		modifiedSource := fstest.MapFS{
			filename: &fstest.MapFile{
				Data: []byte("SELECT 100;"),
			},
			pendingFilename: &fstest.MapFile{
				Data: []byte(pendingSQL),
			},
		}

		_, err := Inspect(ctx, db, modifiedSource)

		if err == nil {
			t.Fatal("expected checksum mismatch error")
		}

		if !strings.Contains(err.Error(), "checksum mismatch") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("rejects missing applied migration", func(t *testing.T) {
		modifiedSource := fstest.MapFS{
			pendingFilename: &fstest.MapFile{
				Data: []byte(pendingSQL),
			},
		}

		_, err := Inspect(ctx, db, modifiedSource)

		if err == nil {
			t.Fatal("expected missing applied migration error")
		}

		if !strings.Contains(err.Error(), "missing from the migration source") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("rejects lower pending version", func(t *testing.T) {
		modifiedSource := fstest.MapFS{
			"999996_older_pending.up.sql": &fstest.MapFile{
				Data: []byte("SELECT 996;"),
			},
			filename: &fstest.MapFile{
				Data: []byte(appliedSQL),
			},
			pendingFilename: &fstest.MapFile{
				Data: []byte(pendingSQL),
			},
		}

		_, err := Inspect(ctx, db, modifiedSource)

		if err == nil {
			t.Fatal("expected out-of-order migration error")
		}

		if !strings.Contains(err.Error(), "older than latest applied migration") {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	// Inspect must not insert, update or delete history records.
	var historyCount int

	if err := db.QueryRowContext(
		ctx,
		`SELECT COUNT(*)
		 FROM authcore_meta.schema_migrations
		 WHERE version = $1 AND name = $2`,
		int64(version),
		name,
	).Scan(&historyCount); err != nil {
		t.Fatalf("verify status history remains unchanged: %v", err)
	}

	if historyCount != 1 {
		t.Fatalf("status inspection changed history; records = %d, want 1", historyCount)
	}

	t.Log("Migration status inspection verified")
}

func integrationDisabled() bool {
	return os.Getenv("AUTHCORE_RUN_MIGRATION_INTEGRATION") != "1"
}
