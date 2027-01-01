package catalog_test

import (
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/movie"
	"github.com/belak/magpie/internal/store/storetest"
)

// copyOf is a movie to add to a collection by hand.
func copyOf(c catalog.Collection, key, title string) catalog.AddInput {
	return catalog.AddInput{
		Key: key, As: catalog.AddCopy, Format: "DVD",
		Item: catalog.ItemInput{CollectionID: c.ID, Title: title},
	}
}

func add(t *testing.T, svc *catalog.Service, in catalog.AddInput) catalog.Receipt {
	t.Helper()
	rec, err := svc.Add(t.Context(), in)
	assert.NoError(t, err)
	return rec
}

func getItem(t *testing.T, svc *catalog.Service, id int64) catalog.ItemView {
	t.Helper()
	view, err := svc.GetItem(t.Context(), id)
	assert.NoError(t, err)
	return view
}

// addShow adds a show that lists three seasons.
func addShow(t *testing.T, svc *catalog.Service, c catalog.Collection) catalog.Item {
	t.Helper()
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{
		CollectionID: c.ID, Title: "Columbo", Details: json.RawMessage(`{"seasons":[1,2,3]}`),
	}, nil, nil)
	assert.NoError(t, err)
	return item
}

func TestAddOncePerKey(t *testing.T) {
	svc, cols := newService(t)
	var (
		wg       sync.WaitGroup
		receipts [10]catalog.Receipt
		errs     [10]error
	)
	for i := range receipts {
		wg.Go(func() { receipts[i], errs[i] = svc.Add(t.Context(), copyOf(cols["movie"], "k", "Gladiator")) })
	}
	wg.Wait()
	for i := range receipts {
		assert.NoError(t, errs[i])
		assert.Equal(t, receipts[0], receipts[i])
	}
	assert.Equal(t, 1, len(getItem(t, svc, receipts[0].Saved.Item.ID).Copies))
	got, ok := svc.Receipt("k")
	assert.True(t, ok)
	assert.Equal(t, receipts[0], got)
}

func TestAddWithoutKey(t *testing.T) {
	svc, _ := newService(t)
	item := addMovie(t, svc, "Gladiator")
	in := catalog.AddInput{As: catalog.AddCopy, ItemID: item.ID}
	first, second := add(t, svc, in), add(t, svc, in)
	assert.Equal(t, 2, len(getItem(t, svc, item.ID).Copies))
	_, err := svc.UndoAdd(t.Context(), second.Key)
	assert.NoError(t, err)
	assert.Equal(t, first.Saved.Copies, getItem(t, svc, item.ID).Copies)
}

func TestAddAgainAfterUndo(t *testing.T) {
	svc, cols := newService(t)
	in := copyOf(cols["movie"], "k", "Gladiator")
	add(t, svc, in)
	undone, err := svc.UndoAdd(t.Context(), "k")
	assert.NoError(t, err)
	assert.True(t, undone.Undone)
	_, err = svc.UndoAdd(t.Context(), "k")
	assert.IsError(t, err, catalog.ErrNotFound)

	again := add(t, svc, in)
	assert.False(t, again.Undone)
	assert.Equal(t, 1, len(getItem(t, svc, again.Saved.Item.ID).Copies))
}

func TestAddUsesItemWithMatch(t *testing.T) {
	svc, cols := newService(t)
	have := saveMatch(t, svc, cols["movie"].ID, "movie/1").Item
	in := copyOf(cols["movie"], "k", "Another title")
	in.Item.External = &catalog.ExternalRef{Provider: "tmdb", ID: "movie/1"}
	rec := add(t, svc, in)
	assert.False(t, rec.Saved.Created)
	view := getItem(t, svc, have.ID)
	assert.Equal(t, have, view.Item)
	assert.Equal(t, 1, len(view.Copies))
}

func TestAddDuplicate(t *testing.T) {
	svc, cols := newService(t)
	have := addMovie(t, svc, "Gladiator")
	in := copyOf(cols["movie"], "k", "gladiator")
	_, err := svc.Add(t.Context(), in)
	var dup *catalog.DuplicateError
	assert.True(t, errors.As(err, &dup))
	assert.Equal(t, have, dup.Item)
	_, ok := svc.Receipt("k")
	assert.False(t, ok)

	in.SeparateFrom = have.ID
	rec := add(t, svc, in)
	assert.True(t, rec.Saved.Created)
	assert.NotEqual(t, have.ID, rec.Saved.Item.ID)
}

