package catalog_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
)

func addUser(t *testing.T, svc *catalog.Service, subject string, collections ...catalog.Collection) catalog.User {
	t.Helper()
	u, err := svc.EnsureUser(t.Context(), subject, "", subject)
	assert.NoError(t, err)
	for _, c := range collections {
		assert.NoError(t, svc.SetMember(t.Context(), c.ID, u.ID, catalog.Editor))
	}
	return u
}

func saveMatch(t *testing.T, svc *catalog.Service, collectionID int64, ref string) catalog.Saved {
	t.Helper()
	saved, err := svc.Save(t.Context(), catalog.SaveInput{Item: catalog.ItemInput{
		CollectionID: collectionID, Title: "Jonah", External: &catalog.ExternalRef{Provider: "tmdb", ID: ref},
	}})
	assert.NoError(t, err)
	return saved
}

// access is a Movies collection that Alex can edit, Vic can view, and Dan
// isn't in.
type access struct {
	svc            *catalog.Service
	movies         catalog.Collection
	alex, dan, vic catalog.User
	saved          catalog.Saved // an item with a copy and a wish
	empty          catalog.Item
}

func newAccess(t *testing.T) access {
	t.Helper()
	svc, cols := newService(t)
	a := access{
		svc: svc, movies: cols["movie"],
		alex: addUser(t, svc, "alex", cols["movie"]), dan: addUser(t, svc, "dan", cols["tv"]),
		vic:   addUser(t, svc, "vic"),
		empty: addMovie(t, svc, "Empty"),
	}
	assert.NoError(t, svc.SetMember(t.Context(), a.movies.ID, a.vic.ID, catalog.Viewer))
	var err error
	a.saved, err = svc.Save(t.Context(), catalog.SaveInput{
		Item:   catalog.ItemInput{CollectionID: cols["movie"].ID, Title: "Gladiator"},
		Copies: []catalog.CopyInput{{Format: "DVD"}},
		Wants:  []catalog.WantInput{{Format: "4K"}},
	})
	assert.NoError(t, err)
	assert.NoError(t, svc.DismissUpgrade(t.Context(), a.saved.Item.ID, 1))
	return a
}

// state is everything in the catalog, for checking that nothing changed.
func (a access) state(t *testing.T) string {
	t.Helper()
	views, err := a.svc.Search(t.Context(), catalog.SearchQuery{})
	assert.NoError(t, err)
	dismissed, err := a.svc.DismissedUpgrades(t.Context())
	assert.NoError(t, err)
	return fmt.Sprintf("%+v %+v", views, dismissed)
}

