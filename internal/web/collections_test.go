package web_test

import (
	"encoding/json"
	"html"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/movie"
	"github.com/belak/magpie/internal/kind/music"
)

func TestAddAsksForCollection(t *testing.T) {
	srv, svc := movieServer(t, fakeGladiators{})
	dans := addCollection(t, svc, "Dan's Movies", "movie", "sub-dan")
	for _, path := range []string{
		"/items/new?title=Rocky+IV", "/items/new?lookup=Rocky+IV", "/items/new?kind=music&title=Rocky+IV",
		"/items/new/setup?kind=movie&title=Rocky+IV",
	} {
		rec := get(srv, path, kaleb)
		assert.Equal(t, http.StatusOK, rec.Code, path)
		body := rec.Body.String()
		assertInOrder(t, body, "Add to",
			`href="/items/new?collection=1&amp;title=Rocky+IV"`, "Movies",
			`href="/items/new?collection=3&amp;title=Rocky+IV"`, "Music",
			`href="/items/new?collection=4&amp;title=Rocky+IV"`, "Other",
			`href="/items/new?collection=2&amp;title=Rocky+IV"`, "TV")
		assert.NotContains(t, body, "collection="+itoa(dans.ID))
	}

	// An open search box can't show the choices, so it goes to the page.
	rec := getHTMX(srv, "/items/new?kind=movie&lookup=Rocky+IV", kaleb)
	assert.Equal(t, "/items/new?title=Rocky+IV", rec.Header().Get("HX-Redirect"))

	// In only one collection, there's nothing to ask.
	body := get(srv, "/items/new?title=Gladiator", "sub-dan").Body.String()
	assert.Contains(t, body, `name="collection" value="`+itoa(dans.ID)+`"`)
	assert.Contains(t, body, `name="lookup" value="Gladiator"`)

	body = get(srv, "/items/new?title=Gladiator", "sub-new").Body.String()
	assert.Contains(t, body, "You can't edit any collections yet. Create one, or ask an editor of one to add you.")
	assert.NotContains(t, body, "collection=")
}

func TestAddKnowsKind(t *testing.T) {
	srv, svc := newTestServerWithLookups(t, map[string]catalog.Lookup{"music": music.NewLookup(nil)})
	addCollections(t, svc, kaleb)
	assert.Contains(t, get(srv, "/items/new?collection=3", kaleb).Body.String(), "Find it on MusicBrainz")
	rec := get(srv, "/items/new?collection=4", kaleb)
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/items/new/setup?collection=4", rec.Header().Get("Location"))
}

func TestStaleSetupPage(t *testing.T) {
	srv, svc := movieServer(t, fakeGladiators{})
	addCollection(t, svc, "Dan's Movies", "movie", "sub-dan")
	for _, subject := range []string{kaleb, "sub-dan"} {
		rec := postForm(srv, "/items/new/setup", subject, url.Values{
			"kind": {"movie"}, "title": {"The Firm"}, "save": {"copy"},
		})
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Contains(t, rec.Body.String(), "Choose a collection to add to.")
	}
	noItems(t, svc)
}

func TestSetupChecksMembership(t *testing.T) {
	srv, svc := movieServer(t, fakeGladiators{})
	dans := addCollection(t, svc, "Dan's Movies", "movie", "sub-dan")
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{CollectionID: dans.ID, Title: "Heat"}, nil, nil)
	assert.NoError(t, err)

	for _, form := range []url.Values{
		{"collection": {itoa(dans.ID)}, "title": {"The Firm"}},
		{"collection": {"99"}, "title": {"The Firm"}},
		{"collection": {"x"}, "title": {"The Firm"}},
		{"item": {itoa(item.ID)}},
		{"item": {itoa(item.ID)}, "collection": {"1"}},
	} {
		assert.Equal(t, http.StatusNotFound, get(srv, "/items/new/setup?"+form.Encode(), kaleb).Code, form.Encode())
		for _, button := range []string{"copy", "wish"} {
			form.Set("save", button)
			assert.Equal(t, http.StatusNotFound, postForm(srv, "/items/new/setup", kaleb, form).Code, form.Encode())
		}
	}
	assert.Equal(t, http.StatusNotFound, get(srv, "/items/new?collection="+itoa(dans.ID), kaleb).Code)
	view := onlyItem(t, svc)
	assert.Equal(t, 0, len(view.Copies)+len(view.Wants))

	// An item decides the collection, whatever the form says.
	rec := postForm(srv, "/items/new/setup", "sub-dan", url.Values{"item": {itoa(item.ID)}, "collection": {"1"}, "save": {"copy"}})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, 1, len(onlyItem(t, svc).Copies))
}