func TestAddDuplicateOtherYear(t *testing.T) {
	svc, cols := newService(t)
	first, second := int64(1992), int64(2000)
	in := copyOf(cols["movie"], "a", "Gladiator")
	in.Item.Year = &first
	add(t, svc, in)
	in.Key, in.Item.Year = "b", &second
	assert.True(t, add(t, svc, in).Saved.Created)
}

func TestAddSeasons(t *testing.T) {
	svc, cols := newService(t)
	show := addShow(t, svc, cols["tv"])
	rec := add(t, svc, catalog.AddInput{As: catalog.AddCopy, ItemID: show.ID, Format: "DVD", Note: "Box", Seasons: []int{3, 1, 3}})
	var got []string
	for _, c := range rec.Saved.Copies {
		got = append(got, c.Format+" "+c.Notes+" "+string(c.Details))
	}
	assert.Equal(t, []string{`DVD Box {"season":1,"ripped":false}`, `DVD Box {"season":3,"ripped":false}`}, got)
}

// A season that's owned counts, even if the show doesn't list it.
func TestAddUnlistedSeasonYouOwn(t *testing.T) {
	svc, cols := newService(t)
	show := addShow(t, svc, cols["tv"])
	_, err := svc.AddCopy(t.Context(), show.ID, catalog.CopyInput{Details: season("4")})
	assert.NoError(t, err)
	rec := add(t, svc, catalog.AddInput{As: catalog.AddWish, ItemID: show.ID, Seasons: []int{4}})
	assert.Equal(t, `{"season":4}`, string(rec.Saved.Wants[0].Details))
	rec = add(t, svc, catalog.AddInput{As: catalog.AddWish, ItemID: show.ID, Seasons: []int{1, 2, 3}})
	assert.Equal(t, 3, len(rec.Saved.Wants))
}

func TestAddWishForEverySeason(t *testing.T) {
	svc, cols := newService(t)
	show := addShow(t, svc, cols["tv"])
	rec := add(t, svc, catalog.AddInput{As: catalog.AddWish, ItemID: show.ID, Seasons: []int{1, 2, 3}})
	assert.Equal(t, 1, len(rec.Saved.Wants))
	assert.Equal(t, `{}`, string(rec.Saved.Wants[0].Details))
}

func TestAddSeasonsRejects(t *testing.T) {
	for _, tt := range []struct {
		name, details string
		seasons       []int
		field, want   string
	}{
		{"no season count", `{}`, []int{1}, "details", "Enter the number of seasons."},
		{"none chosen", `{"seasons":[1,2]}`, nil, "seasons", "Pick a season first."},
		{"not one of them", `{"seasons":[1,2]}`, []int{1, 9}, "seasons", "Season 9 isn't one of this show's seasons."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			svc, cols := newService(t)
			_, err := svc.Add(t.Context(), catalog.AddInput{As: catalog.AddCopy, Seasons: tt.seasons, Item: catalog.ItemInput{
				CollectionID: cols["tv"].ID, Title: "Columbo", Details: json.RawMessage(tt.details),
			}})
			var verr *catalog.ValidationError
			assert.True(t, errors.As(err, &verr))
			assert.Equal(t, catalog.ValidationError{Field: tt.field, Message: tt.want}, *verr)
			assert.Equal(t, []string{}, search(t, svc, ""))
		})
	}
}

func TestAddNotMember(t *testing.T) {
	a := newAccess(t)
	before, dan := a.state(t), a.svc.For(a.dan.ID)
	for name, in := range map[string]catalog.AddInput{
		"new title":     copyOf(a.movies, "a", "New"),
		"title in use":  copyOf(a.movies, "b", "Gladiator"), // not a DuplicateError
		"existing item": {Key: "c", As: catalog.AddWish, ItemID: a.saved.Item.ID},
	} {
		_, err := dan.Add(t.Context(), in)
		assert.IsError(t, err, catalog.ErrNotFound, name)
		_, ok := dan.Receipt(in.Key)
		assert.False(t, ok, name)
	}
	assert.Equal(t, before, a.state(t))
}

