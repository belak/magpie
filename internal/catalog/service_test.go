package catalog_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/movie"
	"github.com/belak/magpie/internal/kind/music"
	"github.com/belak/magpie/internal/kind/other"
	"github.com/belak/magpie/internal/kind/tv"
	"github.com/belak/magpie/internal/store"
	"github.com/belak/magpie/internal/store/migrations"
	"github.com/belak/magpie/internal/store/storetest"
)

func newService(t *testing.T) (*catalog.Service, catalog.Household) {
	t.Helper()
	svc := catalog.NewService(storetest.Open(t), catalog.NewRegistry(
		movie.New(), tv.New(), music.New(), other.New()))
	h, err := svc.CreateHousehold(t.Context(), "Kaleb & Sereina")
	assert.NoError(t, err)
	return svc, h
}

func addMovie(t *testing.T, svc *catalog.Service, title string) catalog.Item {
	t.Helper()
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: title}, nil, nil)
	assert.NoError(t, err)
	return item
}

func search(t *testing.T, svc *catalog.Service, text string) []string {
	t.Helper()
	views, err := svc.Search(t.Context(), catalog.SearchQuery{Text: text})
	assert.NoError(t, err)
	titles := []string{}
	for _, v := range views {
		titles = append(titles, v.Item.Title)
	}
	return titles
}

func fieldOf(t *testing.T, err error) string {
	t.Helper()
	var verr *catalog.ValidationError
	assert.True(t, errors.As(err, &verr), "want ValidationError, got %v", err)
	return verr.Field
}

func TestCreateAndGetItem(t *testing.T) {
	svc, h := newService(t)
	year := int64(2012)
	item, err := svc.CreateItem(t.Context(),
		catalog.ItemInput{Kind: "movie", Title: " 007: Skyfall ", Year: &year},
		[]catalog.CopyInput{{HouseholdID: h.ID, Format: "Blu-ray", Details: json.RawMessage(`{"ripped":true}`)}},
		nil)
	assert.NoError(t, err)

	view, err := svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)
	assert.Equal(t, "007: Skyfall", view.Item.Title)
	assert.Equal(t, int64(2012), *view.Item.Year)
	assert.Equal(t, 1, len(view.Copies))
	assert.Equal(t, "Blu-ray", view.Copies[0].Format)
	assert.Equal(t, `{"ripped":true}`, string(view.Copies[0].Details))
}

func TestCreateItemDefaultsSortTitle(t *testing.T) {
	svc, _ := newService(t)
	firm := addMovie(t, svc, "The Firm")
	assert.Equal(t, "Firm", firm.SortTitle)

	hp, err := svc.CreateItem(t.Context(), catalog.ItemInput{
		Kind: "movie", Title: "Harry Potter and the Sorcerer's Stone", SortTitle: "Harry Potter 1",
	}, nil, nil)
	assert.NoError(t, err)
	assert.Equal(t, "Harry Potter 1", hp.SortTitle)
}

func TestCreateItemValidation(t *testing.T) {
	svc, h := newService(t)
	year := int64(99)
	cases := []struct {
		field  string
		in     catalog.ItemInput
		copies []catalog.CopyInput
	}{
		{"title", catalog.ItemInput{Kind: "movie", Title: "  "}, nil},
		{"kind", catalog.ItemInput{Kind: "book", Title: "x"}, nil},
		{"year", catalog.ItemInput{Kind: "movie", Title: "x", Year: &year}, nil},
		{"format", catalog.ItemInput{Kind: "movie", Title: "x"},
			[]catalog.CopyInput{{HouseholdID: h.ID, Format: "Laserdisc"}}},
		{"details", catalog.ItemInput{Kind: "movie", Title: "x", Details: json.RawMessage(`{"x":1}`)}, nil},
	}
	for _, c := range cases {
		_, err := svc.CreateItem(t.Context(), c.in, c.copies, nil)
		assert.Equal(t, c.field, fieldOf(t, err))
	}
	assert.Equal(t, []string{}, search(t, svc, ""))
}

