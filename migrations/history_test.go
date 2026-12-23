package migrations

import (
	"context"
	"database/sql"
	"strings"
	"testing"
)

func TestEnsureHistoryTableRejectsNilDatabase(t *testing.T) {
	err := EnsureHistoryTable(context.Background(), nil)

	if err == nil {
		t.Fatal("expected database validation error")
	}

	if !strings.Contains(err.Error(), "database is required") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestEnsureHistoryTableRejectsNilContext(t *testing.T) {
	err := EnsureHistoryTable(nil, &sql.DB{})

	if err == nil {
		t.Fatal("expected context validation error")
	}

	if !strings.Contains(err.Error(), "context is required") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLoadAppliedMigrationsRejectsNilDatabase(t *testing.T) {
	_, err := LoadAppliedMigrations(context.Background(), nil)

	if err == nil {
		t.Fatal("expected database validation error")
	}

	if !strings.Contains(err.Error(), "database is required") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLoadAppliedMigrationsRejectsNilContext(t *testing.T) {
	_, err := LoadAppliedMigrations(nil, &sql.DB{})

	if err == nil {
		t.Fatal("expected context validation error")
	}

	if !strings.Contains(err.Error(), "context is required") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidateHistoryChecksum(t *testing.T) {
	valid := strings.Repeat("a", 64)

	if err := validateHistoryChecksum(valid); err != nil {
		t.Fatalf("valid checksum rejected: %v", err)
	}

	tests := []struct {
		name     string
		checksum string
	}{
		{
			name:     "empty",
			checksum: "",
		},
		{
			name:     "too short",
			checksum: strings.Repeat("a", 63),
		},
		{
			name:     "too long",
			checksum: strings.Repeat("a", 65),
		},
		{
			name:     "uppercase",
			checksum: strings.Repeat("A", 64),
		},
		{
			name:     "invalid hexadecimal",
			checksum: strings.Repeat("g", 64),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validateHistoryChecksum(test.checksum)

			if err == nil {
				t.Fatal("expected checksum validation error")
			}
		})
	}
}
