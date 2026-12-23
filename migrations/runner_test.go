package migrations

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"testing/fstest"
)

func TestRunnerRejectsNilReceiver(t *testing.T) {
	var runner *Runner

	_, err := runner.Run(context.Background())
	if err == nil {
		t.Fatal("expected runner validation error")
	}
}

func TestRunnerRejectsNilContext(t *testing.T) {
	runner := &Runner{
		DB:     &sql.DB{},
		Source: fstest.MapFS{},
	}

	_, err := runner.Run(nil)
	if err == nil {
		t.Fatal("expected context validation error")
	}

	if !strings.Contains(err.Error(), "context is required") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRunnerRejectsNilDatabase(t *testing.T) {
	runner := &Runner{
		Source: fstest.MapFS{},
	}

	_, err := runner.Run(context.Background())
	if err == nil {
		t.Fatal("expected database validation error")
	}

	if !strings.Contains(err.Error(), "database is required") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRunnerRejectsNilFilesystem(t *testing.T) {
	runner := &Runner{
		DB: &sql.DB{},
	}

	_, err := runner.Run(context.Background())
	if err == nil {
		t.Fatal("expected filesystem validation error")
	}

	if !strings.Contains(err.Error(), "filesystem is required") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRunnerRejectsInvalidMigrationSourceBeforeDatabaseAccess(t *testing.T) {
	runner := &Runner{
		DB: &sql.DB{},
		Source: fstest.MapFS{
			"invalid.sql": &fstest.MapFile{
				Data: []byte("SELECT 1;"),
			},
		},
	}

	_, err := runner.Run(context.Background())
	if err == nil {
		t.Fatal("expected migration discovery error")
	}

	if !strings.Contains(err.Error(), "invalid migration filename") {
		t.Fatalf("unexpected error: %v", err)
	}
}
