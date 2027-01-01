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
	c, err := q.CreateCollection(t.Context(), db.CreateCollectionParams{Name: "Movies", Kind: "movie"})
	assert.NoError(t, err)
	assert.Equal(t, "Movies", c.Name)
}

func TestForeignKeysEnforced(t *testing.T) {
	database := storetest.Open(t)
	_, err := db.New(database).CreateCopy(t.Context(), db.CreateCopyParams{
		ItemID: 999, Details: "{}",
	})
	assert.Error(t, err)
}

// openBefore opens the database at path with only the migrations named
// before version, creating it if it's missing.
func openBefore(t *testing.T, path, version string) *sql.DB {
	t.Helper()
	before := fstest.MapFS{}
	names, err := fs.Glob(migrations.FS, "*.sql")
	assert.NoError(t, err)
	for _, name := range names {
		if name >= version {
			continue
		}
		data, err := fs.ReadFile(migrations.FS, name)
		assert.NoError(t, err)
		before[name] = &fstest.MapFile{Data: data}
	}
	database, err := store.OpenFS(t.Context(), path, before)
	assert.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	return database
}

func execAll(t *testing.T, database *sql.DB, stmts ...string) {
	t.Helper()
	for _, stmt := range stmts {
		_, err := database.ExecContext(t.Context(), stmt)
		assert.NoError(t, err, stmt)
	}
}

// list runs a query with one column and returns its rows.
func list(t *testing.T, database *sql.DB, query string) []string {
	t.Helper()
	rows, err := database.QueryContext(t.Context(), query)
	assert.NoError(t, err, query)
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var row string
		assert.NoError(t, rows.Scan(&row))
		out = append(out, row)
	}
	assert.NoError(t, rows.Err())
	return out
}

func TestMigrationSplitsTVWants(t *testing.T) {
	path := filepath.Join(t.TempDir(), "magpie.db")
	old := openBefore(t, path, "0003")
	execAll(t, old,
		`INSERT INTO households (id, name) VALUES (1, 'A')`,
		`INSERT INTO items (id, kind, title, sort_title, details) VALUES (1, 'tv', 'Downton', 'Downton', '{"seasons":[1,2,3,4,5]}')`,
		`INSERT INTO items (id, kind, title, sort_title, details) VALUES (2, 'tv', 'House', 'House', '{"seasons":[]}')`,
		`INSERT INTO items (id, kind, title, sort_title) VALUES (3, 'movie', 'Rocky IV', 'Rocky IV')`,
		`INSERT INTO wants (item_id, household_id, note, details) VALUES (1, 1, 'Blu-ray', '{"seasons":[4,5]}')`,
		`INSERT INTO wants (item_id, household_id, note, details) VALUES (2, 1, '', '{"seasons":[]}')`,
		`INSERT INTO wants (item_id, household_id, note, details) VALUES (3, 1, 'Blu-ray', '{}')`,
	)
	assert.NoError(t, old.Close())

	database := openBefore(t, path, "0011")
	assert.Equal(t, []string{
		`1||Blu-ray|{"season":4}`,
		`1||Blu-ray|{"season":5}`,
		"2|||{}",
		"3||Blu-ray|{}",
	}, list(t, database, `SELECT item_id || '|' || format || '|' || note || '|' || details FROM wants ORDER BY id`))
	execAll(t, database, `INSERT INTO wants (item_id, household_id) VALUES (3, 1)`)
}