func TestOnlyEditorsChangeACollection(t *testing.T) {
	writes := []struct {
		name string
		do   func(t *testing.T, a access, svc *catalog.Service) error
	}{
		{"save a new title", func(t *testing.T, a access, svc *catalog.Service) error {
			_, err := svc.Save(t.Context(), catalog.SaveInput{Item: catalog.ItemInput{CollectionID: a.movies.ID, Title: "New"}})
			return err
		}},
		{"save to the item", func(t *testing.T, a access, svc *catalog.Service) error {
			_, err := svc.Save(t.Context(), catalog.SaveInput{ItemID: a.saved.Item.ID, Copies: []catalog.CopyInput{{}}})
			return err
		}},
		{"add a copy", func(t *testing.T, a access, svc *catalog.Service) error {
			_, err := svc.AddCopy(t.Context(), a.saved.Item.ID, catalog.CopyInput{})
			return err
		}},
		{"add a wish", func(t *testing.T, a access, svc *catalog.Service) error {
			_, err := svc.AddWant(t.Context(), a.saved.Item.ID, catalog.WantInput{})
			return err
		}},
		{"update the item", func(t *testing.T, a access, svc *catalog.Service) error {
			_, err := svc.UpdateItem(t.Context(), a.saved.Item.ID, catalog.ItemInput{Title: "Renamed"})
			return err
		}},
		{"delete an unused item", func(t *testing.T, a access, svc *catalog.Service) error {
			return svc.DeleteUnusedItem(t.Context(), a.empty.ID)
		}},
		{"update a copy", func(t *testing.T, a access, svc *catalog.Service) error {
			_, err := svc.UpdateCopy(t.Context(), a.saved.Copies[0].ID, catalog.CopyInput{Notes: "Changed"})
			return err
		}},
		{"set ripped", func(t *testing.T, a access, svc *catalog.Service) error {
			return svc.SetRipped(t.Context(), a.saved.Copies[0].ID, true)
		}},
		{"delete a copy", func(t *testing.T, a access, svc *catalog.Service) error {
			return svc.DeleteCopy(t.Context(), a.saved.Copies[0].ID)
		}},
		{"update a wish", func(t *testing.T, a access, svc *catalog.Service) error {
			_, err := svc.UpdateWant(t.Context(), a.saved.Wants[0].ID, catalog.WantInput{Note: "Changed"})
			return err
		}},
		{"delete a wish", func(t *testing.T, a access, svc *catalog.Service) error {
			return svc.DeleteWant(t.Context(), a.saved.Wants[0].ID)
		}},
		{"dismiss an upgrade", func(t *testing.T, a access, svc *catalog.Service) error {
			return svc.DismissUpgrade(t.Context(), a.saved.Item.ID, 0)
		}},
		{"restore an upgrade", func(t *testing.T, a access, svc *catalog.Service) error {
			return svc.RestoreUpgrade(t.Context(), a.saved.Item.ID, 1)
		}},
		{"undo", func(t *testing.T, a access, svc *catalog.Service) error {
			return svc.Undo(t.Context(), a.saved)
		}},
	}
	for _, w := range writes {
		t.Run(w.name, func(t *testing.T) {
			a := newAccess(t)
			before := a.state(t)
			for _, id := range []int64{a.dan.ID, a.vic.ID, 0} {
				assert.IsError(t, w.do(t, a, a.svc.For(id)), catalog.ErrNotFound)
				assert.Equal(t, before, a.state(t))
			}
			assert.NoError(t, w.do(t, a, a.svc.For(a.alex.ID)))
			assert.NotEqual(t, before, a.state(t))
		})
	}
}

func TestOnlyMembersSeeACollection(t *testing.T) {
	ctx := t.Context()
	a := newAccess(t)
	match := saveMatch(t, a.svc, a.movies.ID, "movie/1").Item
	labels := func(svc *catalog.Service) []string {
		t.Helper()
		got, err := svc.Collections(ctx)
		assert.NoError(t, err)
		out := []string{}
		for _, c := range got {
			out = append(out, fmt.Sprintf("%s %t", c.Label, c.CanEdit))
		}
		return out
	}
	assert.Equal(t, []string{"Movies true"}, labels(a.svc.For(a.alex.ID)))
	assert.Equal(t, []string{"TV true"}, labels(a.svc.For(a.dan.ID)))
	assert.Equal(t, []string{}, labels(a.svc.For(0)))
	assert.Equal(t, []string{"Movies false"}, labels(a.svc.For(a.vic.ID)))
	assert.Equal(t, []string{"Movies true", "Music true", "Other true", "TV true"}, labels(a.svc))

	reads := map[string]func(svc *catalog.Service) error{
		"collection":    func(svc *catalog.Service) error { _, err := svc.Collection(ctx, a.movies.ID); return err },
		"in use":        func(svc *catalog.Service) error { _, err := svc.CollectionInUse(ctx, a.movies.ID); return err },
		"members":       func(svc *catalog.Service) error { _, err := svc.Members(ctx, a.movies.ID); return err },
		"item":          func(svc *catalog.Service) error { _, err := svc.GetItem(ctx, a.saved.Item.ID); return err },
		"copy":          func(svc *catalog.Service) error { _, err := svc.GetCopy(ctx, a.saved.Copies[0].ID); return err },
		"owned copy":    func(svc *catalog.Service) error { _, err := svc.OwnedCopy(ctx, a.saved.Copies[0].ID); return err },
		"wish":          func(svc *catalog.Service) error { _, err := svc.GetWant(ctx, a.saved.Wants[0].ID); return err },
		"external refs": func(svc *catalog.Service) error { _, err := svc.ExternalRefs(ctx, match.ID); return err },
		"match": func(svc *catalog.Service) error {
			_, err := svc.ItemByExternalID(ctx, a.movies.ID, "tmdb", "movie/1")
			return err
		},
		"starting format": func(svc *catalog.Service) error {
			_, _, err := svc.StartFormat(ctx, a.movies.ID, 0)
			return err
		},
	}
	for name, read := range reads {
		assert.NoError(t, read(a.svc.For(a.alex.ID)), name)
		assert.NoError(t, read(a.svc.For(a.vic.ID)), name)
		for _, id := range []int64{a.dan.ID, 0} {
			assert.IsError(t, read(a.svc.For(id)), catalog.ErrNotFound, name)
		}
	}

	// A viewer finds it, but not as one of theirs.
	for mine, want := range map[bool]int{false: 1, true: 0} {
		views, err := a.svc.For(a.vic.ID).Search(ctx, catalog.SearchQuery{Text: "gladiator", Mine: mine})
		assert.NoError(t, err)
		assert.Equal(t, want, len(views))
	}
	copies, err := a.svc.For(a.vic.ID).CopiesToRip(ctx, 0, 0)
	assert.NoError(t, err)
	assert.Equal(t, 0, len(copies))

	// Lists leave it out, whatever they're asked for.
	for _, q := range []catalog.SearchQuery{
		{}, {Text: "gladiator"}, {CollectionID: a.movies.ID}, {Show: catalog.ShowOwned}, {Show: catalog.ShowWishlist},
		{Text: "gladiator", CollectionID: a.movies.ID, Hidden: true}, {Text: "gladiator", Mine: true, Hidden: true},
	} {
		views, err := a.svc.For(a.dan.ID).Search(ctx, q)
		assert.NoError(t, err)
		assert.Equal(t, 0, len(views), "%+v", q)
	}
	res, err := a.svc.For(a.dan.ID).Browse(ctx, catalog.SearchQuery{Text: "gladiator", Show: catalog.ShowOwned})
	assert.NoError(t, err)
	assert.Equal(t, 0, len(res.Items)+len(res.Hidden))
	held, err := a.svc.For(a.dan.ID).ItemsByExternalIDs(ctx, a.movies.ID, "tmdb", []string{"movie/1"})
	assert.NoError(t, err)
	assert.Equal(t, 0, len(held))
	dismissed, err := a.svc.For(a.dan.ID).DismissedUpgrades(ctx)
	assert.NoError(t, err)
	assert.Equal(t, 0, len(dismissed))
}

