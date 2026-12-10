// Package store opens the magpie SQLite database and holds the SQL that
// sqlc can't generate.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/belak/x/migrate"
	"github.com/ncruces/go-sqlite3"
	"github.com/ncruces/go-sqlite3/driver"
	"github.com/ncruces/go-sqlite3/ext/fts5"

	"github.com/belak/magpie/internal/store/migrations"
)

// Open opens the database at path and applies any pending migrations.
func Open(ctx context.Context, path string) (*sql.DB, error) {
	database, err := driver.Open("file:"+path, func(c *sqlite3.Conn) error {
		if err := fts5.Register(c); err != nil {
			return fmt.Errorf("register fts5: %w", err)
		}
		for _, pragma := range []string{
			"PRAGMA journal_mode=WAL;",
			"PRAGMA synchronous=NORMAL;",
			"PRAGMA foreign_keys=ON;",
			"PRAGMA busy_timeout=5000;",
		} {
			if err := c.Exec(pragma); err != nil {
				return fmt.Errorf("set pragma: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	m := migrate.New(
		migrate.NewDriver(database, migrate.SQLiteDialect{}),
		migrate.WithLayers(migrate.Layer{Name: "magpie", FS: migrations.FS}),
	)
	if _, err := m.Migrate(ctx); err != nil {
		_ = database.Close()
		return nil, fmt.Errorf("migrate database: %w", err)
	}

	return database, nil
}

// OpenTest opens a migrated database in a temporary directory that is
// removed when the test ends.
func OpenTest(t testing.TB) *sql.DB {
	t.Helper()
	database, err := Open(t.Context(), filepath.Join(t.TempDir(), "magpie.db"))
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return database
}

// IsUniqueViolation reports whether err came from a UNIQUE constraint.
func IsUniqueViolation(err error) bool {
	return errors.Is(err, sqlite3.CONSTRAINT_UNIQUE)
}
