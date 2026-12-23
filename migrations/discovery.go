package migrations

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var migrationFilenamePattern = regexp.MustCompile(
	`^([0-9]{6})_([a-z][a-z0-9]*(?:_[a-z0-9]+)*)\.up\.sql$`,
)

// Migration describes one validated, embedded SQL migration.
type Migration struct {
	Version  uint64
	Name     string
	Filename string
	SQL      string
	Checksum string
}

// Discover reads and validates SQL migrations from a filesystem.
//
// Migration files must use the naming convention:
//
//	NNNNNN_description.up.sql
//
// The returned migrations are sorted by ascending version.
// Checksums are SHA-256 hashes of the exact file contents.
func Discover(source fs.FS) ([]Migration, error) {
	if source == nil {
		return nil, errors.New("migration filesystem is required")
	}

	entries, err := fs.ReadDir(source, ".")
	if err != nil {
		return nil, fmt.Errorf("read migration directory: %w", err)
	}

	migrations := make([]Migration, 0, len(entries))
	versions := make(map[uint64]string, len(entries))

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		filename := entry.Name()

		// Documentation and other non-SQL files are not migrations.
		if !strings.HasSuffix(filename, ".sql") {
			continue
		}

		matches := migrationFilenamePattern.FindStringSubmatch(filename)
		if matches == nil {
			return nil, fmt.Errorf(
				"invalid migration filename %q: expected NNNNNN_description.up.sql",
				filename,
			)
		}

		version, err := strconv.ParseUint(matches[1], 10, 64)
		if err != nil {
			return nil, fmt.Errorf(
				"invalid migration version in %q: %w",
				filename,
				err,
			)
		}

		if version == 0 {
			return nil, fmt.Errorf(
				"migration version must be positive: %q",
				filename,
			)
		}

		if previous, exists := versions[version]; exists {
			return nil, fmt.Errorf(
				"duplicate migration version %06d: %q and %q",
				version,
				previous,
				filename,
			)
		}

		info, err := entry.Info()
		if err != nil {
			return nil, fmt.Errorf(
				"inspect migration file %q: %w",
				filename,
				err,
			)
		}

		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf(
				"migration must be a regular file: %q",
				filename,
			)
		}

		content, err := fs.ReadFile(source, filename)
		if err != nil {
			return nil, fmt.Errorf(
				"read migration file %q: %w",
				filename,
				err,
			)
		}

		if len(strings.TrimSpace(string(content))) == 0 {
			return nil, fmt.Errorf(
				"migration file is empty: %q",
				filename,
			)
		}

		hash := sha256.Sum256(content)

		migrations = append(migrations, Migration{
			Version:  version,
			Name:     matches[2],
			Filename: filename,
			SQL:      string(content),
			Checksum: hex.EncodeToString(hash[:]),
		})

		versions[version] = filename
	}

	sort.Slice(migrations, func(i, j int) bool {
		return migrations[i].Version < migrations[j].Version
	})

	return migrations, nil
}