func TestCollectionLabels(t *testing.T) {
	ctx := t.Context()
	svc, _ := newService(t) // operators' collections, which nobody is in
	alex, dan := addUser(t, svc, "Alex"), addUser(t, svc, "Dan")
	labels := func(u catalog.User) []string {
		t.Helper()
		got, err := svc.For(u.ID).Collections(ctx)
		assert.NoError(t, err)
		out := []string{}
		for _, c := range got {
			out = append(out, c.Label)
		}
		return out
	}
	create := func(u catalog.User, name string) catalog.Collection {
		t.Helper()
		c, err := svc.For(u.ID).CreateCollection(ctx, name, "movie")
		assert.NoError(t, err)
		return c
	}

	// Someone else's name can be used, and doesn't show.
	movies := create(alex, "Movies")
	shared := create(dan, "movies")
	create(dan, "Westerns")
	assert.Equal(t, []string{"Movies"}, labels(alex))

	// Once both are in view, they say who can edit them.
	assert.NoError(t, svc.SetMember(ctx, shared.ID, alex.ID, catalog.Viewer))
	assert.Equal(t, []string{"Movies (you)", "movies (Dan)"}, labels(alex))
	assert.Equal(t, []string{"movies", "Westerns"}, labels(dan))
	// That works for two people sharing with each other.
	assert.NoError(t, svc.For(alex.ID).SetMember(ctx, movies.ID, dan.ID, catalog.Viewer))
	assert.Equal(t, []string{"Movies (you)", "movies (Dan)"}, labels(alex))
	assert.Equal(t, []string{"Movies (Alex)", "movies (you)", "Westerns"}, labels(dan))

	// With the same editors, only the ID is left.
	assert.NoError(t, svc.SetMember(ctx, shared.ID, alex.ID, catalog.Editor))
	another := addCollection(t, svc, "Movies", "movie")
	assert.NoError(t, svc.SetMember(ctx, another.ID, alex.ID, catalog.Editor))
	assert.NoError(t, svc.SetMember(ctx, another.ID, dan.ID, catalog.Editor))
	assert.Equal(t, []string{
		"Movies (you)", fmt.Sprintf("movies (you, Dan) #%d", shared.ID), fmt.Sprintf("Movies (you, Dan) #%d", another.ID),
	}, labels(alex))
}

