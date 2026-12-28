// Package store opens the magpie SQLite database and holds the SQL that
// sqlc can't generate.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"

	"github.com/belak/x/migrate"
	"github.com/ncruces/go-sqlite3"
	"github.com/ncruces/go-sqlite3/driver"
	"github.com/ncruces/go-sqlite3/ext/fts5"

	"github.com/belak/magpie/internal/natsort"
	"github.com/belak/magpie/internal/store/migrations"
)

// Open opens the database at path and applies any pending migrations.
func Open(ctx context.Context, path string) (*sql.DB, error) {
	return OpenFS(ctx, path, migrations.FS)
}

// OpenExisting is Open, but fails when there's no database at path instead
// of creating one.
func OpenExisting(ctx context.Context, path string) (*sql.DB, error) {
	return open(ctx, path, "rw", migrations.FS)
}

// OpenFS is Open with the migrations taken from fsys, so tests can stop
// at an earlier schema.
func OpenFS(ctx context.Context, path string, fsys fs.FS) (*sql.DB, error) {
	return open(ctx, path, "rwc", fsys)
}

// open takes SQLite's URI mode: "rw" needs an existing file, and "rwc"
// creates a missing one.
func open(ctx context.Context, path, mode string, fsys fs.FS) (*sql.DB, error) {
	// Immediate transactions take the write lock up front, so a
	// read-then-write transaction waits on busy_timeout instead of failing.
	database, err := driver.Open("file:"+path+"?mode="+mode+"&_txlock=immediate", func(c *sqlite3.Conn) error {
		if err := fts5.Register(c); err != nil {
			return fmt.Errorf("register fts5: %w", err)
		}
		// Only for ORDER BY: an index using it would break the sqlite3 CLI.
		err := c.CreateCollation("NATURAL_TITLE", func(a, b []byte) int {
			return natsort.Compare(string(a), string(b))
		})
		if err != nil {
			return fmt.Errorf("create collation: %w", err)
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
		migrate.WithLayers(migrate.Layer{Name: "magpie", FS: fsys}),
	)
	if _, err := m.Migrate(ctx); err != nil {
		_ = database.Close()
		return nil, fmt.Errorf("migrate database: %w", err)
	}

	return database, nil
}

// IsUniqueViolation reports whether err came from a UNIQUE constraint.
func IsUniqueViolation(err error) bool {
	return errors.Is(err, sqlite3.CONSTRAINT_UNIQUE)
}