func TestSetupLooksInOneCollection(t *testing.T) {
	srv, svc := newTestServerWithLookups(t, map[string]catalog.Lookup{"movie": movie.NewLookup(fakeGladiators{})})
	addCollections(t, svc, kaleb)
	veggie := addCollection(t, svc, "VeggieTales", "movie", kaleb)
	_, err := svc.CreateItem(t.Context(), catalog.ItemInput{
		CollectionID: veggie.ID, Title: "Gladiator", External: &catalog.ExternalRef{Provider: "tmdb", ID: "movie/98"},
	}, nil, nil)
	assert.NoError(t, err)

	for _, tt := range []struct {
		collection int64
		found      bool
	}{{moviesID, false}, {veggie.ID, true}} {
		in := "collection=" + itoa(tt.collection)
		for _, path := range []string{"/items/new?" + in + "&lookup=gladiator", "/items/new/setup?" + in + "&pick=tmdb:movie/98"} {
			assert.Equal(t, tt.found, strings.Contains(get(srv, path, kaleb).Body.String(), "Already in Magpie"), path)
		}
	}
	page := get(srv, "/items/new/setup?collection=1&title=Gladiator", kaleb).Body.String()
	assert.Contains(t, page, "Adding to Movies")

	form := url.Values{"collection": {itoa(veggie.ID)}, "title": {"Gladiator"}, "save": {"copy"}}
	rec := postForm(srv, "/items/new/setup", kaleb, form)
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Contains(t, rec.Body.String(), "is in VeggieTales.")
	form.Set("collection", "1")
	assert.Equal(t, http.StatusSeeOther, postForm(srv, "/items/new/setup", kaleb, form).Code)
}

func TestUndoAfterLeaving(t *testing.T) {
	srv, svc := movieServer(t, fakeGladiators{})
	next, _ := save(t, srv, pickSequel, "copy", nil)
	users, err := svc.Users(t.Context())
	assert.NoError(t, err)
	assert.NoError(t, svc.RemoveMember(t.Context(), moviesID, users[0].ID))

	id := url.Values{"saved": {strings.TrimPrefix(next, "/?saved=")}}
	rec := postForm(srv, "/items/new/undo", kaleb, id)
	assert.Equal(t, "/?expired=1", rec.Header().Get("Location"))
	assert.Equal(t, 1, len(onlyItem(t, svc).Copies))
}

func TestUndoIsYours(t *testing.T) {
	srv, svc := movieServer(t, fakeGladiators{})
	addMember(t, svc, moviesID, "sub-dan")
	next, _ := save(t, srv, pickSequel, "copy", nil)
	id := url.Values{"saved": {strings.TrimPrefix(next, "/?saved=")}}
	rec := postForm(srv, "/items/new/undo", "sub-dan", id)
	assert.Equal(t, "/?expired=1", rec.Header().Get("Location"))
	assert.Equal(t, 1, len(onlyItem(t, svc).Copies))
}

// dansServer has Kaleb in Movies and TV, and a collection of Dan's.
func dansServer(t *testing.T) (srv http.Handler, svc *catalog.Service, movies, shows, dans int64) {
	t.Helper()
	srv, svc = newTestServer(t)
	movies = addCollection(t, svc, "Movies", "movie", kaleb).ID
	shows = addCollection(t, svc, "TV", "tv", kaleb).ID
	dans = addCollection(t, svc, "Dan's Movies", "movie", "sub-dan").ID
	return srv, svc, movies, shows, dans
}

func addItem(t *testing.T, svc *catalog.Service, collectionID int64, title string, copies []catalog.CopyInput, wants []catalog.WantInput) catalog.Item {
	t.Helper()
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{CollectionID: collectionID, Title: title}, copies, wants)
	assert.NoError(t, err)
	return item
}

// text is a page with its entities decoded.
func text(srv http.Handler, path, subject string) string {
	return html.UnescapeString(get(srv, path, subject).Body.String())
}