func TestMigrationMovesOtherFormatsToNotes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "magpie.db")
	old := openBefore(t, path, "0010")
	execAll(t, old,
		`INSERT INTO households (id, name) VALUES (1, 'A')`,
		`INSERT INTO items (id, kind, title, sort_title) VALUES (1, 'other', 'Box', 'Box'), (2, 'movie', 'Alien', 'Alien')`,
		`INSERT INTO copies (item_id, household_id, format, notes, details) VALUES
			(1, 1, 'DVD', '', '{"ripped":true}'), (1, 1, 'VHS', 'Worn', '{"ripped":false}'),
			(1, 1, 'Other', 'Big', '{}'), (1, 1, NULL, '', '{"ripped":false}'),
			(2, 1, 'DVD', '', '{"ripped":true}')`,
		`INSERT INTO wants (item_id, household_id, format, note) VALUES
			(1, 1, 'DVD', 'Boxed'), (1, 1, '', ''), (2, 1, '4K', '')`,
	)
	assert.NoError(t, old.Close())

	database := openBefore(t, path, "0011")
	assert.Equal(t, []string{"-|DVD|{}", "-|VHS, Worn|{}", "-|Big|{}", "-||{}", `DVD||{"ripped":true}`},
		list(t, database, `SELECT coalesce(format, '-') || '|' || notes || '|' || details FROM copies ORDER BY id`))
	assert.Equal(t, []string{"|DVD, Boxed", "|", "4K|"}, list(t, database, `SELECT format || '|' || note FROM wants ORDER BY id`))
}

const (
	copiesQuery = `SELECT id || '|' || item_id || '|' || coalesce(format, '-') || '|' || notes || '|' || details
		|| '|' || created_at || '|' || updated_at FROM copies ORDER BY id`
	wantsQuery = `SELECT id || '|' || item_id || '|' || format || '|' || note || '|' || details
		|| '|' || created_at FROM wants ORDER BY id`
)

func TestMigrationCollections(t *testing.T) {
	path := filepath.Join(t.TempDir(), "magpie.db")
	old := openBefore(t, path, "0011")
	execAll(t, old,
		`INSERT INTO households (id, name) VALUES (1, 'Home'), (2, 'Empty')`,
		`INSERT INTO users (id, subject, household_id) VALUES (1, 'a', 1), (2, 'b', 1), (3, 'c', 2)`,
		`INSERT INTO items (id, kind, title, sort_title) VALUES
			(10, 'movie', 'Alien', 'Alien'), (20, 'tv', 'Columbo', 'Columbo'),
			(30, 'music', 'Romanza', 'Romanza'), (40, 'movie', 'Dune', 'Dune')`,
		`INSERT INTO copies (id, item_id, household_id, format, notes, details, created_at, updated_at) VALUES
			(5, 10, 1, 'DVD', 'Worn', '{"ripped":true}', '2020-01-02 03:04:05', '2021-01-02 03:04:05'),
			(7, 20, 1, NULL, 'Boxed', '{"season":2}', '2020-02-02 03:04:05', '2021-02-02 03:04:05')`,
		`INSERT INTO wants (id, item_id, household_id, format, note, details, created_at) VALUES
			(6, 20, 1, 'Blu-ray', 'Steelbook', '{"season":3}', '2020-03-02 03:04:05'),
			(8, 30, 1, 'CD', 'Signed', '{}', '2020-04-02 03:04:05')`,
		`INSERT INTO item_external_ids (item_id, provider, external_id) VALUES (10, 'tmdb', 'movie/1')`,
		`INSERT INTO dismissed_upgrades (household_id, item_id, season) VALUES (1, 20, 2)`,
		`INSERT INTO items_fts (rowid, text, exact) VALUES (10, 'alien', 'alien')`,
	)
	copiesBefore := list(t, old, copiesQuery)
	wantsBefore := list(t, old, wantsQuery)
	assert.Equal(t, 2, len(copiesBefore))
	assert.Equal(t, 2, len(wantsBefore))
	assert.NoError(t, old.Close())

	database, err := store.Open(t.Context(), path)
	assert.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	assert.Equal(t, []string{"Movies|movie", "Music|music", "TV|tv"},
		list(t, database, `SELECT name || '|' || kind FROM collections ORDER BY name`))
	assert.Equal(t, []string{"10|Movies", "20|TV", "30|Music", "40|Movies"},
		list(t, database, `SELECT i.id || '|' || c.name FROM items i JOIN collections c ON c.id = i.collection_id ORDER BY i.id`))
	assert.Equal(t, []string{"1|3", "2|3"},
		list(t, database, `SELECT user_id || '|' || count(*) FROM collection_members GROUP BY user_id ORDER BY user_id`))
	assert.Equal(t, []string{"3"}, list(t, database, `SELECT count(*) FROM users`))
	assert.Equal(t, copiesBefore, list(t, database, copiesQuery))
	assert.Equal(t, wantsBefore, list(t, database, wantsQuery))
	assert.Equal(t, []string{"10|Movies|tmdb|movie/1"}, list(t, database,
		`SELECT e.item_id || '|' || c.name || '|' || e.provider || '|' || e.external_id
		FROM item_external_ids e JOIN collections c ON c.id = e.collection_id`))
	assert.Equal(t, []string{"20|2"}, list(t, database, `SELECT item_id || '|' || season FROM dismissed_upgrades`))
	assert.Equal(t, []string{"10"}, list(t, database, `SELECT rowid FROM items_fts`))
	assert.Equal(t, []string{}, list(t, database, `SELECT "table" FROM pragma_foreign_key_check`))
}