func TestUpdateItemRejectsKindChange(t *testing.T) {
	svc, _ := newService(t)
	item := addMovie(t, svc, "Romanza")
	_, err := svc.UpdateItem(t.Context(), item.ID, catalog.ItemInput{Kind: "music", Title: "Romanza"})
	assert.Equal(t, "kind", fieldOf(t, err))
}

func TestDeleteItemCascades(t *testing.T) {
	svc, h := newService(t)
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: "Rocky IV"},
		[]catalog.CopyInput{{HouseholdID: h.ID, Format: "DVD"}},
		[]catalog.WantInput{{HouseholdID: h.ID, Note: "Blu-ray"}})
	assert.NoError(t, err)

	assert.NoError(t, svc.DeleteItem(t.Context(), item.ID))
	_, err = svc.GetItem(t.Context(), item.ID)
	assert.IsError(t, err, catalog.ErrNotFound)
	assert.Equal(t, []string{}, search(t, svc, "rocky"))
	assert.IsError(t, svc.DeleteItem(t.Context(), item.ID), catalog.ErrNotFound)
}

func TestDeleteLastCopyKeepsItem(t *testing.T) {
	svc, h := newService(t)
	item := addMovie(t, svc, "Over the Top")
	c, err := svc.AddCopy(t.Context(), item.ID, catalog.CopyInput{HouseholdID: h.ID, Format: "DVD"})
	assert.NoError(t, err)

	assert.NoError(t, svc.DeleteCopy(t.Context(), c.ID, h.ID))
	view, err := svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)
	assert.Equal(t, 0, len(view.Copies))
}

func TestUpdateCopy(t *testing.T) {
	svc, h := newService(t)
	item := addMovie(t, svc, "Falling Down")
	c, err := svc.AddCopy(t.Context(), item.ID, catalog.CopyInput{HouseholdID: h.ID, Format: "DVD"})
	assert.NoError(t, err)
	c, err = svc.UpdateCopy(t.Context(), c.ID, h.ID, catalog.CopyInput{
		Format: "Blu-ray", Details: json.RawMessage(`{"ripped":true}`)})
	assert.NoError(t, err)
	assert.Equal(t, "Blu-ray", c.Format)
	_, err = svc.UpdateCopy(t.Context(), c.ID, h.ID, catalog.CopyInput{Format: "8-track"})
	assert.Equal(t, "format", fieldOf(t, err))
}

func TestWishlistEntries(t *testing.T) {
	svc, h := newService(t)
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{
		Kind: "tv", Title: "Downton Abbey", Details: json.RawMessage(`{"seasons":[1,2,3,4,5]}`),
	}, nil, nil)
	assert.NoError(t, err)

	s4, err := svc.AddWant(t.Context(), item.ID, catalog.WantInput{
		HouseholdID: h.ID, Format: "Blu-ray", Note: "Box set", Details: json.RawMessage(`{"season":4}`),
	})
	assert.NoError(t, err)
	s5, err := svc.AddWant(t.Context(), item.ID, catalog.WantInput{HouseholdID: h.ID, Details: json.RawMessage(`{"season":5}`)})
	assert.NoError(t, err)

	view, err := svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)
	assert.Equal(t, 2, len(view.Wants))
	assert.Equal(t, "Blu-ray", view.Wants[0].Format)
	assert.Equal(t, "Box set", view.Wants[0].Note)
	assert.Equal(t, "", view.Wants[1].Format)

	updated, err := svc.UpdateWant(t.Context(), s5.ID, h.ID, catalog.WantInput{
		Format: "DVD", Note: "Used", Details: json.RawMessage(`{"season":5}`),
	})
	assert.NoError(t, err)
	assert.Equal(t, "DVD", updated.Format)
	got, err := svc.GetWant(t.Context(), s5.ID)
	assert.NoError(t, err)
	assert.Equal(t, "DVD", got.Format)
	assert.Equal(t, "Used", got.Note)

	_, err = svc.AddWant(t.Context(), item.ID, catalog.WantInput{HouseholdID: h.ID, Format: "CD"})
	assert.Equal(t, "format", fieldOf(t, err))

	assert.NoError(t, svc.DeleteWant(t.Context(), s4.ID, h.ID))
	assert.IsError(t, svc.DeleteWant(t.Context(), s4.ID, h.ID), catalog.ErrNotFound)
	_, err = svc.GetWant(t.Context(), 999)
	assert.IsError(t, err, catalog.ErrNotFound)

	_, err = svc.AddWant(t.Context(), item.ID, catalog.WantInput{HouseholdID: h.ID, Details: json.RawMessage(`{"season":-1}`)})
	assert.Equal(t, "want_details", fieldOf(t, err))
}