func TestHomeCollectionFilter(t *testing.T) {
	srv, svc, movies, shows, dans := dansServer(t)
	addItem(t, svc, movies, "Alien", nil, nil)
	addItem(t, svc, shows, "Columbo", nil, nil)
	addItem(t, svc, dans, "Dune", nil, nil)
	lists := func(path, subject string) string {
		t.Helper()
		body := get(srv, path, subject).Body.String()
		var out []string
		for _, title := range []string{"Alien", "Columbo", "Dune"} {
			if strings.Contains(body, `<strong class="row-main">`+title+`</strong>`) {
				out = append(out, title)
			}
		}
		return strings.Join(out, " ")
	}
	for query, want := range map[string]string{
		"": "Alien Columbo", "?collection=99": "Alien Columbo", "?collection=x": "Alien Columbo",
		"?collection=" + itoa(shows): "Columbo",
		// Someone else's is the same as one that doesn't exist.
		"?collection=" + itoa(dans): "Alien Columbo",
	} {
		assert.Equal(t, want, lists("/"+query, kaleb), query)
	}
	assert.Equal(t, "", lists("/", "sub-new"))

	body := text(srv, "/?collection="+itoa(shows), kaleb)
	assertInOrder(t, body, `<option value="">All collections</option>`, ">Movies</option>",
		`<option value="`+itoa(shows)+`" selected>TV</option>`)
	assert.NotContains(t, body, "Dan's Movies")
	assert.NotContains(t, body, "<optgroup")

	// One to look at is listed with the rest, in its own group.
	setMember(t, svc, dans, kaleb, catalog.Viewer)
	assert.Equal(t, "Alien Columbo Dune", lists("/", kaleb))
	assert.Equal(t, "Dune", lists("/?collection="+itoa(dans), kaleb))
	assertInOrder(t, text(srv, "/?collection="+itoa(dans), kaleb), `<optgroup label="Yours">`, ">TV</option>",
		`<optgroup label="View only">`, `<option value="`+itoa(dans)+`" selected>Dan's Movies</option>`)
	setMember(t, svc, dans, "sub-new", catalog.Viewer)
	assert.Equal(t, "Dune", lists("/", "sub-new"))
	assert.NotContains(t, text(srv, "/", "sub-new"), `label="Yours"`)
}

func TestCollectionsWithTheSameName(t *testing.T) {
	srv, svc, movies, _, _ := dansServer(t)
	rec := postForm(srv, "/collections", "sub-dan", url.Values{"name": {"Movies"}, "kind": {"movie"}})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Contains(t, text(srv, "/collections", kaleb), ">Movies</a>")

	_, err := svc.EnsureUser(t.Context(), "sub-dan", "", "Dan")
	assert.NoError(t, err)
	collections, err := svc.Collections(t.Context())
	assert.NoError(t, err)
	both := collections[len(collections)-1]
	for _, c := range collections {
		if c.Name == "Movies" && c.ID != movies {
			both = c
		}
	}
	addMember(t, svc, both.ID, kaleb)
	item := addItem(t, svc, both.ID, "Alien", nil, nil)
	for _, path := range []string{"/", "/collections", "/items/new", "/wishlist", "/items/new/setup?title=Heat&collection=" + itoa(movies)} {
		body := text(srv, path, kaleb)
		assert.Contains(t, body, "Movies (you)<", path)
		assert.Contains(t, body, "Movies (you, Dan)<", path)
	}
	assert.Contains(t, text(srv, "/items/"+itoa(item.ID), kaleb), ">Movies (you, Dan)</a>")
}