func TestUndoAddRemovesNewItem(t *testing.T) {
	svc, cols := newService(t)
	rec := add(t, svc, copyOf(cols["movie"], "k", "Gladiator"))
	_, err := svc.UndoAdd(t.Context(), "k")
	assert.NoError(t, err)
	_, err = svc.GetItem(t.Context(), rec.Saved.Item.ID)
	assert.IsError(t, err, catalog.ErrNotFound)
}

func TestUndoAddNotYours(t *testing.T) {
	svc, cols := newService(t)
	alex, sam := addUser(t, svc, "alex", cols["movie"]), addUser(t, svc, "sam", cols["movie"])
	rec := add(t, svc.For(alex.ID), copyOf(cols["movie"], "k", "Gladiator"))
	for name, other := range map[string]*catalog.Service{"sam": svc.For(sam.ID), "operator": svc} {
		_, err := other.UndoAdd(t.Context(), "k")
		assert.IsError(t, err, catalog.ErrNotFound, name)
		_, err = other.KeepWishes(t.Context(), "k")
		assert.IsError(t, err, catalog.ErrNotFound, name)
		_, ok := other.Receipt("k")
		assert.False(t, ok, name)
	}
	assert.Equal(t, 1, len(getItem(t, svc, rec.Saved.Item.ID).Copies))
}

func TestUndoAddAfterRestart(t *testing.T) {
	database, kinds := storetest.Open(t), catalog.NewRegistry(movie.New())
	svc := catalog.NewService(database, kinds)
	rec := add(t, svc, copyOf(addCollection(t, svc, "Movies", "movie"), "k", "Gladiator"))

	restarted := catalog.NewService(database, kinds)
	_, err := restarted.UndoAdd(t.Context(), "k")
	assert.IsError(t, err, catalog.ErrNotFound)
	assert.Equal(t, 1, len(getItem(t, restarted, rec.Saved.Item.ID).Copies))
}

// A receipt would outlive a rollback, and then adding again would do nothing.
func TestAddRefusesCallersTx(t *testing.T) {
	database := storetest.Open(t)
	svc := catalog.NewService(database, catalog.NewRegistry(movie.New()))
	movies := addCollection(t, svc, "Movies", "movie")
	before := add(t, svc, copyOf(movies, "before", "Alien"))
	in := copyOf(movies, "k", "Gladiator")

	tx, err := database.BeginTx(t.Context(), nil)
	assert.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	inTx := svc.WithTx(tx)
	_, err = inTx.Add(t.Context(), in)
	assert.Error(t, err)
	_, err = inTx.UndoAdd(t.Context(), "before")
	assert.Error(t, err)
	_, err = inTx.KeepWishes(t.Context(), "before")
	assert.Error(t, err)
	assert.NoError(t, tx.Rollback())

	got, ok := svc.Receipt("before")
	assert.True(t, ok)
	assert.Equal(t, before, got)
	rec := add(t, svc, in)
	assert.Equal(t, rec.Saved.Copies, getItem(t, svc, rec.Saved.Item.ID).Copies)
}

func TestKeepWishes(t *testing.T) {
	svc, _ := newService(t)
	item := addMovie(t, svc, "Gladiator")
	_, err := svc.AddWant(t.Context(), item.ID, catalog.WantInput{Format: "DVD", Note: "Steelbook"})
	assert.NoError(t, err)
	rec := add(t, svc, catalog.AddInput{Key: "k", As: catalog.AddCopy, ItemID: item.ID, Format: "DVD"})
	assert.Equal(t, 1, len(rec.Saved.Cleared))

	for range 2 { // Keeping them again changes nothing.
		rec, err = svc.KeepWishes(t.Context(), "k")
		assert.NoError(t, err)
		assert.Zero(t, rec.Saved.Cleared)
		assert.True(t, rec.KeptWishes)
		assert.Equal(t, []string{"DVD"}, wishes(t, svc, item.ID))
	}
	assert.Equal(t, "Steelbook", getItem(t, svc, item.ID).Wants[0].Note)
}