func TestCreateItemWithSeveralWants(t *testing.T) {
	svc, h := newService(t)
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "tv", Title: "House, M.D."}, nil, []catalog.WantInput{
		{HouseholdID: h.ID, Details: json.RawMessage(`{"season":7}`)},
		{HouseholdID: h.ID, Details: json.RawMessage(`{"season":8}`)},
	})
	assert.NoError(t, err)
	view, err := svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)
	assert.Equal(t, 2, len(view.Wants))
}

func TestSearchFindsPartialAndAccentless(t *testing.T) {
	svc, _ := newService(t)
	addMovie(t, svc, "Harry Potter and the Sorcerer's Stone")
	addMovie(t, svc, "Pokémon: The First Movie")
	addMovie(t, svc, "007: Skyfall")

	assert.Equal(t, []string{"Harry Potter and the Sorcerer's Stone"}, search(t, svc, "harry pot"))
	assert.Equal(t, []string{"Pokémon: The First Movie"}, search(t, svc, "pokemon"))
	// "é" typed as "e" plus a combining accent, as some keyboards and pastes do
	assert.Equal(t, []string{"Pokémon: The First Movie"}, search(t, svc, "poke\u0301mon"))
	assert.Equal(t, []string{"007: Skyfall"}, search(t, svc, "skyfall"))
}

func TestSearchFindsArtistAndNotes(t *testing.T) {
	svc, _ := newService(t)
	_, err := svc.CreateItem(t.Context(), catalog.ItemInput{
		Kind: "music", Title: "Swingin' the Campus",
		Details: json.RawMessage(`{"artist":"Jonathan Stout"}`),
	}, nil, nil)
	assert.NoError(t, err)
	_, err = svc.CreateItem(t.Context(), catalog.ItemInput{
		Kind: "movie", Title: "VeggieTales: Abe and the Amazing Promise",
		Notes: "Combo with Tomato Sawyer",
	}, nil, nil)
	assert.NoError(t, err)

	assert.Equal(t, []string{"Swingin' the Campus"}, search(t, svc, "stout"))
	assert.Equal(t, []string{"VeggieTales: Abe and the Amazing Promise"}, search(t, svc, "tomato sawyer"))
}

func TestSearchIgnoresPunctuationAndSpacing(t *testing.T) {
	svc, _ := newService(t)
	add := func(title string, year int64) {
		t.Helper()
		_, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: title, Year: &year}, nil, nil)
		assert.NoError(t, err)
	}
	add("Spider-Man: Far From Home", 2019)
	add("WALL·E", 2008)
	add("X-Men", 2000)
	add("Ocean's Eleven", 2001)
	add("Ocean’s Twelve", 2004)
	add("Arrival", 2016)
	add("The Arrival", 1996)
	add("Fast & Furious", 2009)
	add("S.W.A.T.", 2003)
	add("Star Wars", 1977)

	for _, tt := range []struct{ text, want string }{
		{"spiderman", "Spider-Man: Far From Home"},
		{"spider-man", "Spider-Man: Far From Home"},
		{"spider man far", "Spider-Man: Far From Home"},
		{"spiderman far", "Spider-Man: Far From Home"},
		{"walle", "WALL·E"},
		{"wall-e", "WALL·E"},
		{"xmen", "X-Men"},
		{"x men", "X-Men"},
		{"oceans eleven", "Ocean's Eleven"},
		{"ocean's eleven", "Ocean's Eleven"},
		{"ocean’s eleven", "Ocean's Eleven"},
		{"oceans twelve", "Ocean’s Twelve"},
		{"Arrival 2016", "Arrival"},
		{"fast and furious", "Fast & Furious"},
		{"fast & furious", "Fast & Furious"},
		{"swat", "S.W.A.T."},
		{"starwars", "Star Wars"},
	} {
		assert.Equal(t, []string{tt.want}, search(t, svc, tt.text), tt.text)
	}
}