func TestSearchMine(t *testing.T) {
	a := newAccess(t)
	collections, err := a.svc.Collections(t.Context())
	assert.NoError(t, err)
	for _, c := range collections {
		if c.Name == "TV" {
			_, err := a.svc.CreateItem(t.Context(), catalog.ItemInput{CollectionID: c.ID, Title: "Columbo"}, nil, nil)
			assert.NoError(t, err)
		}
	}
	search := func(userID int64, q catalog.SearchQuery) []string {
		t.Helper()
		views, err := a.svc.For(userID).Search(t.Context(), q)
		assert.NoError(t, err)
		titles := []string{}
		for _, v := range views {
			titles = append(titles, v.Item.Title)
		}
		return titles
	}
	assert.Equal(t, []string{"Columbo"}, search(a.dan.ID, catalog.SearchQuery{Mine: true}))
	assert.Equal(t, []string{}, search(addUser(t, a.svc, "new").ID, catalog.SearchQuery{Mine: true}))
}

func TestSameMatchInTwoCollections(t *testing.T) {
	svc, cols := newService(t)
	movies, veggie := cols["movie"], addCollection(t, svc, "VeggieTales", "movie")
	first := saveMatch(t, svc, movies.ID, "movie/1")
	second := saveMatch(t, svc, veggie.ID, "movie/1")
	assert.True(t, second.Created)
	assert.NotEqual(t, first.Item.ID, second.Item.ID)
	again := saveMatch(t, svc, movies.ID, "movie/1")
	assert.False(t, again.Created)
	assert.Equal(t, first.Item.ID, again.Item.ID)

	for _, id := range []int64{first.Item.ID, second.Item.ID} {
		_, err := svc.AddWant(t.Context(), id, catalog.WantInput{Format: "DVD"})
		assert.NoError(t, err)
	}
	_, err := svc.AddCopy(t.Context(), first.Item.ID, catalog.CopyInput{Format: "DVD"})
	assert.NoError(t, err)
	assert.Equal(t, []string{}, wishes(t, svc, first.Item.ID))
	assert.Equal(t, []string{"DVD"}, wishes(t, svc, second.Item.ID))
}

func TestMoveItems(t *testing.T) {
	ctx := t.Context()
	svc, cols := newService(t)
	movies, veggie := cols["movie"], addCollection(t, svc, "VeggieTales", "movie")
	collectionOf := func(itemID int64) string {
		t.Helper()
		view, err := svc.GetItem(ctx, itemID)
		assert.NoError(t, err)
		return view.Collection.Name
	}
	jonah := saveMatch(t, svc, movies.ID, "movie/1").Item
	_, err := svc.Save(ctx, catalog.SaveInput{
		ItemID: jonah.ID, Copies: []catalog.CopyInput{{Format: "DVD"}}, Wants: []catalog.WantInput{{Format: "4K"}},
	})
	assert.NoError(t, err)
	abe := addMovie(t, svc, "Abe and the Amazing Promise")

	assert.NoError(t, svc.MoveItems(ctx, veggie.ID, []int64{jonah.ID, abe.ID}))
	assert.Equal(t, "VeggieTales", collectionOf(jonah.ID))
	assert.Equal(t, "VeggieTales", collectionOf(abe.ID))
	view, err := svc.GetItem(ctx, jonah.ID)
	assert.NoError(t, err)
	assert.Equal(t, 1, len(view.Copies))
	assert.Equal(t, 1, len(view.Wants))
	held, err := svc.ItemByExternalID(ctx, veggie.ID, "tmdb", "movie/1")
	assert.NoError(t, err)
	assert.Equal(t, jonah.ID, held.ID)

	alien := addMovie(t, svc, "Alien")
	columbo, err := svc.CreateItem(ctx, catalog.ItemInput{CollectionID: cols["tv"].ID, Title: "Columbo"}, nil, nil)
	assert.NoError(t, err)
	assert.Equal(t, "kind", fieldOf(t, svc.MoveItems(ctx, veggie.ID, []int64{alien.ID, columbo.ID})))
	assert.Equal(t, "Movies", collectionOf(alien.ID))

	duplicate := saveMatch(t, svc, movies.ID, "movie/1").Item
	err = svc.MoveItems(ctx, veggie.ID, []int64{alien.ID, duplicate.ID})
	assert.Equal(t, "item", fieldOf(t, err))
	assert.Contains(t, err.Error(), "Jonah")
	assert.Equal(t, "Movies", collectionOf(alien.ID))
	assert.Equal(t, "Movies", collectionOf(duplicate.ID))

	assert.IsError(t, svc.MoveItems(ctx, veggie.ID, []int64{alien.ID, 999}), catalog.ErrNotFound)
	assert.Equal(t, "Movies", collectionOf(alien.ID))
	assert.Equal(t, "collection", fieldOf(t, svc.MoveItems(ctx, 999, []int64{alien.ID})))
}

