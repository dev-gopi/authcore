package migrations

import (
	"io/fs"
	"strings"
	"testing"
)

func TestCoreReturnsEmbeddedFilesystem(t *testing.T) {
	core, err := Core()
	if err != nil {
		t.Fatalf("Core() error = %v", err)
	}

	content, err := fs.ReadFile(core, "README.md")
	if err != nil {
		t.Fatalf("read embedded migration README: %v", err)
	}

	if !strings.Contains(string(content), "forward-only PostgreSQL migrations") {
		t.Fatal("embedded migration README does not contain expected documentation")
	}
}

func TestCoreFilesystemDoesNotExposeParentDirectory(t *testing.T) {
	core, err := Core()
	if err != nil {
		t.Fatalf("Core() error = %v", err)
	}

	if _, err := fs.Stat(core, "embed.go"); err == nil {
		t.Fatal("migration filesystem unexpectedly exposes its parent directory")
	}
}

func TestCoreCanBeUsedForMigrationDiscovery(t *testing.T) {
	core, err := Core()
	if err != nil {
		t.Fatalf("Core() error = %v", err)
	}

	found, err := Discover(core)
	if err != nil {
		t.Fatalf("Discover() error = %v", err)
	}

	// No SQL migrations have been created yet.
	if len(found) != 0 {
		t.Fatalf("migration count = %d, want 0", len(found))
	}
}
