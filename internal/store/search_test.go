package store_test

import (
	"database/sql"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/store"
	"github.com/belak/magpie/internal/store/db"
	"github.com/belak/magpie/internal/store/storetest"
)

func TestMatchExpr(t *testing.T) {
	cases := map[string]string{
		"":                  "",
		"   ":               "",
		"skyfall":           `"skyfall"*`,
		"harry pot":         `"harry"* AND "pot"*`,
		"007: Skyfall":      `"007"* AND "skyfall"*`,
		`say "hi"`:          `"say"* AND "hi"*`,
		"Christie's":        `"christie"* AND "s"*`,
		"rock AND roll NOT": `"rock"* AND "and"* AND "roll"* AND "not"*`,
		"*(-)":              "",
	}
	for in, want := range cases {
		assert.Equal(t, want, store.MatchExpr(in), in)
	}
}

func addItem(t *testing.T, database *sql.DB, kind, title, sortTitle string) int64 {
	t.Helper()
	item, err := db.New(database).CreateItem(t.Context(), db.CreateItemParams{
		Kind: kind, Title: title, SortTitle: sortTitle, Details: "{}",
	})
	assert.NoError(t, err)
	assert.NoError(t, store.IndexItem(t.Context(), database, item.ID, title))
	return item.ID
}

func TestSearchPunctuation(t *testing.T) {
	database := storetest.Open(t)
	addItem(t, database, "movie", "007: Skyfall", "007: Skyfall")
	for _, q := range []string{`"`, `*`, `(`, `AND`, `-`, `007:`, `'`} {
		_, err := store.SearchItemIDs(t.Context(), database,
			store.SearchFilter{Text: q, Limit: 10})
		assert.NoError(t, err, q)
	}
	ids, err := store.SearchItemIDs(t.Context(), database,
		store.SearchFilter{Text: "007:", Limit: 10})
	assert.NoError(t, err)
	assert.Equal(t, 1, len(ids))
}

func TestSearchFilters(t *testing.T) {
	database := storetest.Open(t)
	q := db.New(database)
	a, err := q.CreateHousehold(t.Context(), "A")
	assert.NoError(t, err)
	b, err := q.CreateHousehold(t.Context(), "B")
	assert.NoError(t, err)

	rocky := addItem(t, database, "movie", "Rocky IV", "Rocky IV")
	album := addItem(t, database, "music", "Romanza", "Romanza")
	firm := addItem(t, database, "movie", "The Firm", "Firm")

	_, err = q.CreateCopy(t.Context(), db.CreateCopyParams{ItemID: rocky, HouseholdID: a.ID, Details: "{}"})
	assert.NoError(t, err)
	_, err = q.CreateCopy(t.Context(), db.CreateCopyParams{ItemID: album, HouseholdID: b.ID, Details: "{}"})
	assert.NoError(t, err)

	ids, err := store.SearchItemIDs(t.Context(), database, store.SearchFilter{Kind: "movie", Limit: 10})
	assert.NoError(t, err)
	assert.Equal(t, []int64{firm, rocky}, ids)

	ids, err = store.SearchItemIDs(t.Context(), database, store.SearchFilter{HouseholdID: a.ID, Limit: 10})
	assert.NoError(t, err)
	assert.Equal(t, []int64{rocky}, ids)

	ids, err = store.SearchItemIDs(t.Context(), database, store.SearchFilter{Limit: 10})
	assert.NoError(t, err)
	assert.Equal(t, []int64{firm, rocky, album}, ids)

	assert.NoError(t, store.UnindexItem(t.Context(), database, rocky))
	ids, err = store.SearchItemIDs(t.Context(), database, store.SearchFilter{Text: "rocky", Limit: 10})
	assert.NoError(t, err)
	assert.Equal(t, 0, len(ids))
}

func TestSearchSortsCaseInsensitively(t *testing.T) {
	database := storetest.Open(t)
	zoo := addItem(t, database, "tv", "Zoo", "Zoo")
	icarly := addItem(t, database, "tv", "iCarly", "iCarly")
	ids, err := store.SearchItemIDs(t.Context(), database, store.SearchFilter{Limit: -1})
	assert.NoError(t, err)
	assert.Equal(t, []int64{icarly, zoo}, ids)
}