func TestSearchPutsExactTitlesFirst(t *testing.T) {
	svc, _ := newService(t)
	for _, title := range []string{"Alien Nation", "Aliens", "The Alien", "Alien vs. Predator", "Pokémon", "Pokémon 2000"} {
		addMovie(t, svc, title)
	}
	assert.Equal(t, "The Alien", search(t, svc, "alien")[0])
	assert.Equal(t, "The Alien", search(t, svc, "the alien")[0])
	assert.Equal(t, "Pokémon", search(t, svc, "pokemon")[0])

	views, err := svc.Search(t.Context(), catalog.SearchQuery{Text: "alien"})
	assert.NoError(t, err)
	for i, v := range views {
		assert.Equal(t, i == 0, v.Exact, v.Item.Title)
	}
}

func TestSearchHouseholdIncludesWishes(t *testing.T) {
	svc, h := newService(t)
	cedar, err := svc.CreateHousehold(t.Context(), "Cedar")
	assert.NoError(t, err)
	_, err = svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: "Dune"}, nil,
		[]catalog.WantInput{{HouseholdID: h.ID}})
	assert.NoError(t, err)

	for id, want := range map[int64]int{h.ID: 1, cedar.ID: 0} {
		views, err := svc.Search(t.Context(), catalog.SearchQuery{HouseholdID: id})
		assert.NoError(t, err)
		assert.Equal(t, want, len(views))
	}
}

func TestSearchHidden(t *testing.T) {
	svc, h := newService(t)
	_, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: "Dune"},
		[]catalog.CopyInput{{HouseholdID: h.ID}}, nil)
	assert.NoError(t, err)
	addMovie(t, svc, "Dune: Part Two")
	addMovie(t, svc, "Alien")

	views, err := svc.Search(t.Context(), catalog.SearchQuery{Text: "dune", HouseholdID: h.ID, Hidden: true})
	assert.NoError(t, err)
	assert.Equal(t, 1, len(views))
	assert.Equal(t, "Dune: Part Two", views[0].Item.Title)
}

func TestIndexMissing(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "magpie.db")

	// Build the database as it was before 0007 reset the search index.
	before := fstest.MapFS{}
	names, err := fs.Glob(migrations.FS, "*.sql")
	assert.NoError(t, err)
	for _, name := range names {
		if name >= "0007" {
			continue
		}
		data, err := fs.ReadFile(migrations.FS, name)
		assert.NoError(t, err)
		before[name] = &fstest.MapFile{Data: data}
	}
	old, err := store.OpenFS(ctx, path, before)
	assert.NoError(t, err)
	for _, stmt := range []string{
		`INSERT INTO items (id, kind, title, sort_title) VALUES (1, 'movie', 'Spider-Man', 'Spider-Man')`,
		`INSERT INTO items (id, kind, title, sort_title, details) VALUES (2, 'music', 'Back in Black', 'Back in Black', '{"artist":"AC/DC"}')`,
		`INSERT INTO items_fts (rowid, text) VALUES (1, 'Spider-Man'), (2, 'Back in Black')`,
	} {
		_, err := old.ExecContext(ctx, stmt)
		assert.NoError(t, err, stmt)
	}
	assert.NoError(t, old.Close())

	database, err := store.Open(ctx, path)
	assert.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	svc := catalog.NewService(database, catalog.NewRegistry(movie.New(), music.New()))
	n, err := svc.IndexMissing(ctx)
	assert.NoError(t, err)
	assert.Equal(t, 2, n)
	assert.Equal(t, []string{"Spider-Man"}, search(t, svc, "spiderman"))
	assert.Equal(t, []string{"Back in Black"}, search(t, svc, "acdc"))

	n, err = svc.IndexMissing(ctx)
	assert.NoError(t, err)
	assert.Equal(t, 0, n)
}

