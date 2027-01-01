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

func addCollection(t *testing.T, database *sql.DB, name, kind string) db.Collection {
	t.Helper()
	c, err := db.New(database).CreateCollection(t.Context(), db.CreateCollectionParams{Name: name, Kind: kind})
	assert.NoError(t, err)
	return c
}

func addItem(t *testing.T, database *sql.DB, collection db.Collection, title, sortTitle string) int64 {
	t.Helper()
	item, err := db.New(database).CreateItem(t.Context(), db.CreateItemParams{
		CollectionID: collection.ID, Kind: collection.Kind, Title: title, SortTitle: sortTitle, Details: "{}",
	})
	assert.NoError(t, err)
	assert.NoError(t, store.IndexItem(t.Context(), database, item.ID, store.SearchText{Titles: []string{title}}))
	return item.ID
}

func TestSearchPunctuation(t *testing.T) {
	database := storetest.Open(t)
	movies := addCollection(t, database, "Movies", "movie")
	all := []int64{movies.ID}
	addItem(t, database, movies, "007: Skyfall", "007: Skyfall")
	for _, q := range []string{`"`, `*`, `(`, `AND`, `-`, `007:`, `'`} {
		_, _, err := store.SearchItemIDs(t.Context(), database,
			store.SearchFilter{Visible: all, In: all, Text: q, Limit: 10})
		assert.NoError(t, err, q)
	}
	ids, _, err := store.SearchItemIDs(t.Context(), database,
		store.SearchFilter{Visible: all, In: all, Text: "007:", Limit: 10})
	assert.NoError(t, err)
	assert.Equal(t, 1, len(ids))
}

func TestSearchFilters(t *testing.T) {
	database := storetest.Open(t)
	movies := addCollection(t, database, "Movies", "movie")
	music := addCollection(t, database, "Music", "music")
	all := []int64{movies.ID, music.ID}

	rocky := addItem(t, database, movies, "Rocky IV", "Rocky IV")
	album := addItem(t, database, music, "Romanza", "Romanza")
	firm := addItem(t, database, movies, "The Firm", "Firm")

	search := func(f store.SearchFilter) []int64 {
		t.Helper()
		f.Visible, f.Limit = all, 10
		ids, _, err := store.SearchItemIDs(t.Context(), database, f)
		assert.NoError(t, err)
		return ids
	}
	assert.Equal(t, []int64{firm, rocky}, search(store.SearchFilter{In: []int64{movies.ID}}))
	assert.Equal(t, []int64{album}, search(store.SearchFilter{In: []int64{movies.ID}, Hidden: true}))
	assert.Equal(t, []int64{firm, rocky, album}, search(store.SearchFilter{In: all}))
	assert.Equal(t, []int64{rocky}, search(store.SearchFilter{In: all, Text: "rocky"}))

	assert.NoError(t, store.UnindexItem(t.Context(), database, rocky))
	assert.Equal(t, nil, search(store.SearchFilter{In: all, Text: "rocky"}))
}

func TestSearchVisible(t *testing.T) {
	database := storetest.Open(t)
	mine := addCollection(t, database, "Movies", "movie")
	secret := addCollection(t, database, "Secret", "movie")
	seen := addItem(t, database, mine, "Rocky IV", "Rocky IV")
	addItem(t, database, secret, "Rocky V", "Rocky V")

	both := []int64{mine.ID, secret.ID}
	for name, tc := range map[string]struct {
		filter store.SearchFilter
		want   []int64
	}{
		"chosen but not visible": {store.SearchFilter{Visible: []int64{mine.ID}, In: both}, []int64{seen}},
		"hidden":                 {store.SearchFilter{Visible: []int64{mine.ID}, Hidden: true}, []int64{seen}},
		"hidden and chosen":      {store.SearchFilter{Visible: []int64{mine.ID}, In: both, Hidden: true}, nil},
		"nothing visible":        {store.SearchFilter{In: both}, nil},
		"nothing visible hidden": {store.SearchFilter{Hidden: true}, nil},
		"nothing chosen":         {store.SearchFilter{Visible: both}, nil},
	} {
		for _, text := range []string{"", "rocky"} {
			tc.filter.Text, tc.filter.Limit = text, 10
			ids, _, err := store.SearchItemIDs(t.Context(), database, tc.filter)
			assert.NoError(t, err)
			assert.Equal(t, tc.want, ids, "%s, search text %q", name, text)
		}
	}
}

func TestSearchSortsCaseInsensitively(t *testing.T) {
	database := storetest.Open(t)
	tv := addCollection(t, database, "TV", "tv")
	zoo := addItem(t, database, tv, "Zoo", "Zoo")
	icarly := addItem(t, database, tv, "iCarly", "iCarly")
	ids, _, err := store.SearchItemIDs(t.Context(), database, store.SearchFilter{
		Visible: []int64{tv.ID}, In: []int64{tv.ID}, Limit: -1,
	})
	assert.NoError(t, err)
	assert.Equal(t, []int64{icarly, zoo}, ids)
}