func TestCollectionNames(t *testing.T) {
	ctx := t.Context()
	operator, cols := newService(t)
	svc := operator.For(addUser(t, operator, "alex", cols["movie"], cols["tv"]).ID)
	for _, name := range []string{"", " ", "movies"} {
		_, err := svc.CreateCollection(ctx, name, "movie")
		assert.Equal(t, "name", fieldOf(t, err), name)
		assert.Equal(t, "name", fieldOf(t, svc.UpdateCollection(ctx, cols["tv"].ID, name, "")), name)
	}
	_, err := svc.CreateCollection(ctx, "Books", "book")
	assert.Equal(t, "kind", fieldOf(t, err))

	assert.NoError(t, svc.UpdateCollection(ctx, cols["movie"].ID, " MOVIES ", ""))
	c, err := svc.Collection(ctx, cols["movie"].ID)
	assert.NoError(t, err)
	assert.Equal(t, "MOVIES", c.Name)

	// One they aren't in doesn't count, and operators can use any name.
	_, err = svc.CreateCollection(ctx, "Music", "music")
	assert.NoError(t, err)
	_, err = operator.CreateCollection(ctx, "Movies", "movie")
	assert.NoError(t, err)
	assert.Equal(t, "collection", fieldOf(t, operator.UpdateCollection(ctx, 999, "New", "")))
}

func TestEditorsManageCollections(t *testing.T) {
	ctx := t.Context()
	a := newAccess(t)
	alex, dan := a.svc.For(a.alex.ID), a.svc.For(a.dan.ID)

	// Whoever creates one is its first editor.
	made, err := dan.CreateCollection(ctx, "Shelf", "movie")
	assert.NoError(t, err)
	assert.True(t, made.CanEdit)
	members, err := a.svc.Members(ctx, made.ID)
	assert.NoError(t, err)
	assert.Equal(t, []catalog.Member{{User: a.dan, Role: catalog.Editor}}, members)
	_, err = a.svc.For(0).CreateCollection(ctx, "Nobody's", "movie")
	assert.Error(t, err)

	get := func(id int64) catalog.Collection {
		t.Helper()
		c, err := a.svc.Collection(ctx, id)
		assert.NoError(t, err)
		return c
	}
	before := get(made.ID)
	assert.NoError(t, dan.SetMember(ctx, made.ID, a.vic.ID, catalog.Viewer))
	for _, svc := range []*catalog.Service{alex, a.svc.For(a.vic.ID), a.svc.For(0)} {
		assert.IsError(t, svc.UpdateCollection(ctx, made.ID, "Mine", "tv"), catalog.ErrNotFound)
		assert.IsError(t, svc.DeleteCollection(ctx, made.ID), catalog.ErrNotFound)
	}
	assert.Equal(t, before, get(made.ID))

	// An empty one can change kind, and one with items only its name.
	assert.NoError(t, dan.UpdateCollection(ctx, made.ID, "Dan's TV", "tv"))
	assert.Equal(t, "tv", get(made.ID).Kind)
	assert.Equal(t, "kind", fieldOf(t, dan.UpdateCollection(ctx, made.ID, "Dan's TV", "book")))
	assert.NoError(t, alex.UpdateCollection(ctx, a.movies.ID, "Films", "movie"))
	assert.Equal(t, "kind", fieldOf(t, alex.UpdateCollection(ctx, a.movies.ID, "Shows", "tv")))
	assert.Equal(t, "Films", get(a.movies.ID).Name)
	assert.IsError(t, alex.DeleteCollection(ctx, a.movies.ID), catalog.ErrInUse)

	assert.NoError(t, dan.DeleteCollection(ctx, made.ID))
	_, err = a.svc.Collection(ctx, made.ID)
	assert.IsError(t, err, catalog.ErrNotFound)
}

