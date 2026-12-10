// Package storetest opens throwaway databases for tests.
package storetest

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/belak/magpie/internal/store"
)

// Open opens a migrated database in a temporary directory that is removed
// when the test ends.
func Open(t testing.TB) *sql.DB {
	t.Helper()
	database, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "magpie.db"))
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return database
}
