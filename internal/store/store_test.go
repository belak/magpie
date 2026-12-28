package store_test

import (
	"database/sql"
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

func TestCollectionMutationsRequireMatchingHousehold(t *testing.T) {
	ctx := t.Context()
	q := db.New(storetest.Open(t))
	owner, err := q.CreateHousehold(ctx, "Owner")
	assert.NoError(t, err)
	other, err := q.CreateHousehold(ctx, "Other")
	assert.NoError(t, err)
	item, err := q.CreateItem(ctx, db.CreateItemParams{
		Kind: "movie", Title: "The Firm", SortTitle: "Firm", Details: "{}",
	})
	assert.NoError(t, err)
	copy, err := q.CreateCopy(ctx, db.CreateCopyParams{
		ItemID: item.ID, HouseholdID: owner.ID, Details: "{}",
	})
	assert.NoError(t, err)
	want, err := q.CreateWant(ctx, db.CreateWantParams{
		ItemID: item.ID, HouseholdID: owner.ID, Details: "{}",
	})
	assert.NoError(t, err)

	_, err = q.UpdateCopy(ctx, db.UpdateCopyParams{
		ID: copy.ID, HouseholdID: other.ID, Notes: "Changed", Details: "{}",
	})
	assert.IsError(t, err, sql.ErrNoRows)
	n, err := q.DeleteCopy(ctx, db.DeleteCopyParams{ID: copy.ID, HouseholdID: other.ID})
	assert.NoError(t, err)
	assert.Equal(t, int64(0), n)
	savedCopy, err := q.GetCopy(ctx, copy.ID)
	assert.NoError(t, err)
	assert.Equal(t, copy, savedCopy)

	_, err = q.UpdateWant(ctx, db.UpdateWantParams{
		ID: want.ID, HouseholdID: other.ID, Note: "Changed", Details: "{}",
	})
	assert.IsError(t, err, sql.ErrNoRows)
	n, err = q.DeleteWant(ctx, db.DeleteWantParams{ID: want.ID, HouseholdID: other.ID})
	assert.NoError(t, err)
	assert.Equal(t, int64(0), n)
	savedWant, err := q.GetWant(ctx, want.ID)
	assert.NoError(t, err)
	assert.Equal(t, want, savedWant)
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

func TestMigrationMovesOtherFormatsToNotes(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "magpie.db")

	// Build the database as it was before 0010.
	before := fstest.MapFS{}
	names, err := fs.Glob(migrations.FS, "*.sql")
	assert.NoError(t, err)
	for _, name := range names {
		if name >= "0010" {
			continue
		}
		data, err := fs.ReadFile(migrations.FS, name)
		assert.NoError(t, err)
		before[name] = &fstest.MapFile{Data: data}
	}
	old, err := store.OpenFS(ctx, path, before)
	assert.NoError(t, err)
	for _, stmt := range []string{
		`INSERT INTO households (id, name) VALUES (1, 'A')`,
		`INSERT INTO items (id, kind, title, sort_title) VALUES (1, 'other', 'Box', 'Box'), (2, 'movie', 'Alien', 'Alien')`,
		`INSERT INTO copies (item_id, household_id, format, notes, details) VALUES
			(1, 1, 'DVD', '', '{"ripped":true}'), (1, 1, 'VHS', 'Worn', '{"ripped":false}'),
			(1, 1, 'Other', 'Big', '{}'), (1, 1, NULL, '', '{"ripped":false}'),
			(2, 1, 'DVD', '', '{"ripped":true}')`,
		`INSERT INTO wants (item_id, household_id, format, note) VALUES
			(1, 1, 'DVD', 'Boxed'), (1, 1, '', ''), (2, 1, '4K', '')`,
	} {
		_, err := old.ExecContext(ctx, stmt)
		assert.NoError(t, err, stmt)
	}
	assert.NoError(t, old.Close())

	database, err := store.Open(ctx, path)
	assert.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	list := func(query string) []string {
		rows, err := database.QueryContext(ctx, query)
		assert.NoError(t, err)
		defer rows.Close()
		var out []string
		for rows.Next() {
			var row string
			assert.NoError(t, rows.Scan(&row))
			out = append(out, row)
		}
		assert.NoError(t, rows.Err())
		return out
	}
	assert.Equal(t, []string{"-|DVD|{}", "-|VHS, Worn|{}", "-|Big|{}", "-||{}", `DVD||{"ripped":true}`},
		list(`SELECT coalesce(format, '-') || '|' || notes || '|' || details FROM copies ORDER BY id`))
	assert.Equal(t, []string{"|DVD, Boxed", "|", "4K|"}, list(`SELECT format || '|' || note FROM wants ORDER BY id`))
}
