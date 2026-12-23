package migrations

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"testing/fstest"
)

func TestInspectRejectsNilContext(t *testing.T) {
	_, err := Inspect(nil, &sql.DB{}, fstest.MapFS{})

	if err == nil || !strings.Contains(err.Error(), "context is required") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestInspectRejectsNilDatabase(t *testing.T) {
	_, err := Inspect(context.Background(), nil, fstest.MapFS{})

	if err == nil || !strings.Contains(err.Error(), "database is required") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestInspectRejectsNilFilesystem(t *testing.T) {
	_, err := Inspect(context.Background(), &sql.DB{}, nil)

	if err == nil || !strings.Contains(err.Error(), "filesystem is required") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestInspectRejectsInvalidMigrationBeforeDatabaseAccess(t *testing.T) {
	source := fstest.MapFS{
		"invalid.sql": &fstest.MapFile{
			Data: []byte("SELECT 1;"),
		},
	}

	_, err := Inspect(context.Background(), &sql.DB{}, source)

	if err == nil {
		t.Fatal("expected migration filename validation error")
	}

	if !strings.Contains(err.Error(), "invalid migration filename") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestMigrationStateValues(t *testing.T) {
	if MigrationPending != "pending" {
		t.Fatalf("pending state = %q", MigrationPending)
	}

	if MigrationApplied != "applied" {
		t.Fatalf("applied state = %q", MigrationApplied)
	}
}
