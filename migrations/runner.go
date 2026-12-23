package migrations

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io/fs"
	"time"
)

const migrationAdvisoryLockID int64 = 0x41555448434F5245

const insertMigrationHistorySQL = `
INSERT INTO authcore_meta.schema_migrations (
    version,
    name,
    checksum,
    execution_time_ms
)
VALUES ($1, $2, $3, $4)
`

// Runner executes embedded PostgreSQL migrations.
type Runner struct {
	DB     *sql.DB
	Source fs.FS
}

// RunResult describes the work performed by one migration run.
type RunResult struct {
	Applied        []Migration
	AlreadyApplied int
}

// Run validates migration history and applies pending migrations.
//
// A PostgreSQL session-level advisory lock prevents multiple migration
// processes from applying migrations concurrently.
//
// Each migration and its history record are committed atomically.
func (r *Runner) Run(
	ctx context.Context,
) (result RunResult, runErr error) {
	if r == nil {
		return result, errors.New("migration runner is required")
	}

	if ctx == nil {
		return result, errors.New("migration runner context is required")
	}

	if r.DB == nil {
		return result, errors.New("migration runner database is required")
	}

	if r.Source == nil {
		return result, errors.New("migration runner filesystem is required")
	}

	migrations, err := Discover(r.Source)
	if err != nil {
		return result, fmt.Errorf("discover migrations: %w", err)
	}

	// Keep the advisory lock and all migration transactions on one
	// dedicated PostgreSQL session.
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		return result, fmt.Errorf("acquire migration database connection: %w", err)
	}

	lockAcquired := false

	defer func() {
		if lockAcquired {
			unlockContext, cancel := context.WithTimeout(
				context.Background(),
				5*time.Second,
			)

			var unlocked bool
			unlockErr := conn.QueryRowContext(
				unlockContext,
				`SELECT pg_advisory_unlock($1)`,
				migrationAdvisoryLockID,
			).Scan(&unlocked)

			cancel()

			if unlockErr == nil && !unlocked {
				unlockErr = errors.New(
					"PostgreSQL advisory migration lock was not released",
				)
			}

			if unlockErr != nil {
				// Do not return a session with a potentially held
				// advisory lock to the connection pool.
				discardErr := conn.Raw(func(any) error {
					return driver.ErrBadConn
				})

				runErr = errors.Join(
					runErr,
					fmt.Errorf("release migration advisory lock: %w", unlockErr),
				)

				if discardErr != nil && !errors.Is(discardErr, driver.ErrBadConn) {
					runErr = errors.Join(
						runErr,
						fmt.Errorf("discard locked database connection: %w", discardErr),
					)
				}
			}
		}

		if closeErr := conn.Close(); closeErr != nil {
			runErr = errors.Join(
				runErr,
				fmt.Errorf("close migration database connection: %w", closeErr),
			)
		}
	}()

	if _, err := conn.ExecContext(
		ctx,
		`SELECT pg_advisory_lock($1)`,
		migrationAdvisoryLockID,
	); err != nil {
		return result, fmt.Errorf("acquire PostgreSQL migration lock: %w", err)
	}

	lockAcquired = true

	if err := EnsureHistoryTable(ctx, conn); err != nil {
		return result, err
	}

	appliedHistory, err := loadAppliedMigrations(ctx, conn)
	if err != nil {
		return result, err
	}

	available := make(map[uint64]Migration, len(migrations))
	for _, migration := range migrations {
		available[migration.Version] = migration
	}

	appliedVersions := make(map[uint64]struct{}, len(appliedHistory))
	var highestAppliedVersion uint64

	// An applied migration must still exist and must retain its
	// original name and checksum.
	for _, applied := range appliedHistory {
		migration, exists := available[applied.Version]
		if !exists {
			return result, fmt.Errorf(
				"applied migration %06d (%s) is missing from the migration source",
				applied.Version,
				applied.Name,
			)
		}

		if migration.Name != applied.Name {
			return result, fmt.Errorf(
				"migration %06d name mismatch: database=%q source=%q",
				applied.Version,
				applied.Name,
				migration.Name,
			)
		}

		if migration.Checksum != applied.Checksum {
			return result, fmt.Errorf(
				"migration %06d checksum mismatch: %s",
				applied.Version,
				migration.Filename,
			)
		}

		appliedVersions[applied.Version] = struct{}{}
		result.AlreadyApplied++

		if applied.Version > highestAppliedVersion {
			highestAppliedVersion = applied.Version
		}
	}

	// Migrations are already sorted by ascending version.
	for _, migration := range migrations {
		if _, exists := appliedVersions[migration.Version]; exists {
			continue
		}

		if migration.Version <= highestAppliedVersion {
			return result, fmt.Errorf(
				"pending migration %06d (%s) is older than latest applied migration %06d",
				migration.Version,
				migration.Filename,
				highestAppliedVersion,
			)
		}

		if err := applyMigration(ctx, conn, migration); err != nil {
			return result, err
		}

		result.Applied = append(result.Applied, migration)
	}

	return result, nil
}

func applyMigration(
	ctx context.Context,
	conn *sql.Conn,
	migration Migration,
) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf(
			"begin migration %06d (%s): %w",
			migration.Version,
			migration.Filename,
			err,
		)
	}

	rollback := func(cause error) error {
		if rollbackErr := tx.Rollback(); rollbackErr != nil &&
			!errors.Is(rollbackErr, sql.ErrTxDone) {
			return errors.Join(
				cause,
				fmt.Errorf("rollback migration %06d: %w", migration.Version, rollbackErr),
			)
		}

		return cause
	}

	// Avoid relying on the connection's default search_path.
	// Application objects must be explicitly schema-qualified.
	if _, err := tx.ExecContext(
		ctx,
		`SET LOCAL search_path TO pg_catalog`,
	); err != nil {
		return rollback(fmt.Errorf(
			"set migration search path for %06d: %w",
			migration.Version,
			err,
		))
	}

	startedAt := time.Now()

	// A migration may contain multiple SQL statements.
	if _, err := tx.ExecContext(ctx, migration.SQL); err != nil {
		return rollback(fmt.Errorf(
			"execute migration %06d (%s): %w",
			migration.Version,
			migration.Filename,
			err,
		))
	}

	executionTimeMS := time.Since(startedAt).Milliseconds()

	if _, err := tx.ExecContext(
		ctx,
		insertMigrationHistorySQL,
		int64(migration.Version),
		migration.Name,
		migration.Checksum,
		executionTimeMS,
	); err != nil {
		return rollback(fmt.Errorf(
			"record migration %06d in history: %w",
			migration.Version,
			err,
		))
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf(
			"commit migration %06d (%s): %w",
			migration.Version,
			migration.Filename,
			err,
		)
	}

	return nil
}
