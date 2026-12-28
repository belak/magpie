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
		"Christie's":        `"christies"*`,
		"ocean’s":           `"oceans"*`,
		"fast & furious":    `"fast"* AND "furious"*`,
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
	assert.NoError(t, store.IndexItem(t.Context(), database, item.ID, store.SearchText{Titles: []string{title}}))
	return item.ID
}

func TestSearchPunctuation(t *testing.T) {
	database := storetest.Open(t)
	addItem(t, database, "movie", "007: Skyfall", "007: Skyfall")
	for _, q := range []string{`"`, `*`, `(`, `AND`, `-`, `007:`, `'`} {
		_, _, err := store.SearchItemIDs(t.Context(), database,
			store.SearchFilter{Text: q, Limit: 10})
		assert.NoError(t, err, q)
	}
	ids, _, err := store.SearchItemIDs(t.Context(), database,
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

	ids, _, err := store.SearchItemIDs(t.Context(), database, store.SearchFilter{Kind: "movie", Limit: 10})
	assert.NoError(t, err)
	assert.Equal(t, []int64{firm, rocky}, ids)

	ids, _, err = store.SearchItemIDs(t.Context(), database, store.SearchFilter{HouseholdID: a.ID, Limit: 10})
	assert.NoError(t, err)
	assert.Equal(t, []int64{rocky}, ids)

	ids, _, err = store.SearchItemIDs(t.Context(), database, store.SearchFilter{Limit: 10})
	assert.NoError(t, err)
	assert.Equal(t, []int64{firm, rocky, album}, ids)

	assert.NoError(t, store.UnindexItem(t.Context(), database, rocky))
	ids, _, err = store.SearchItemIDs(t.Context(), database, store.SearchFilter{Text: "rocky", Limit: 10})
	assert.NoError(t, err)
	assert.Equal(t, 0, len(ids))
}

func TestSearchSortsCaseInsensitively(t *testing.T) {
	database := storetest.Open(t)
	zoo := addItem(t, database, "tv", "Zoo", "Zoo")
	icarly := addItem(t, database, "tv", "iCarly", "iCarly")
	ids, _, err := store.SearchItemIDs(t.Context(), database, store.SearchFilter{Limit: -1})
	assert.NoError(t, err)
	assert.Equal(t, []int64{icarly, zoo}, ids)
}

func TestSearchShow(t *testing.T) {
	database := storetest.Open(t)
	q := db.New(database)
	a, err := q.CreateHousehold(t.Context(), "A")
	assert.NoError(t, err)
	b, err := q.CreateHousehold(t.Context(), "B")
	assert.NoError(t, err)

	ripped := addItem(t, database, "movie", "Alien", "Alien")
	unripped := addItem(t, database, "movie", "Brazil", "Brazil")
	tvShow := addItem(t, database, "tv", "Columbo", "Columbo")
	wanted := addItem(t, database, "movie", "Dune", "Dune")
	theirs := addItem(t, database, "movie", "Eraserhead", "Eraserhead")

	copyOf := func(item, household int64, details string) {
		t.Helper()
		_, err := q.CreateCopy(t.Context(), db.CreateCopyParams{ItemID: item, HouseholdID: household, Details: details})
		assert.NoError(t, err)
	}
	copyOf(ripped, a.ID, `{"ripped":true}`)
	copyOf(unripped, a.ID, `{"ripped":false}`)
	copyOf(tvShow, a.ID, `{"season":1,"ripped":true}`)
	copyOf(tvShow, a.ID, `{"season":2,"ripped":false}`)
	copyOf(theirs, b.ID, `{}`)
	_, err = database.ExecContext(t.Context(),
		"INSERT INTO wants (item_id, household_id) VALUES (?, ?)", wanted, a.ID)
	assert.NoError(t, err)

	search := func(f store.SearchFilter) []int64 {
		t.Helper()
		f.Limit = 10
		ids, _, err := store.SearchItemIDs(t.Context(), database, f)
		assert.NoError(t, err)
		return ids
	}
	assert.Equal(t, []int64{wanted}, search(store.SearchFilter{HouseholdID: a.ID, Show: store.ShowWishlist}))
	assert.Equal(t, []int64(nil), search(store.SearchFilter{HouseholdID: b.ID, Show: store.ShowWishlist}))
	assert.Equal(t, []int64{ripped, unripped, tvShow}, search(store.SearchFilter{HouseholdID: a.ID, Show: store.ShowOwned}))
	assert.Equal(t, []int64{ripped, unripped, tvShow, theirs}, search(store.SearchFilter{Show: store.ShowOwned}))
	assert.Equal(t, []int64{wanted, theirs}, search(store.SearchFilter{HouseholdID: a.ID, Show: store.ShowUnowned}))
	assert.Equal(t, []int64{wanted}, search(store.SearchFilter{Show: store.ShowUnowned}))
	// Show works with text search too.
	assert.Equal(t, []int64{unripped}, search(store.SearchFilter{Text: "braz", Show: store.ShowOwned}))
	assert.Equal(t, []int64(nil), search(store.SearchFilter{Text: "dun", Show: store.ShowOwned}))
}

func TestSearchShowUpgrade(t *testing.T) {
	database := storetest.Open(t)
	q := db.New(database)
	a, err := q.CreateHousehold(t.Context(), "A")
	assert.NoError(t, err)
	b, err := q.CreateHousehold(t.Context(), "B")
	assert.NoError(t, err)

	dvdOnly := addItem(t, database, "movie", "Alien", "Alien")
	both := addItem(t, database, "movie", "Brazil", "Brazil")
	dvdDigital := addItem(t, database, "movie", "Casablanca", "Casablanca")
	show := addItem(t, database, "tv", "Columbo", "Columbo")
	upgraded := addItem(t, database, "tv", "Dragnet", "Dragnet")
	tape := addItem(t, database, "music", "Romanza", "Romanza")
	theirs := addItem(t, database, "movie", "Eraserhead", "Eraserhead")

	copyOf := func(item, household int64, format, details string) {
		t.Helper()
		f := format
		_, err := q.CreateCopy(t.Context(), db.CreateCopyParams{ItemID: item, HouseholdID: household, Format: &f, Details: details})
		assert.NoError(t, err)
	}
	copyOf(dvdOnly, a.ID, "DVD", `{}`)
	copyOf(both, a.ID, "DVD", `{}`)
	copyOf(both, a.ID, "Blu-ray", `{}`)
	// Digital isn't better than a DVD.
	copyOf(dvdDigital, a.ID, "DVD", `{}`)
	copyOf(dvdDigital, a.ID, "Digital", `{}`)
	// Season 2 is only on DVD, so the show is still worth upgrading.
	copyOf(show, a.ID, "Blu-ray", `{"season":1}`)
	copyOf(show, a.ID, "DVD", `{"season":2}`)
	copyOf(upgraded, a.ID, "DVD", `{"season":1}`)
	copyOf(upgraded, a.ID, "Blu-ray", `{"season":1}`)
	copyOf(tape, a.ID, "Cassette", `{}`)
	// B's DVD doesn't count against A's Blu-ray, or the other way round.
	copyOf(theirs, b.ID, "DVD", `{}`)
	copyOf(both, b.ID, "DVD", `{}`)

	upgrades := map[string][]string{"movie": {"DVD", "VHS"}, "tv": {"DVD", "VHS"}, "music": {"Cassette", "Digital"}}
	search := func(household int64) []int64 {
		t.Helper()
		ids, _, err := store.SearchItemIDs(t.Context(), database, store.SearchFilter{
			HouseholdID: household, Show: store.ShowUpgrade, Upgrades: upgrades, Limit: 10,
		})
		assert.NoError(t, err)
		return ids
	}
	assert.Equal(t, []int64{dvdOnly, dvdDigital, show, tape}, search(a.ID))
	assert.Equal(t, []int64{both, theirs}, search(b.ID))
	assert.Equal(t, []int64{dvdOnly, both, dvdDigital, show, theirs, tape}, search(0))
}

func TestSearchSortsNumbersByValue(t *testing.T) {
	database := storetest.Open(t)
	ten := addItem(t, database, "movie", "Volume 10", "Volume 10")
	two := addItem(t, database, "movie", "Volume 2", "volume 2")
	one := addItem(t, database, "movie", "Volume 1", "Volume 1")
	for _, text := range []string{"", "volume"} {
		ids, _, err := store.SearchItemIDs(t.Context(), database, store.SearchFilter{Text: text, Limit: 10})
		assert.NoError(t, err)
		assert.Equal(t, []int64{one, two, ten}, ids, "search text %q", text)
	}
}
