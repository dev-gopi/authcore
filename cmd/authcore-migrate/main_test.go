package main

import (
	"strings"
	"testing"
	"time"

	"github.com/dev-gopi/authcore/migrations"
)

func TestRunHelp(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{
			name: "no arguments",
			args: nil,
		},
		{
			name: "help command",
			args: []string{"help"},
		},
		{
			name: "short help flag",
			args: []string{"-h"},
		},
		{
			name: "long help flag",
			args: []string{"--help"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var stdout strings.Builder
			var stderr strings.Builder

			if err := run(test.args, &stdout, &stderr); err != nil {
				t.Fatalf("run() error = %v", err)
			}

			output := stdout.String()
			for _, expected := range []string{
				"AuthCore database migration tool",
				"up",
				"status",
				"version",
				"AUTHCORE_MIGRATOR_USER",
			} {
				if !strings.Contains(output, expected) {
					t.Errorf("help output does not contain %q", expected)
				}
			}

			if stderr.Len() != 0 {
				t.Errorf("unexpected stderr output: %s", stderr.String())
			}
		})
	}
}

func TestRunRejectsUnknownCommand(t *testing.T) {
	var stdout strings.Builder
	var stderr strings.Builder

	err := run([]string{"unknown"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected an error for an unknown command")
	}

	if !strings.Contains(err.Error(), `unknown command "unknown"`) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRunRejectsAdditionalArguments(t *testing.T) {
	var stdout strings.Builder
	var stderr strings.Builder

	err := run([]string{"status", "unexpected"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected an error for additional arguments")
	}

	if !strings.Contains(err.Error(), "does not accept additional arguments") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRunRejectsNilOutputWriters(t *testing.T) {
	if err := run([]string{"help"}, nil, nil); err == nil {
		t.Fatal("expected an error for nil output writers")
	}
}

func TestWriteStatus(t *testing.T) {
	appliedAt := time.Date(
		2026, time.December, 23,
		10, 30, 0, 0,
		time.UTC,
	)

	report := migrations.StatusReport{
		HistoryTablePresent: true,
		AppliedCount:        1,
		PendingCount:        1,
		Migrations: []migrations.MigrationStatus{
			{
				Migration: migrations.Migration{
					Version:  1,
					Name:     "create_users",
					Filename: "000001_create_users.up.sql",
				},
				State:           migrations.MigrationApplied,
				AppliedAt:       appliedAt,
				ExecutionTimeMS: 18,
			},
			{
				Migration: migrations.Migration{
					Version:  2,
					Name:     "create_sessions",
					Filename: "000002_create_sessions.up.sql",
				},
				State: migrations.MigrationPending,
			},
		},
	}

	var output strings.Builder

	if err := writeStatus(&output, report); err != nil {
		t.Fatalf("writeStatus() error = %v", err)
	}

	for _, expected := range []string{
		"Migration history table: present",
		"Migration files: 2",
		"Applied: 1",
		"Pending: 1",
		"000001",
		"create_users",
		"applied",
		"2026-12-23T10:30:00Z",
		"18 ms",
		"000002",
		"create_sessions",
		"pending",
	} {
		if !strings.Contains(output.String(), expected) {
			t.Errorf("status output does not contain %q", expected)
		}
	}
}

func TestWriteStatusWithoutHistory(t *testing.T) {
	var output strings.Builder

	report := migrations.StatusReport{
		HistoryTablePresent: false,
		Migrations:          make([]migrations.MigrationStatus, 0),
	}

	if err := writeStatus(&output, report); err != nil {
		t.Fatalf("writeStatus() error = %v", err)
	}

	for _, expected := range []string{
		"Migration history table: not present",
		"Applied: 0",
		"Pending: 0",
		"No migration files found.",
	} {
		if !strings.Contains(output.String(), expected) {
			t.Errorf("status output does not contain %q", expected)
		}
	}
}

func TestWriteVersion(t *testing.T) {
	tests := []struct {
		name     string
		report   migrations.StatusReport
		expected string
	}{
		{
			name: "history not initialized",
			report: migrations.StatusReport{
				HistoryTablePresent: false,
			},
			expected: "Migration history is not initialized",
		},
		{
			name: "no migrations applied",
			report: migrations.StatusReport{
				HistoryTablePresent: true,
			},
			expected: "No migrations have been applied.",
		},
		{
			name: "latest migration applied",
			report: migrations.StatusReport{
				HistoryTablePresent: true,
				LatestApplied: &migrations.MigrationStatus{
					Migration: migrations.Migration{
						Version: 2,
						Name:    "create_sessions",
					},
				},
			},
			expected: "Latest applied migration: 000002_create_sessions",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var output strings.Builder

			if err := writeVersion(&output, test.report); err != nil {
				t.Fatalf("writeVersion() error = %v", err)
			}

			if !strings.Contains(output.String(), test.expected) {
				t.Fatalf(
					"output %q does not contain %q",
					output.String(),
					test.expected,
				)
			}
		})
	}
}
