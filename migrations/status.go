package migrations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"time"
)

type MigrationState string

const (
	MigrationPending MigrationState = "pending"
	MigrationApplied MigrationState = "applied"
)

// MigrationStatus describes the current state of one migration.
type MigrationStatus struct {
	Migration       Migration
	State           MigrationState
	AppliedAt       time.Time
	ExecutionTimeMS int64
}

// StatusReport describes the available migrations and their database state.
type StatusReport struct {
	Migrations          []MigrationStatus
	AppliedCount        int
	PendingCount        int
	LatestApplied       *MigrationStatus
	HistoryTablePresent bool
}

// Inspect reads migration history and validates it against the migration source.
//
// This function does not create or modify database objects.
func Inspect(
	ctx context.Context,
	db *sql.DB,
	source fs.FS,
) (StatusReport, error) {
	report := StatusReport{
		Migrations: make([]MigrationStatus, 0),
	}

	if ctx == nil {
		return report, errors.New("migration status context is required")
	}

	if db == nil {
		return report, errors.New("migration status database is required")
	}

	if source == nil {
		return report, errors.New("migration status filesystem is required")
	}

	available, err := Discover(source)
	if err != nil {
		return report, fmt.Errorf("discover migrations: %w", err)
	}

	err = db.QueryRowContext(
		ctx,
		`SELECT to_regclass('authcore_meta.schema_migrations') IS NOT NULL`,
	).Scan(&report.HistoryTablePresent)
	if err != nil {
		return report, fmt.Errorf("inspect migration history table: %w", err)
	}

	var appliedHistory []AppliedMigration

	if report.HistoryTablePresent {
		appliedHistory, err = loadAppliedMigrations(ctx, db)
		if err != nil {
			return report, err
		}
	}

	availableByVersion := make(map[uint64]Migration, len(available))

	for _, migration := range available {
		availableByVersion[migration.Version] = migration
	}

	appliedByVersion := make(map[uint64]AppliedMigration, len(appliedHistory))

	for _, applied := range appliedHistory {
		migration, exists := availableByVersion[applied.Version]
		if !exists {
			return report, fmt.Errorf(
				"applied migration %06d (%s) is missing from the migration source",
				applied.Version,
				applied.Name,
			)
		}

		if migration.Name != applied.Name {
			return report, fmt.Errorf(
				"migration %06d name mismatch: database=%q source=%q",
				applied.Version,
				applied.Name,
				migration.Name,
			)
		}

		if migration.Checksum != applied.Checksum {
			return report, fmt.Errorf(
				"migration %06d checksum mismatch: %s",
				applied.Version,
				migration.Filename,
			)
		}

		appliedByVersion[applied.Version] = applied
	}

	var highestAppliedVersion uint64

	for version := range appliedByVersion {
		if version > highestAppliedVersion {
			highestAppliedVersion = version
		}
	}

	for _, migration := range available {
		status := MigrationStatus{
			Migration: migration,
			State:     MigrationPending,
		}

		if applied, exists := appliedByVersion[migration.Version]; exists {
			status.State = MigrationApplied
			status.AppliedAt = applied.AppliedAt
			status.ExecutionTimeMS = applied.ExecutionTimeMS
			report.AppliedCount++
		} else {
			if migration.Version <= highestAppliedVersion {
				return report, fmt.Errorf(
					"pending migration %06d (%s) is older than latest applied migration %06d",
					migration.Version,
					migration.Filename,
					highestAppliedVersion,
				)
			}

			report.PendingCount++
		}

		if status.State == MigrationApplied {
			if report.LatestApplied == nil ||
				status.Migration.Version > report.LatestApplied.Migration.Version {
				latest := status
				report.LatestApplied = &latest
			}
		}

		report.Migrations = append(report.Migrations, status)
	}

	return report, nil
}
