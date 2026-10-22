package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

var (
	// ErrSchemaTooNew means the database was migrated by a newer binary.
	ErrSchemaTooNew = errors.New("store: database schema is newer than this binary")
	// ErrMigrationChanged means an applied migration file was edited afterwards.
	ErrMigrationChanged = errors.New("store: applied migration has changed")
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// The runner needs the table before it can read the version, so it creates
// it itself; 0001_schema_meta.sql carries the same statement as record.
const createSchemaMigrations = `CREATE TABLE IF NOT EXISTS schema_migrations (
	version    INTEGER PRIMARY KEY,
	name       TEXT NOT NULL,
	checksum   TEXT NOT NULL,
	applied_at TEXT NOT NULL
) STRICT`

var migrationName = regexp.MustCompile(`^([0-9]{4})_([a-z0-9_]+)\.sql$`)

type migration struct {
	version  int
	name     string
	sql      string
	checksum string
}

// migrate applies all migrations from fsys that the database does not have
// yet, each in its own transaction. It is safe to run concurrently from
// several processes on the same file.
func migrate(ctx context.Context, db *sql.DB, fsys fs.FS) error {
	migs, err := loadMigrations(fsys)
	if err != nil {
		return err
	}
	if _, err := db.ExecContext(ctx, createSchemaMigrations); err != nil {
		return fmt.Errorf("store: create schema_migrations: %w", err)
	}
	if err := checkApplied(ctx, db, migs); err != nil {
		return err
	}
	for _, m := range migs {
		applied := false
		err := inTx(ctx, db, func(tx *sql.Tx) error {
			// Re-read under the write lock: another process may have
			// applied this version since checkApplied.
			var sum string
			err := tx.QueryRowContext(ctx, `SELECT checksum FROM schema_migrations WHERE version = ?`, m.version).Scan(&sum)
			switch {
			case err == nil:
				if sum != m.checksum {
					return fmt.Errorf("%w: %04d_%s", ErrMigrationChanged, m.version, m.name)
				}
				return nil
			case !errors.Is(err, sql.ErrNoRows):
				return err
			}
			if _, err := tx.ExecContext(ctx, m.sql); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO schema_migrations (version, name, checksum, applied_at) VALUES (?, ?, ?, ?)`,
				m.version, m.name, m.checksum, time.Now().UTC().Format(time.RFC3339)); err != nil {
				return err
			}
			applied = true
			return nil
		})
		if err != nil {
			return fmt.Errorf("store: migration %04d_%s: %w", m.version, m.name, err)
		}
		if applied {
			slog.InfoContext(ctx, "store migration applied", "version", m.version, "name", m.name)
		}
	}
	return nil
}

// loadMigrations reads NNNN_name.sql files from the root of fsys and checks
// that versions run 1..n without gaps or duplicates.
func loadMigrations(fsys fs.FS) ([]migration, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("store: read migrations: %w", err)
	}
	var migs []migration
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		parts := migrationName.FindStringSubmatch(e.Name())
		if parts == nil {
			return nil, fmt.Errorf("store: migration file %q does not match NNNN_name.sql", e.Name())
		}
		version, _ := strconv.Atoi(parts[1])
		content, err := fs.ReadFile(fsys, e.Name())
		if err != nil {
			return nil, fmt.Errorf("store: read migration %s: %w", e.Name(), err)
		}
		sum := sha256.Sum256(content)
		migs = append(migs, migration{
			version:  version,
			name:     parts[2],
			sql:      string(content),
			checksum: hex.EncodeToString(sum[:]),
		})
	}
	slices.SortFunc(migs, func(a, b migration) int { return a.version - b.version })
	for i, m := range migs {
		if i > 0 && m.version == migs[i-1].version {
			return nil, fmt.Errorf("store: duplicate migration version %04d", m.version)
		}
		if m.version != i+1 {
			return nil, fmt.Errorf("store: migration versions must start at 0001 without gaps, found %04d at position %d", m.version, i+1)
		}
	}
	return migs, nil
}

// checkApplied refuses databases from a newer binary and migrations that
// were edited after they were applied.
func checkApplied(ctx context.Context, db *sql.DB, migs []migration) error {
	rows, err := db.QueryContext(ctx, `SELECT version, checksum FROM schema_migrations ORDER BY version`)
	if err != nil {
		return fmt.Errorf("store: read schema_migrations: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var version int
		var sum string
		if err := rows.Scan(&version, &sum); err != nil {
			return fmt.Errorf("store: read schema_migrations: %w", err)
		}
		if version < 1 {
			return fmt.Errorf("store: schema_migrations holds invalid version %d", version)
		}
		if version > len(migs) {
			return fmt.Errorf("%w: database has version %d, binary knows up to %d", ErrSchemaTooNew, version, len(migs))
		}
		if m := migs[version-1]; m.checksum != sum {
			return fmt.Errorf("%w: %04d_%s", ErrMigrationChanged, m.version, m.name)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: read schema_migrations: %w", err)
	}
	return nil
}

func schemaVersion(ctx context.Context, db *sql.DB) (int, error) {
	var v int
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&v); err != nil {
		return 0, fmt.Errorf("store: schema version: %w", err)
	}
	return v, nil
}
