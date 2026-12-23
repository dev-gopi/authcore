package migrations

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

func TestDiscoverReturnsMigrationsInVersionOrder(t *testing.T) {
	source := fstest.MapFS{
		"README.md": &fstest.MapFile{
			Data: []byte("# Migration documentation"),
		},
		"000003_add_user_status.up.sql": &fstest.MapFile{
			Data: []byte("ALTER TABLE authcore.users ADD COLUMN status TEXT;"),
		},
		"000001_create_users.up.sql": &fstest.MapFile{
			Data: []byte("CREATE TABLE authcore.users (id BIGINT PRIMARY KEY);"),
		},
		"000002_add_user_email.up.sql": &fstest.MapFile{
			Data: []byte("ALTER TABLE authcore.users ADD COLUMN email TEXT;"),
		},
	}

	actual, err := Discover(source)
	if err != nil {
		t.Fatalf("Discover() error = %v", err)
	}

	if len(actual) != 3 {
		t.Fatalf("migration count = %d, want 3", len(actual))
	}

	expectedVersions := []uint64{1, 2, 3}

	for index, migration := range actual {
		if migration.Version != expectedVersions[index] {
			t.Errorf(
				"migration[%d].Version = %d, want %d",
				index,
				migration.Version,
				expectedVersions[index],
			)
		}

		if migration.SQL == "" {
			t.Errorf("migration[%d] has empty SQL", index)
		}

		if migration.Checksum == "" {
			t.Errorf("migration[%d] has empty checksum", index)
		}
	}
}

func TestDiscoverExtractsMigrationName(t *testing.T) {
	source := fstest.MapFS{
		"000001_create_users.up.sql": &fstest.MapFile{
			Data: []byte("SELECT 1;"),
		},
	}

	actual, err := Discover(source)
	if err != nil {
		t.Fatalf("Discover() error = %v", err)
	}

	if actual[0].Name != "create_users" {
		t.Fatalf("Name = %q, want create_users", actual[0].Name)
	}

	if actual[0].Filename != "000001_create_users.up.sql" {
		t.Fatalf("Filename = %q", actual[0].Filename)
	}
}

func TestDiscoverCalculatesSHA256Checksum(t *testing.T) {
	content := []byte("CREATE TABLE authcore.users (id BIGINT);")

	source := fstest.MapFS{
		"000001_create_users.up.sql": &fstest.MapFile{
			Data: content,
		},
	}

	actual, err := Discover(source)
	if err != nil {
		t.Fatalf("Discover() error = %v", err)
	}

	expectedHash := sha256.Sum256(content)
	expected := hex.EncodeToString(expectedHash[:])

	if actual[0].Checksum != expected {
		t.Fatalf(
			"checksum = %q, want %q",
			actual[0].Checksum,
			expected,
		)
	}
}

func TestDiscoverChecksumChangesWhenContentChanges(t *testing.T) {
	first := fstest.MapFS{
		"000001_create_users.up.sql": &fstest.MapFile{
			Data: []byte("SELECT 1;"),
		},
	}

	second := fstest.MapFS{
		"000001_create_users.up.sql": &fstest.MapFile{
			Data: []byte("SELECT 2;"),
		},
	}

	firstResult, err := Discover(first)
	if err != nil {
		t.Fatal(err)
	}

	secondResult, err := Discover(second)
	if err != nil {
		t.Fatal(err)
	}

	if firstResult[0].Checksum == secondResult[0].Checksum {
		t.Fatal("different migration contents must have different checksums")
	}
}

func TestDiscoverAllowsEmptyMigrationDirectory(t *testing.T) {
	source := fstest.MapFS{
		"README.md": &fstest.MapFile{
			Data: []byte("# No migrations yet"),
		},
	}

	actual, err := Discover(source)
	if err != nil {
		t.Fatalf("Discover() error = %v", err)
	}

	if actual == nil {
		t.Fatal("Discover() returned nil migrations")
	}

	if len(actual) != 0 {
		t.Fatalf("migration count = %d, want 0", len(actual))
	}
}

func TestDiscoverRejectsNilFilesystem(t *testing.T) {
	_, err := Discover(nil)

	if err == nil {
		t.Fatal("expected filesystem validation error")
	}

	if !strings.Contains(err.Error(), "filesystem is required") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDiscoverRejectsInvalidFilenames(t *testing.T) {
	tests := []struct {
		name     string
		filename string
	}{
		{
			name:     "missing leading zeros",
			filename: "1_create_users.up.sql",
		},
		{
			name:     "uppercase description",
			filename: "000001_Create_users.up.sql",
		},
		{
			name:     "zero version",
			filename: "000000_create_users.up.sql",
		},
		{
			name:     "empty description",
			filename: "000001_.up.sql",
		},
		{
			name:     "hyphenated description",
			filename: "000001_create-users.up.sql",
		},
		{
			name:     "down migration",
			filename: "000001_create_users.down.sql",
		},
		{
			name:     "missing description separator",
			filename: "000001create_users.up.sql",
		},
		{
			name:     "missing up suffix",
			filename: "000001_create_users.sql",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			source := fstest.MapFS{
				test.filename: &fstest.MapFile{
					Data: []byte("SELECT 1;"),
				},
			}

			_, err := Discover(source)
			if err == nil {
				t.Fatal("expected invalid filename error")
			}
		})
	}
}

func TestDiscoverRejectsDuplicateVersions(t *testing.T) {
	source := fstest.MapFS{
		"000001_create_users.up.sql": &fstest.MapFile{
			Data: []byte("SELECT 1;"),
		},
		"000001_add_users.up.sql": &fstest.MapFile{
			Data: []byte("SELECT 2;"),
		},
	}

	_, err := Discover(source)
	if err == nil {
		t.Fatal("expected duplicate version error")
	}

	if !strings.Contains(err.Error(), "duplicate migration version") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDiscoverRejectsEmptyMigrationContent(t *testing.T) {
	tests := []struct {
		name    string
		content []byte
	}{
		{
			name:    "empty file",
			content: []byte{},
		},
		{
			name:    "whitespace only",
			content: []byte(" \n\t\r\n "),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			source := fstest.MapFS{
				"000001_create_users.up.sql": &fstest.MapFile{
					Data: test.content,
				},
			}

			_, err := Discover(source)
			if err == nil {
				t.Fatal("expected empty migration error")
			}
		})
	}
}

func TestDiscoverWrapsFilesystemErrors(t *testing.T) {
	source := failingReadDirFS{}

	_, err := Discover(source)
	if err == nil {
		t.Fatal("expected filesystem read error")
	}

	if !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("error = %v, want wrapped permission error", err)
	}
}

type failingReadDirFS struct{}

func (failingReadDirFS) Open(string) (fs.File, error) {
	return nil, fs.ErrPermission
}

func (failingReadDirFS) ReadDir(string) ([]fs.DirEntry, error) {
	return nil, fs.ErrPermission
}
