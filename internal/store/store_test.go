package store_test

import (
	"io/fs"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/store"
	"github.com/belak/magpie/internal/store/db"
	"github.com/belak/magpie/internal/store/migrations"
	"github.com/belak/magpie/internal/store/storetest"
)

func TestOpenMigrates(t *testing.T) {
	database := storetest.Open(t)
	q := db.New(database)
	h, err := q.CreateHousehold(t.Context(), "Kaleb & Sereina")
	assert.NoError(t, err)
	assert.Equal(t, "Kaleb & Sereina", h.Name)
}

func TestForeignKeysEnforced(t *testing.T) {
	database := storetest.Open(t)
	_, err := db.New(database).CreateCopy(t.Context(), db.CreateCopyParams{
		ItemID: 999, HouseholdID: 999, Details: "{}",
	})
	assert.Error(t, err)
}

func TestMigrationSplitsTVWants(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "magpie.db")

	// Build the database as it was before 0003.
	before := fstest.MapFS{}
	for _, name := range []string{"0001_init.sql", "0002_sort_nocase.sql"} {
		data, err := fs.ReadFile(migrations.FS, name)
		assert.NoError(t, err)
		before[name] = &fstest.MapFile{Data: data}
	}
	old, err := store.OpenFS(ctx, path, before)
	assert.NoError(t, err)
	for _, stmt := range []string{
		`INSERT INTO households (id, name) VALUES (1, 'A')`,
		`INSERT INTO items (id, kind, title, sort_title, details) VALUES (1, 'tv', 'Downton', 'Downton', '{"seasons":[1,2,3,4,5]}')`,
		`INSERT INTO items (id, kind, title, sort_title, details) VALUES (2, 'tv', 'House', 'House', '{"seasons":[]}')`,
		`INSERT INTO items (id, kind, title, sort_title) VALUES (3, 'movie', 'Rocky IV', 'Rocky IV')`,
		`INSERT INTO wants (item_id, household_id, note, details) VALUES (1, 1, 'Blu-ray', '{"seasons":[4,5]}')`,
		`INSERT INTO wants (item_id, household_id, note, details) VALUES (2, 1, '', '{"seasons":[]}')`,
		`INSERT INTO wants (item_id, household_id, note, details) VALUES (3, 1, 'Blu-ray', '{}')`,
	} {
		_, err := old.ExecContext(ctx, stmt)
		assert.NoError(t, err, stmt)
	}
	assert.NoError(t, old.Close())

	database, err := store.Open(ctx, path)
	assert.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })

	q := db.New(database)
	wants, err := q.ListWantsForItems(ctx, []int64{1, 2, 3})
	assert.NoError(t, err)
	type row struct {
		item                  int64
		format, note, details string
	}
	var got []row
	for _, w := range wants {
		got = append(got, row{w.ItemID, w.Format, w.Note, w.Details})
	}
	assert.Equal(t, []row{
		{1, "", "Blu-ray", `{"season":4}`},
		{1, "", "Blu-ray", `{"season":5}`},
		{2, "", "", `{}`},
		{3, "", "Blu-ray", `{}`},
	}, got)

	_, err = q.CreateWant(ctx, db.CreateWantParams{ItemID: 3, HouseholdID: 1, Details: "{}"})
	assert.NoError(t, err)
}