func TestSearchAfterUpdate(t *testing.T) {
	svc, _ := newService(t)
	item := addMovie(t, svc, "Elouse Goes to School")
	_, err := svc.UpdateItem(t.Context(), item.ID, catalog.ItemInput{Kind: "movie", Title: "Eloise Goes to School"})
	assert.NoError(t, err)
	assert.Equal(t, []string{}, search(t, svc, "elouse"))
	assert.Equal(t, []string{"Eloise Goes to School"}, search(t, svc, "eloise"))
}

func TestSearchFilters(t *testing.T) {
	svc, h := newService(t)
	dan, err := svc.CreateHousehold(t.Context(), "Dan")
	assert.NoError(t, err)
	_, err = svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: "Rocky IV"},
		[]catalog.CopyInput{{HouseholdID: dan.ID, Format: "DVD"}}, nil)
	assert.NoError(t, err)
	_, err = svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "music", Title: "Romanza"},
		[]catalog.CopyInput{{HouseholdID: h.ID, Format: "CD"}}, nil)
	assert.NoError(t, err)

	views, err := svc.Search(t.Context(), catalog.SearchQuery{HouseholdID: dan.ID})
	assert.NoError(t, err)
	assert.Equal(t, 1, len(views))
	assert.Equal(t, "Rocky IV", views[0].Item.Title)

	views, err = svc.Search(t.Context(), catalog.SearchQuery{Kind: "music"})
	assert.NoError(t, err)
	assert.Equal(t, 1, len(views))
	assert.Equal(t, "Romanza", views[0].Item.Title)
}

func TestEnsureUser(t *testing.T) {
	svc, h := newService(t)
	u, err := svc.EnsureUser(t.Context(), "sub-1", "a@example.com", "kaleb")
	assert.NoError(t, err)
	assert.Zero(t, u.HouseholdID)

	assert.NoError(t, svc.SetUserHousehold(t.Context(), u.ID, h.ID))
	again, err := svc.EnsureUser(t.Context(), "sub-1", "b@example.com", "kaleb")
	assert.NoError(t, err)
	assert.Equal(t, u.ID, again.ID)
	assert.Equal(t, "b@example.com", again.Email)
	assert.Equal(t, h.ID, *again.HouseholdID)
}

func TestHouseholdNameRequired(t *testing.T) {
	svc, _ := newService(t)
	_, err := svc.CreateHousehold(t.Context(), " ")
	assert.Equal(t, "name", fieldOf(t, err))
	_, err = svc.CreateHousehold(t.Context(), "Kaleb & Sereina")
	assert.Equal(t, "name", fieldOf(t, err))
}

func TestEnsureUserConcurrentFirstRequests(t *testing.T) {
	svc, _ := newService(t)
	errs := make(chan error, 200)
	for range 200 {
		go func() {
			_, err := svc.EnsureUser(t.Context(), "sub-new", "", "new")
			errs <- err
		}()
	}
	for range 200 {
		assert.NoError(t, <-errs)
	}
}

func TestCreateItemStoresExternal(t *testing.T) {
	svc, _ := newService(t)
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{
		Kind: "tv", Title: "Game of Thrones", External: &catalog.ExternalRef{Provider: "tmdb", ID: "1399"},
	}, nil, nil)
	assert.NoError(t, err)

	got, err := svc.ItemByExternalID(t.Context(), "tmdb", "1399")
	assert.NoError(t, err)
	assert.Equal(t, item.ID, got.ID)
	_, err = svc.ItemByExternalID(t.Context(), "tmdb", "1")
	assert.IsError(t, err, catalog.ErrNotFound)
	_, err = svc.ItemByExternalID(t.Context(), "musicbrainz", "1399")
	assert.IsError(t, err, catalog.ErrNotFound)
}

