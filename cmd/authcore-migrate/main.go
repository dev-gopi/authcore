package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/dev-gopi/authcore/internal/platform/config"
	"github.com/dev-gopi/authcore/internal/platform/database"
	"github.com/dev-gopi/authcore/migrations"
)

const migrationApplicationName = "authcore-migrate"

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		slog.Error("AuthCore migration command failed", "error", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	if stdout == nil || stderr == nil {
		return errors.New("command output writers are required")
	}

	if len(args) == 0 {
		return writeUsage(stdout)
	}

	command := strings.TrimSpace(args[0])

	switch command {
	case "help", "-h", "--help":
		if len(args) != 1 {
			return errors.New("help does not accept additional arguments")
		}
		return writeUsage(stdout)

	case "up", "status", "version":
		if len(args) != 1 {
			return fmt.Errorf("command %q does not accept additional arguments", command)
		}

	default:
		return fmt.Errorf("unknown command %q; run authcore-migrate help", command)
	}

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	return execute(ctx, command, stdout)
}

func execute(ctx context.Context, command string, stdout io.Writer) (runErr error) {
	cfg, err := config.LoadMigratorDatabase()
	if err != nil {
		return fmt.Errorf("load migrator database configuration: %w", err)
	}

	startupContext, cancelStartup := context.WithTimeout(
		ctx,
		cfg.ConnectionTimeout,
	)

	postgres, err := database.OpenPostgresWithApplicationName(
		startupContext,
		cfg,
		migrationApplicationName,
	)

	cancelStartup()

	if err != nil {
		return fmt.Errorf("initialize migrator PostgreSQL connection: %w", err)
	}

	defer func() {
		if closeErr := postgres.Close(); closeErr != nil {
			runErr = errors.Join(
				runErr,
				fmt.Errorf("close migrator PostgreSQL connection: %w", closeErr),
			)
		}
	}()

	source, err := migrations.Core()
	if err != nil {
		return fmt.Errorf("load embedded migration filesystem: %w", err)
	}

	switch command {
	case "up":
		runner := migrations.Runner{
			DB:     postgres.Pool(),
			Source: source,
		}

		result, err := runner.Run(ctx)
		if err != nil {
			return fmt.Errorf("execute database migrations: %w", err)
		}

		for _, migration := range result.Applied {
			if _, err := fmt.Fprintf(
				stdout,
				"Applied %06d_%s.up.sql\n",
				migration.Version,
				migration.Name,
			); err != nil {
				return fmt.Errorf("write migration output: %w", err)
			}
		}

		if len(result.Applied) == 0 {
			if _, err := fmt.Fprintln(stdout, "No pending migrations."); err != nil {
				return fmt.Errorf("write migration output: %w", err)
			}
		}

		if _, err := fmt.Fprintf(
			stdout,
			"Migration run complete: applied=%d already_applied=%d\n",
			len(result.Applied),
			result.AlreadyApplied,
		); err != nil {
			return fmt.Errorf("write migration summary: %w", err)
		}

		return nil

	case "status":
		report, err := migrations.Inspect(ctx, postgres.Pool(), source)
		if err != nil {
			return fmt.Errorf("inspect database migration status: %w", err)
		}

		return writeStatus(stdout, report)

	case "version":
		report, err := migrations.Inspect(ctx, postgres.Pool(), source)
		if err != nil {
			return fmt.Errorf("inspect database migration version: %w", err)
		}

		return writeVersion(stdout, report)

	default:
		return fmt.Errorf("unsupported migration command %q", command)
	}
}

func writeStatus(stdout io.Writer, report migrations.StatusReport) error {
	historyState := "present"
	if !report.HistoryTablePresent {
		historyState = "not present"
	}

	if _, err := fmt.Fprintf(
		stdout,
		"Migration history table: %s\nMigration files: %d\nApplied: %d\nPending: %d\n",
		historyState,
		len(report.Migrations),
		report.AppliedCount,
		report.PendingCount,
	); err != nil {
		return fmt.Errorf("write migration status summary: %w", err)
	}

	if len(report.Migrations) == 0 {
		_, err := fmt.Fprintln(stdout, "No migration files found.")
		if err != nil {
			return fmt.Errorf("write empty migration status: %w", err)
		}
		return nil
	}

	writer := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)

	if _, err := fmt.Fprintln(
		writer,
		"VERSION\tNAME\tSTATE\tAPPLIED AT\tEXECUTION",
	); err != nil {
		return fmt.Errorf("write migration status header: %w", err)
	}

	for _, status := range report.Migrations {
		appliedAt := "-"
		execution := "-"

		if status.State == migrations.MigrationApplied {
			appliedAt = status.AppliedAt.Format(time.RFC3339)
			execution = fmt.Sprintf("%d ms", status.ExecutionTimeMS)
		}

		if _, err := fmt.Fprintf(
			writer,
			"%06d\t%s\t%s\t%s\t%s\n",
			status.Migration.Version,
			status.Migration.Name,
			string(status.State),
			appliedAt,
			execution,
		); err != nil {
			return fmt.Errorf("write migration status row: %w", err)
		}
	}

	if err := writer.Flush(); err != nil {
		return fmt.Errorf("flush migration status output: %w", err)
	}

	return nil
}

func writeVersion(stdout io.Writer, report migrations.StatusReport) error {
	if !report.HistoryTablePresent {
		_, err := fmt.Fprintln(
			stdout,
			"Migration history is not initialized; no migrations have been applied.",
		)
		if err != nil {
			return fmt.Errorf("write migration version: %w", err)
		}
		return nil
	}

	if report.LatestApplied == nil {
		_, err := fmt.Fprintln(stdout, "No migrations have been applied.")
		if err != nil {
			return fmt.Errorf("write migration version: %w", err)
		}
		return nil
	}

	latest := report.LatestApplied.Migration

	if _, err := fmt.Fprintf(
		stdout,
		"Latest applied migration: %06d_%s\n",
		latest.Version,
		latest.Name,
	); err != nil {
		return fmt.Errorf("write migration version: %w", err)
	}

	return nil
}

func writeUsage(stdout io.Writer) error {
	_, err := fmt.Fprintln(stdout, `AuthCore database migration tool

Usage:
  authcore-migrate <command>

Commands:
  up       Apply pending database migrations
  status   Show applied and pending migrations
  version  Show the latest applied migration
  help     Show this help message

Configuration:
  Uses the dedicated AUTHCORE_MIGRATOR_USER and
  AUTHCORE_MIGRATOR_PASSWORD database credentials.`)

	if err != nil {
		return fmt.Errorf("write command usage: %w", err)
	}

	return nil
}