func TestMembers(t *testing.T) {
	ctx := t.Context()
	svc, cols := newService(t)
	movies := cols["movie"]
	u := addUser(t, svc, "alex", movies)
	assert.NoError(t, svc.SetMember(ctx, movies.ID, u.ID, catalog.Editor)) // already one
	members, err := svc.Members(ctx, movies.ID)
	assert.NoError(t, err)
	assert.Equal(t, []catalog.Member{{User: u, Role: catalog.Editor}}, members)
	assert.NoError(t, svc.SetMember(ctx, movies.ID, u.ID, catalog.Viewer))
	members, err = svc.Members(ctx, movies.ID)
	assert.NoError(t, err)
	assert.Equal(t, []catalog.Member{{User: u, Role: catalog.Viewer}}, members)

	assert.Equal(t, "collection", fieldOf(t, svc.SetMember(ctx, 999, u.ID, catalog.Editor)))
	assert.Equal(t, "user", fieldOf(t, svc.SetMember(ctx, movies.ID, 999, catalog.Editor)))
	for _, role := range []catalog.Role{"", "owner"} {
		assert.Equal(t, "role", fieldOf(t, svc.SetMember(ctx, movies.ID, u.ID, role)))
	}

	assert.NoError(t, svc.RemoveMember(ctx, movies.ID, u.ID))
	assert.Equal(t, "user", fieldOf(t, svc.RemoveMember(ctx, movies.ID, u.ID)))
	members, err = svc.Members(ctx, movies.ID)
	assert.NoError(t, err)
	assert.Equal(t, 0, len(members))
}

func TestEditorsManageMembers(t *testing.T) {
	ctx := t.Context()
	a := newAccess(t)
	alex, dan, vic := a.svc.For(a.alex.ID), a.svc.For(a.dan.ID), a.svc.For(a.vic.ID)
	members := func() string {
		t.Helper()
		members, err := a.svc.Members(ctx, a.movies.ID)
		assert.NoError(t, err)
		var out []string
		for _, m := range members {
			out = append(out, m.DisplayName()+" "+string(m.Role))
		}
		return strings.Join(out, ", ")
	}

	// Viewers can't even promote themselves.
	for _, svc := range []*catalog.Service{dan, vic, a.svc.For(0)} {
		for _, id := range []int64{a.dan.ID, a.vic.ID} {
			assert.IsError(t, svc.SetMember(ctx, a.movies.ID, id, catalog.Editor), catalog.ErrNotFound)
		}
		assert.IsError(t, svc.RemoveMember(ctx, a.movies.ID, a.alex.ID), catalog.ErrNotFound)
	}
	assert.Equal(t, "alex editor, vic viewer", members())

	// The last editor stays one, however many viewers there are.
	assert.Equal(t, "user", fieldOf(t, alex.RemoveMember(ctx, a.movies.ID, a.alex.ID)))
	assert.Equal(t, "user", fieldOf(t, alex.SetMember(ctx, a.movies.ID, a.alex.ID, catalog.Viewer)))
	assert.NoError(t, alex.SetMember(ctx, a.movies.ID, a.dan.ID, catalog.Editor))
	assert.NoError(t, dan.SetMember(ctx, a.movies.ID, a.alex.ID, catalog.Viewer))
	assert.Equal(t, "alex viewer, dan editor, vic viewer", members())
	assert.IsError(t, alex.SetMember(ctx, a.movies.ID, a.alex.ID, catalog.Editor), catalog.ErrNotFound)

	// Anyone else can leave.
	assert.NoError(t, vic.RemoveMember(ctx, a.movies.ID, a.vic.ID))
	assert.NoError(t, dan.RemoveMember(ctx, a.movies.ID, a.alex.ID))
	assert.Equal(t, "dan editor", members())

	// Operators can do without an editor.
	assert.NoError(t, a.svc.SetMember(ctx, a.movies.ID, a.dan.ID, catalog.Viewer))
	assert.NoError(t, dan.RemoveMember(ctx, a.movies.ID, a.dan.ID))
	assert.Equal(t, "", members())
}