func TestSearchShow(t *testing.T) {
	database := storetest.Open(t)
	q := db.New(database)
	movies := addCollection(t, database, "Movies", "movie")
	tv := addCollection(t, database, "TV", "tv")
	dans := addCollection(t, database, "Dan's Movies", "movie")
	mine := []int64{movies.ID, tv.ID}
	all := append([]int64{dans.ID}, mine...)

	ripped := addItem(t, database, movies, "Alien", "Alien")
	unripped := addItem(t, database, movies, "Brazil", "Brazil")
	tvShow := addItem(t, database, tv, "Columbo", "Columbo")
	wanted := addItem(t, database, movies, "Dune", "Dune")
	theirs := addItem(t, database, dans, "Eraserhead", "Eraserhead")

	copyOf := func(item int64, details string) {
		t.Helper()
		_, err := q.CreateCopy(t.Context(), db.CreateCopyParams{ItemID: item, Details: details})
		assert.NoError(t, err)
	}
	copyOf(ripped, `{"ripped":true}`)
	copyOf(unripped, `{"ripped":false}`)
	copyOf(tvShow, `{"season":1,"ripped":true}`)
	copyOf(tvShow, `{"season":2,"ripped":false}`)
	copyOf(theirs, `{}`)
	_, err := q.CreateWant(t.Context(), db.CreateWantParams{ItemID: wanted, Details: "{}"})
	assert.NoError(t, err)

	search := func(f store.SearchFilter) []int64 {
		t.Helper()
		f.Visible, f.Limit = all, 10
		ids, _, err := store.SearchItemIDs(t.Context(), database, f)
		assert.NoError(t, err)
		return ids
	}
	assert.Equal(t, []int64{wanted}, search(store.SearchFilter{In: mine, Show: store.ShowWishlist}))
	assert.Equal(t, nil, search(store.SearchFilter{In: []int64{dans.ID}, Show: store.ShowWishlist}))
	assert.Equal(t, []int64{ripped, unripped, tvShow}, search(store.SearchFilter{In: mine, Show: store.ShowOwned}))
	assert.Equal(t, []int64{ripped, unripped, tvShow, theirs}, search(store.SearchFilter{In: all, Show: store.ShowOwned}))
	assert.Equal(t, []int64{wanted}, search(store.SearchFilter{In: mine, Show: store.ShowUnowned}))
	assert.Equal(t, []int64{wanted, theirs}, search(store.SearchFilter{In: mine, Show: store.ShowOwned, Hidden: true}))
	// Show works with text search too.
	assert.Equal(t, []int64{unripped}, search(store.SearchFilter{In: all, Text: "braz", Show: store.ShowOwned}))
	assert.Equal(t, nil, search(store.SearchFilter{In: all, Text: "dun", Show: store.ShowOwned}))
}

func TestSearchShowUpgrade(t *testing.T) {
	database := storetest.Open(t)
	q := db.New(database)
	movies := addCollection(t, database, "Movies", "movie")
	tv := addCollection(t, database, "TV", "tv")
	music := addCollection(t, database, "Music", "music")
	dans := addCollection(t, database, "Dan's Movies", "movie")
	mine := []int64{movies.ID, tv.ID, music.ID}

	dvdOnly := addItem(t, database, movies, "Alien", "Alien")
	both := addItem(t, database, movies, "Brazil", "Brazil")
	dvdDigital := addItem(t, database, movies, "Casablanca", "Casablanca")
	show := addItem(t, database, tv, "Columbo", "Columbo")
	upgraded := addItem(t, database, tv, "Dragnet", "Dragnet")
	tape := addItem(t, database, music, "Romanza", "Romanza")
	theirs := addItem(t, database, dans, "Brazil", "Brazil")

	copyOf := func(item int64, format, details string) {
		t.Helper()
		_, err := q.CreateCopy(t.Context(), db.CreateCopyParams{ItemID: item, Format: &format, Details: details})
		assert.NoError(t, err)
	}
	copyOf(dvdOnly, "DVD", `{}`)
	copyOf(both, "DVD", `{}`)
	copyOf(both, "Blu-ray", `{}`)
	// Digital isn't better than a DVD.
	copyOf(dvdDigital, "DVD", `{}`)
	copyOf(dvdDigital, "Digital", `{}`)
	// Season 2 is only on DVD, so the show is still worth upgrading.
	copyOf(show, "Blu-ray", `{"season":1}`)
	copyOf(show, "DVD", `{"season":2}`)
	copyOf(upgraded, "DVD", `{"season":1}`)
	copyOf(upgraded, "Blu-ray", `{"season":1}`)
	copyOf(tape, "Cassette", `{}`)
	// The Blu-ray in Movies doesn't count for Dan's DVD.
	copyOf(theirs, "DVD", `{}`)

	upgrades := map[string][]string{"movie": {"DVD", "VHS"}, "tv": {"DVD", "VHS"}, "music": {"Cassette", "Digital"}}
	search := func(in ...int64) []int64 {
		t.Helper()
		ids, _, err := store.SearchItemIDs(t.Context(), database, store.SearchFilter{
			Visible: in, In: in, Show: store.ShowUpgrade, Upgrades: upgrades, Limit: 10,
		})
		assert.NoError(t, err)
		return ids
	}
	assert.Equal(t, []int64{dvdOnly, dvdDigital, show, tape}, search(mine...))
	assert.Equal(t, []int64{theirs}, search(dans.ID))
}

func TestSearchSortsNumbersByValue(t *testing.T) {
	database := storetest.Open(t)
	movies := addCollection(t, database, "Movies", "movie")
	all := []int64{movies.ID}
	ten := addItem(t, database, movies, "Volume 10", "Volume 10")
	two := addItem(t, database, movies, "Volume 2", "volume 2")
	one := addItem(t, database, movies, "Volume 1", "Volume 1")
	for _, text := range []string{"", "volume"} {
		ids, _, err := store.SearchItemIDs(t.Context(), database, store.SearchFilter{
			Visible: all, In: all, Text: text, Limit: 10,
		})
		assert.NoError(t, err)
		assert.Equal(t, []int64{one, two, ten}, ids, "search text %q", text)
	}
}