func TestSearchListsWhatFiltersHide(t *testing.T) {
	srv, svc, movies, shows, dans := dansServer(t)
	addItem(t, svc, movies, "Alien", []catalog.CopyInput{{Format: "DVD"}}, nil)
	addItem(t, svc, shows, "Columbo", nil, nil)
	addItem(t, svc, dans, "Dune", []catalog.CopyInput{{Format: "DVD"}}, nil)

	in := "/?collection=" + itoa(movies) + "&q="
	assertInOrder(t, text(srv, in+"columbo", kaleb), "Hidden by your filters", "Columbo", ">In TV</div>")
	assert.Contains(t, html.UnescapeString(getHTMX(srv, in+"columbo", kaleb).Body.String()), "Nothing matches these filters. 1 hidden by your filters.")
	for _, tt := range []struct{ query, reason string }{
		{"alien&show=wishlist", "Not on the wishlist"},
		{"alien&show=unowned", "Owned"},
		{"columbo&show=wishlist", "In TV"},
	} {
		body := text(srv, in+tt.query, kaleb)
		assertInOrder(t, body, "Hidden by your filters", ">"+tt.reason+"</div>")
	}
	body := text(srv, "/?collection="+itoa(shows)+"&q=columbo&show=owned", kaleb)
	assertInOrder(t, body, "Hidden by your filters", ">Not owned</div>")
	assert.Equal(t, 1, strings.Count(body, ">Not owned</div>"))
	assert.NotContains(t, text(srv, "/?q=alien", kaleb), "Hidden by your filters")

	// Someone else's title doesn't show up, or count as hidden.
	for _, path := range []string{"/?q=dune", in + "dune", "/?q=dune&show=wishlist"} {
		body := text(srv, path, kaleb)
		assert.NotContains(t, body, "Dune", path)
		assert.NotContains(t, body, "Hidden by your filters", path)
	}

	for i := range 11 {
		addItem(t, svc, shows, "Solaris "+itoa(int64(i)), nil, nil)
	}
	body = text(srv, in+"solaris", kaleb)
	assert.Equal(t, 10, strings.Count(body, ">In TV</div>"))
	assert.Contains(t, body, `href="/?q=solaris">Clear filters to see more.</a>`)
}

func TestResultLines(t *testing.T) {
	srv, svc, movies, _, dans := dansServer(t)
	setMember(t, svc, dans, kaleb, catalog.Viewer)
	others := addCollection(t, svc, "Other", "other", kaleb).ID
	dvd, wish := []catalog.CopyInput{{Format: "DVD"}}, []catalog.WantInput{{Format: "4K"}}
	addItem(t, svc, movies, "Alien", dvd, wish)
	dansOther := addCollection(t, svc, "Dan's Other", "other", "sub-dan").ID
	setMember(t, svc, dansOther, kaleb, catalog.Viewer)
	addItem(t, svc, dans, "Dune", dvd, wish)
	addItem(t, svc, dansOther, "Screen", nil, []catalog.WantInput{{}})
	addItem(t, svc, others, "Projector", nil, []catalog.WantInput{{}})
	for title, lines := range map[string][]string{
		"Alien":     {">Yours: DVD, not ripped</div>", ">You want: 4K</div>"},
		"Dune":      {">Dan's Movies: DVD</div>", ">Dan's Movies wants: 4K</div>"},
		"Screen":    {">Not owned</div>", ">On the wishlist in Dan's Other</div>"},
		"Projector": {">Not owned</div>", ">On your wishlist</div>"},
	} {
		assertInOrder(t, text(srv, "/?q="+title, kaleb), lines...)
	}
}

func TestSearchAddRow(t *testing.T) {
	srv, svc, movies, shows, dans := dansServer(t)
	setMember(t, svc, dans, kaleb, catalog.Viewer)
	link := func(id int64) string { return `href="/items/new?collection=` + itoa(id) + `&title=Rocky+IV"` }
	for _, query := range []string{"", "&collection=" + itoa(dans)} {
		body := text(srv, "/?q=Rocky+IV"+query, kaleb)
		assertInOrder(t, body, "Add “Rocky IV” to", link(movies), ">Movies</a>", link(shows), ">TV</a>")
		assert.NotContains(t, body, link(dans))
	}
	body := text(srv, "/?q=Rocky+IV&collection="+itoa(movies), kaleb)
	assertInOrder(t, body, link(movies), "Add “Rocky IV” to Movies")
	assert.NotContains(t, body, link(shows))

	// Dan has only one to choose from.
	assertInOrder(t, text(srv, "/?q=Rocky+IV", "sub-dan"), link(dans), "Add “Rocky IV” to Dan's Movies")
	assert.NotContains(t, text(srv, "/?q=Rocky+IV", "sub-new"), "Add “")
}

