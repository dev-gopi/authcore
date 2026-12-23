package migrations

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

const createHistoryTableSQL = `
CREATE TABLE IF NOT EXISTS authcore_meta.schema_migrations (
    version BIGINT NOT NULL,
    name TEXT NOT NULL,
    checksum TEXT NOT NULL,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    execution_time_ms BIGINT NOT NULL,

    CONSTRAINT schema_migrations_pkey
        PRIMARY KEY (version),

    CONSTRAINT schema_migrations_version_check
        CHECK (version BETWEEN 1 AND 999999),

    CONSTRAINT schema_migrations_name_check
        CHECK (name ~ '^([a-z][a-z0-9]*)(_[a-z0-9]+)*$'),

    CONSTRAINT schema_migrations_checksum_check
        CHECK (checksum ~ '^[0-9a-f]{64}$'),

    CONSTRAINT schema_migrations_execution_time_check
        CHECK (execution_time_ms >= 0)
)
`

const loadHistorySQL = `
SELECT
    version,
    name,
    checksum,
    applied_at,
    execution_time_ms
FROM authcore_meta.schema_migrations
ORDER BY version ASC
`

// AppliedMigration represents a migration recorded in PostgreSQL.
type AppliedMigration struct {
	Version         uint64
	Name            string
	Checksum        string
	AppliedAt       time.Time
	ExecutionTimeMS int64
}

type historyExecer interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

// EnsureHistoryTable creates the migration history table when it does not exist.
//
// The caller must connect using the dedicated migration database account.
func EnsureHistoryTable(ctx context.Context, executor historyExecer) error {
	if ctx == nil {
		return errors.New("migration history context is required")
	}

	if executor == nil {
		return errors.New("migration history database is required")
	}

	if _, err := executor.ExecContext(ctx, createHistoryTableSQL); err != nil {
		return fmt.Errorf("create migration history table: %w", err)
	}

	return nil
}

// LoadAppliedMigrations returns recorded migrations in ascending version order.
func LoadAppliedMigrations(
	ctx context.Context,
	db *sql.DB,
) ([]AppliedMigration, error) {
	if ctx == nil {
		return nil, errors.New("migration history context is required")
	}

	if db == nil {
		return nil, errors.New("migration history database is required")
	}

	return loadAppliedMigrations(ctx, db)
}

type historyQueryer interface {
	QueryContext(
		context.Context,
		string,
		...any,
	) (*sql.Rows, error)
}

func loadAppliedMigrations(
	ctx context.Context,
	queryer historyQueryer,
) ([]AppliedMigration, error) {
	rows, err := queryer.QueryContext(ctx, loadHistorySQL)
	if err != nil {
		return nil, fmt.Errorf("load migration history: %w", err)
	}
	defer rows.Close()

	applied := make([]AppliedMigration, 0)

	for rows.Next() {
		var (
			version         int64
			migration       AppliedMigration
			executionTimeMS int64
		)

		if err := rows.Scan(
			&version,
			&migration.Name,
			&migration.Checksum,
			&migration.AppliedAt,
			&executionTimeMS,
		); err != nil {
			return nil, fmt.Errorf("scan migration history: %w", err)
		}

		if version < 1 || version > 999999 {
			return nil, fmt.Errorf(
				"invalid version in migration history: %d",
				version,
			)
		}

		if strings.TrimSpace(migration.Name) == "" {
			return nil, errors.New("migration history contains an empty name")
		}

		if err := validateHistoryChecksum(migration.Checksum); err != nil {
			return nil, err
		}

		if executionTimeMS < 0 {
			return nil, errors.New(
				"migration history contains a negative execution duration",
			)
		}

		migration.Version = uint64(version)
		migration.ExecutionTimeMS = executionTimeMS

		applied = append(applied, migration)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate migration history: %w", err)
	}

	return applied, nil
}

func validateHistoryChecksum(checksum string) error {
	if len(checksum) != 64 {
		return errors.New("migration history contains an invalid checksum length")
	}

	if checksum != strings.ToLower(checksum) {
		return errors.New("migration history checksum must be lowercase hexadecimal")
	}

	if _, err := hex.DecodeString(checksum); err != nil {
		return errors.New("migration history contains an invalid checksum")
	}

	return nil
}