func TestCreateItemReusesExternal(t *testing.T) {
	svc, h := newService(t)
	ref := &catalog.ExternalRef{Provider: "tmdb", ID: "movie/603"}
	first, err := svc.CreateItem(t.Context(), catalog.ItemInput{
		Kind: "movie", Title: "The Matrix", Notes: "Shared note", External: ref,
	}, []catalog.CopyInput{{HouseholdID: h.ID, Format: "DVD"}}, nil)
	assert.NoError(t, err)

	second, err := svc.CreateItem(t.Context(), catalog.ItemInput{
		Kind: "movie", Title: "Matrix, renamed", Notes: "Other note", External: ref,
	}, []catalog.CopyInput{{HouseholdID: h.ID, Format: "Blu-ray"}}, []catalog.WantInput{{HouseholdID: h.ID, Format: "4K"}})
	assert.NoError(t, err)
	assert.Equal(t, first, second)

	views, err := svc.Search(t.Context(), catalog.SearchQuery{})
	assert.NoError(t, err)
	assert.Equal(t, 1, len(views))
	assert.Equal(t, first, views[0].Item)
	assert.Equal(t, 2, len(views[0].Copies))
	assert.Equal(t, "Blu-ray", views[0].Copies[1].Format)
	assert.Equal(t, 1, len(views[0].Wants))
	assert.Equal(t, []string{}, search(t, svc, "renamed"))
}

func TestAddWantReturnsIdentical(t *testing.T) {
	svc, h := newService(t)
	other, err := svc.CreateHousehold(t.Context(), "Cedar")
	assert.NoError(t, err)
	base := catalog.WantInput{HouseholdID: h.ID, Format: "DVD", Note: "Box set", Details: json.RawMessage(`{"season":4}`)}
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "tv", Title: "Downton Abbey"}, nil,
		[]catalog.WantInput{base, base})
	assert.NoError(t, err)
	view, err := svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)
	assert.Equal(t, 1, len(view.Wants))

	for _, tt := range []struct {
		name string
		edit func(*catalog.WantInput)
		same bool
	}{
		{"identical", func(*catalog.WantInput) {}, true},
		{"note spacing", func(w *catalog.WantInput) { w.Note = " Box set " }, true},
		{"format", func(w *catalog.WantInput) { w.Format = "Blu-ray" }, false},
		{"note", func(w *catalog.WantInput) { w.Note = "" }, false},
		{"season", func(w *catalog.WantInput) { w.Details = json.RawMessage(`{"season":5}`) }, false},
		{"household", func(w *catalog.WantInput) { w.HouseholdID = other.ID }, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			in := base
			tt.edit(&in)
			got, err := svc.AddWant(t.Context(), item.ID, in)
			assert.NoError(t, err)
			assert.Equal(t, tt.same, got.ID == view.Wants[0].ID)
		})
	}
}

func TestDeleteItemRemovesExternal(t *testing.T) {
	svc, _ := newService(t)
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{
		Kind: "movie", Title: "The Matrix", External: &catalog.ExternalRef{Provider: "tmdb", ID: "603"},
	}, nil, nil)
	assert.NoError(t, err)
	assert.NoError(t, svc.DeleteItem(t.Context(), item.ID))
	_, err = svc.ItemByExternalID(t.Context(), "tmdb", "603")
	assert.IsError(t, err, catalog.ErrNotFound)
}