func TestToolsCoverYourCollections(t *testing.T) {
	srv, svc, movies, shows, dans := dansServer(t)
	setMember(t, svc, dans, "sub-new", catalog.Viewer)
	veggie := addCollection(t, svc, "VeggieTales", "movie", kaleb).ID
	others := addCollection(t, svc, "Other", "other", kaleb).ID
	tapes := []catalog.CopyInput{{Format: "VHS"}, {Format: "VHS"}}
	for id, title := range map[int64]string{movies: "Alien", veggie: "Rack", dans: "Dune"} {
		addItem(t, svc, id, title, tapes, nil)
		addItem(t, svc, id, title+" Wish", nil, []catalog.WantInput{{}})
	}
	dansTV := addCollection(t, svc, "Dan's TV", "tv", "sub-dan").ID
	for id, title := range map[int64]string{shows: "Columbo", dansTV: "Monk"} {
		_, err := svc.CreateItem(t.Context(), catalog.ItemInput{
			CollectionID: id, Title: title, Details: json.RawMessage(`{"seasons":[1,2]}`),
		}, []catalog.CopyInput{{Format: "Blu-ray", Details: tvSeason(1)}}, nil)
		assert.NoError(t, err)
	}

	for path, tt := range map[string]struct {
		titles []string
		empty  string
	}{
		"/rip-needed":      {[]string{"Alien", "Rack", "Columbo"}, "No copies to rip."},
		"/upgrades":        {[]string{"Alien", "Rack"}, "No upgrade suggestions."},
		"/duplicates":      {[]string{"Alien", "Rack"}, "No duplicates in the same format."},
		"/missing-seasons": {[]string{"Columbo"}, "No missing seasons."},
		"/wishlist":        {[]string{"Alien Wish", "Rack Wish"}, "Nothing on your wishlist."},
	} {
		body, none := text(srv, path, kaleb), text(srv, path, "sub-new")
		for _, title := range tt.titles {
			assert.Contains(t, body, title, path)
			assert.NotContains(t, none, title, path)
		}
		for _, title := range []string{"Dune", "Monk"} {
			assert.NotContains(t, body, title, path)
			// Viewers have only the wishlist.
			assert.Equal(t, path == "/wishlist" && title == "Dune", strings.Contains(none, title), path)
		}
		assert.Contains(t, none, tt.empty, path)
	}

	for _, path := range []string{"/rip-needed", "/wishlist"} {
		body := text(srv, path+"?collection="+itoa(veggie), kaleb)
		assert.Contains(t, body, `<span aria-current="true">VeggieTales</span>`)
		assert.Contains(t, body, `<a href="`+path+`">All</a>`)
		assert.Contains(t, body, "Rack")
		assert.NotContains(t, body, "Alien")
		// Someone else's is no filter.
		body = text(srv, path+"?collection="+itoa(dans), kaleb)
		assert.Contains(t, body, `<span aria-current="true">All</span>`)
		assert.Contains(t, body, "Alien")
		assert.NotContains(t, body, "Dan's Movies")
	}
	assert.NotContains(t, text(srv, "/rip-needed", kaleb), ">Other</a>")
	assert.Contains(t, text(srv, "/rip-needed?collection="+itoa(others), kaleb), `<span aria-current="true">All</span>`)
	assert.Contains(t, text(srv, "/wishlist", kaleb), ">Other</a>")
}

// A deleted title's ID isn't used again, so its Undo can't reach another.
func TestUndoLeavesLaterTitles(t *testing.T) {
	srv, svc := movieServer(t, fakeGladiators{})
	next, _ := save(t, srv, pickSequel, "copy", nil)
	view := onlyItem(t, svc)
	confirm := url.Values{"confirm": {"yes"}}
	for _, path := range []string{"/copies/" + itoa(view.Copies[0].ID), "/items/" + itoa(view.Item.ID)} {
		assert.Equal(t, http.StatusSeeOther, postForm(srv, path+"/delete", kaleb, confirm).Code)
	}
	save(t, srv, "/items/new/setup?collection=3&title=Romanza", "copy", nil)

	id := url.Values{"saved": {strings.TrimPrefix(next, "/?saved=")}}
	rec := postForm(srv, "/items/new/undo", kaleb, id)
	assert.Equal(t, "/?expired=1", rec.Header().Get("Location"))
	after := onlyItem(t, svc)
	assert.Equal(t, "Romanza", after.Item.Title)
	assert.Equal(t, 1, len(after.Copies))
}