func TestMigrationCollectionsRefusesTwoHouseholds(t *testing.T) {
	for name, stmt := range map[string]string{
		"copy":              `INSERT INTO copies (item_id, household_id) VALUES (1, 2)`,
		"wish":              `INSERT INTO wants (item_id, household_id) VALUES (1, 2)`,
		"dismissed upgrade": `INSERT INTO dismissed_upgrades (household_id, item_id, season) VALUES (2, 1, 0)`,
	} {
		t.Run(name, func(t *testing.T) {
			const query = `SELECT id || '|' || household_id FROM copies ORDER BY id`
			path := filepath.Join(t.TempDir(), "magpie.db")
			old := openBefore(t, path, "0011")
			execAll(t, old,
				`INSERT INTO households (id, name) VALUES (1, 'A'), (2, 'B')`,
				`INSERT INTO items (id, kind, title, sort_title) VALUES (1, 'movie', 'Alien', 'Alien')`,
				`INSERT INTO copies (item_id, household_id) VALUES (1, 1)`,
				stmt,
			)
			before := list(t, old, query)
			assert.NoError(t, old.Close())

			_, err := store.Open(t.Context(), path)
			assert.Error(t, err)
			assert.Contains(t, err.Error(), "more_than_one_household_has_items")

			reopened := openBefore(t, path, "0011")
			assert.Equal(t, before, list(t, reopened, query))
			assert.Equal(t, []string{"0"}, list(t, reopened, `SELECT count(*) FROM sqlite_master WHERE name = 'collections'`))
		})
	}
}