func TestEnsureHousehold(t *testing.T) {
	svc, _ := newService(t)
	ctx := t.Context()
	for _, tt := range []struct{ subject, email, name, want string }{
		{"sub-a", "alex@example.com", "Alex Smith", "Alex Smith"},
		{"sub-b", "alex@example.com", "Alex Smith", "Alex Smith 2"},
		{"sub-c", "alex@example.org", "", "alex"},
		{"sub-d", "", " ", "Household"},
		{"sub-e", "", "", "Household 2"},
	} {
		u, err := svc.EnsureUser(ctx, tt.subject, tt.email, tt.name)
		assert.NoError(t, err)
		first, err := svc.EnsureHousehold(ctx, u.ID)
		assert.NoError(t, err)
		assert.Equal(t, tt.want, first.Name)
		again, err := svc.EnsureHousehold(ctx, u.ID)
		assert.NoError(t, err)
		assert.Equal(t, first, again)
	}
	_, err := svc.EnsureHousehold(ctx, 999)
	assert.IsError(t, err, catalog.ErrNotFound)
}

func TestEnsureHouseholdConcurrentFirstRequests(t *testing.T) {
	svc, _ := newService(t)
	before, err := svc.Households(t.Context())
	assert.NoError(t, err)
	u, err := svc.EnsureUser(t.Context(), "sub-new", "", "New Person")
	assert.NoError(t, err)
	errs := make(chan error, 50)
	for range 50 {
		go func() {
			_, err := svc.EnsureHousehold(t.Context(), u.ID)
			errs <- err
		}()
	}
	for range 50 {
		assert.NoError(t, <-errs)
	}
	after, err := svc.Households(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, len(before)+1, len(after))
}

func TestUpdateItemRelink(t *testing.T) {
	svc, _ := newService(t)
	ctx := t.Context()
	taken, err := svc.CreateItem(ctx, catalog.ItemInput{
		Kind: "movie", Title: "The Matrix", External: &catalog.ExternalRef{Provider: "tmdb", ID: "movie/603"},
	}, nil, nil)
	assert.NoError(t, err)
	item, err := svc.CreateItem(ctx, catalog.ItemInput{
		Kind: "movie", Title: "The Firm", External: &catalog.ExternalRef{Provider: "tmdb", ID: "movie/1"},
	}, nil, nil)
	assert.NoError(t, err)

	for _, tt := range []struct {
		name   string
		relink *catalog.ExternalRef
		title  string // "" when the update should fail
		want   []catalog.ExternalRef
	}{
		{"left alone", nil, "Renamed", []catalog.ExternalRef{{Provider: "tmdb", ID: "movie/1"}}},
		{"replaced", &catalog.ExternalRef{Provider: "tmdb", ID: "movie/37233"}, "Replaced", []catalog.ExternalRef{{Provider: "tmdb", ID: "movie/37233"}}},
		{"same again", &catalog.ExternalRef{Provider: "tmdb", ID: "movie/37233"}, "Same", []catalog.ExternalRef{{Provider: "tmdb", ID: "movie/37233"}}},
		{"on another title", &catalog.ExternalRef{Provider: "tmdb", ID: "movie/603"}, "", []catalog.ExternalRef{{Provider: "tmdb", ID: "movie/37233"}}},
		{"removed", &catalog.ExternalRef{Provider: "tmdb"}, "Removed", []catalog.ExternalRef{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			before, err := svc.GetItem(ctx, item.ID)
			assert.NoError(t, err)
			title := tt.title
			if title == "" {
				title = "Not saved"
			}
			_, err = svc.UpdateItem(ctx, item.ID, catalog.ItemInput{Kind: "movie", Title: title, Relink: tt.relink})
			after, getErr := svc.GetItem(ctx, item.ID)
			assert.NoError(t, getErr)
			if tt.title == "" {
				var verr *catalog.ValidationError
				assert.True(t, errors.As(err, &verr))
				assert.Equal(t, "link", verr.Field)
				assert.Contains(t, verr.Message, "The Matrix")
				assert.Equal(t, before.Item.Title, after.Item.Title)
			} else {
				assert.NoError(t, err)
				assert.Equal(t, tt.title, after.Item.Title)
			}
			refs, err := svc.ExternalRefs(ctx, item.ID)
			assert.NoError(t, err)
			assert.Equal(t, tt.want, refs)
		})
	}
	held, err := svc.ItemByExternalID(ctx, "tmdb", "movie/603")
	assert.NoError(t, err)
	assert.Equal(t, taken.ID, held.ID)
}