func TestMigrationReusableCollectionNames(t *testing.T) {
	path := filepath.Join(t.TempDir(), "magpie.db")
	old := openBefore(t, path, "0012")
	execAll(t, old,
		`INSERT INTO users (id, subject) VALUES (1, 'a'), (2, 'b')`,
		`INSERT INTO collections (id, name, kind, created_at) VALUES
			(1, 'Movies', 'movie', '2020-01-02 03:04:05'), (2, 'TV', 'tv', '2020-02-02 03:04:05'), (9, 'Gone', 'tv', '2020-02-02 03:04:05')`,
		`DELETE FROM collections WHERE id = 9`,
		`INSERT INTO collection_members (collection_id, user_id) VALUES (1, 1), (1, 2), (2, 2)`,
		`INSERT INTO items (id, collection_id, kind, title, sort_title) VALUES (10, 1, 'movie', 'Alien', 'Alien'), (20, 2, 'tv', 'Columbo', 'Columbo')`,
		`INSERT INTO copies (id, item_id, format) VALUES (5, 10, 'DVD')`,
		`INSERT INTO wants (id, item_id, format) VALUES (6, 20, 'DVD')`,
		`INSERT INTO item_external_ids (item_id, collection_id, provider, external_id) VALUES (10, 1, 'tmdb', 'movie/1')`,
		`INSERT INTO dismissed_upgrades (item_id, season) VALUES (20, 2)`,
	)
	queries := []string{
		copiesQuery, wantsQuery,
		`SELECT id || '|' || name || '|' || kind || '|' || created_at FROM collections ORDER BY id`,
		`SELECT collection_id || '|' || user_id FROM collection_members ORDER BY 1`,
		`SELECT id || '|' || collection_id || '|' || title FROM items ORDER BY id`,
		`SELECT item_id || '|' || collection_id || '|' || external_id FROM item_external_ids`,
		`SELECT item_id || '|' || season FROM dismissed_upgrades`,
	}
	before := map[string][]string{}
	for _, query := range queries {
		before[query] = list(t, old, query)
		assert.NotEqual(t, 0, len(before[query]), query)
	}
	assert.NoError(t, old.Close())

	database, err := store.Open(t.Context(), path)
	assert.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	// Everyone who was a member can still make changes.
	assert.Equal(t, []string{"editor"}, list(t, database, `SELECT DISTINCT role FROM collection_members`))
	for _, query := range queries {
		assert.Equal(t, before[query], list(t, database, query), query)
	}
	assert.Equal(t, []string{}, list(t, database, `SELECT "table" FROM pragma_foreign_key_check`))
	assert.Equal(t, []string{}, list(t, database, `SELECT name FROM sqlite_master WHERE name LIKE '%\_old' ESCAPE '\'`))

	// Names can repeat, and a deleted collection's ID still isn't used again.
	again, err := db.New(database).CreateCollection(t.Context(), db.CreateCollectionParams{Name: "Movies", Kind: "movie"})
	assert.NoError(t, err)
	assert.Equal(t, 10, again.ID)

	// The foreign keys still hold.
	_, err = database.ExecContext(t.Context(), `DELETE FROM collections WHERE id = 1`)
	assert.Error(t, err)
	_, err = database.ExecContext(t.Context(), `INSERT INTO items (collection_id, kind, title, sort_title) VALUES (1, 'tv', 'Monk', 'Monk')`)
	assert.Error(t, err)
}

func TestCollectionSchema(t *testing.T) {
	ctx := t.Context()
	database := storetest.Open(t)
	q := db.New(database)
	movies := addCollection(t, database, "Movies", "movie")
	veggie := addCollection(t, database, "VeggieTales", "movie")

	_, err := q.CreateItem(ctx, db.CreateItemParams{
		CollectionID: movies.ID, Kind: "tv", Title: "Columbo", SortTitle: "Columbo", Details: "{}",
	})
	assert.Error(t, err)

	first := addItem(t, database, movies, "Jonah", "Jonah")
	second := addItem(t, database, veggie, "Jonah", "Jonah")
	const insert = `INSERT INTO item_external_ids (item_id, collection_id, provider, external_id) VALUES (?, ?, 'tmdb', ?)`
	_, err = database.ExecContext(ctx, insert, first, movies.ID, "movie/1")
	assert.NoError(t, err)
	_, err = database.ExecContext(ctx, insert, second, veggie.ID, "movie/1")
	assert.NoError(t, err)
	other := addItem(t, database, movies, "Jonah again", "Jonah again")
	_, err = database.ExecContext(ctx, insert, other, movies.ID, "movie/1")
	assert.Error(t, err)

	_, err = database.ExecContext(ctx, insert, other, movies.ID, "movie/2")
	assert.NoError(t, err)
	n, err := q.MoveItem(ctx, db.MoveItemParams{CollectionID: veggie.ID, ID: other})
	assert.NoError(t, err)
	assert.Equal(t, int64(1), n)
	moved, err := q.ItemByExternalID(ctx, db.ItemByExternalIDParams{
		CollectionID: veggie.ID, Provider: "tmdb", ExternalID: "movie/2",
	})
	assert.NoError(t, err)
	assert.Equal(t, other, moved.ID)
}
