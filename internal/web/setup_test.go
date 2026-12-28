package web_test

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/movie"
	"github.com/belak/magpie/internal/provider/tmdb"
)

type fakeGladiators struct{ err error }

var gladiators = []tmdb.Movie{
	{ID: 98, Title: "Gladiator", ReleaseDate: "2000-05-01"},
	{ID: 558449, Title: "Gladiator II", ReleaseDate: "2024-11-13"},
}

func (f fakeGladiators) SearchMovies(context.Context, string) ([]tmdb.Movie, error) {
	return gladiators, f.err
}

func (f fakeGladiators) Movie(_ context.Context, id int) (tmdb.Movie, error) {
	if f.err != nil {
		return tmdb.Movie{}, f.err
	}
	for _, m := range gladiators {
		if m.ID == id {
			return m, nil
		}
	}
	return tmdb.Movie{}, tmdb.ErrNotFound
}

const kaleb = "sub-kaleb"

// movieServer has a movie lookup, and Kaleb in household 1.
func movieServer(t *testing.T, client fakeGladiators) (http.Handler, *catalog.Service) {
	t.Helper()
	srv, svc := newTestServerWithLookups(t, map[string]catalog.Lookup{"movie": movie.NewLookup(client)})
	h, err := svc.CreateHousehold(t.Context(), "Kaleb & Sereina")
	assert.NoError(t, err)
	u, err := svc.EnsureUser(t.Context(), kaleb, "", "")
	assert.NoError(t, err)
	assert.NoError(t, svc.SetUserHousehold(t.Context(), u.ID, h.ID))
	return srv, svc
}

// setupValues reads the setup form as a browser would post it.
func setupValues(t *testing.T, body string) url.Values {
	t.Helper()
	start := strings.Index(body, `<form id="setup"`)
	assert.True(t, start >= 0, "no setup form in %s", body)
	form := body[start:]
	form = form[:strings.Index(form, "</form>")]
	values := url.Values{}
	for _, input := range regexp.MustCompile(`<input [^>]*>`).FindAllString(form, -1) {
		choice := strings.Contains(input, `type="radio"`) || strings.Contains(input, `type="checkbox"`)
		if choice && !strings.Contains(input, " checked") {
			continue
		}
		name := regexp.MustCompile(` name="([^"]+)"`).FindStringSubmatch(input)
		value := regexp.MustCompile(` value="([^"]*)"`).FindStringSubmatch(input)
		if name != nil && value != nil {
			values.Add(name[1], value[1])
		}
	}
	return values
}

// save opens a setup page and presses one of its buttons.
func save(t *testing.T, srv http.Handler, path, button string, edit url.Values) (next string, form url.Values) {
	t.Helper()
	form = setupValues(t, get(srv, path, kaleb).Body.String())
	for k, v := range edit {
		form[k] = v
	}
	form.Set("save", button)
	rec := postForm(srv, "/items/new/setup", kaleb, form)
	assert.Equal(t, http.StatusSeeOther, rec.Code, rec.Body.String())
	return rec.Header().Get("Location"), form
}

const pickSequel = "/items/new/setup?kind=movie&pick=tmdb:movie/558449"

func TestMatchList(t *testing.T) {
	srv, svc := movieServer(t, fakeGladiators{})
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{
		Kind: "movie", Title: "Gladiator", External: &catalog.ExternalRef{Provider: "tmdb", ID: "movie/98"},
	}, []catalog.CopyInput{{HouseholdID: 1, Format: "DVD"}}, nil)
	assert.NoError(t, err)

	// The page doesn't wait for the lookup.
	page := get(srv, "/items/new?title=gladiator", kaleb).Body.String()
	assert.Contains(t, page, `hx-trigger="load"`)
	assert.Contains(t, page, `name="lookup" value="gladiator"`)
	assert.NotContains(t, page, "Gladiator II")

	for _, body := range []string{
		get(srv, "/items/new?kind=movie&lookup=gladiator", kaleb).Body.String(),
		getHTMX(srv, "/items/new?kind=movie&lookup=gladiator", kaleb).Body.String(),
	} {
		assert.Contains(t, body, `href="`+itemSetup(item.ID)+`"`)
		assert.Contains(t, body, "Yours: DVD, not ripped")
		assert.Contains(t, body, "pick=tmdb%3Amovie%2F558449")
		assert.NotContains(t, body, "pick=tmdb%3Amovie%2F98")
		assert.True(t, strings.Index(body, "enter by hand") > strings.Index(body, "Gladiator II"))
	}
}

func itemSetup(id int64) string { return "/items/new/setup?item=" + itoa(id) }

func TestMatchListWithoutMatches(t *testing.T) {
	srv, _ := movieServer(t, fakeGladiators{err: errors.New("boom")})
	body := getHTMX(srv, "/items/new?kind=movie&lookup=gladiator", kaleb).Body.String()
	assert.Contains(t, body, "TMDB didn&#39;t answer.")
	assert.Contains(t, body, `href="/items/new/setup?kind=movie&amp;title=gladiator"`)

	// The title survives the provider failing after a match is picked.
	body = get(srv, pickSequel+"&title=Gladiator+II", kaleb).Body.String()
	assert.Contains(t, body, "TMDB didn&#39;t answer.")
	assert.Equal(t, "Gladiator II", setupValues(t, body).Get("title"))

	// A kind with nothing to look up skips the list.
	rec := get(srv, "/items/new?kind=other&title=Projector", kaleb)
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/items/new/setup?kind=other&title=Projector", rec.Header().Get("Location"))

	// A link to one match opens it.
	rec = get(srv, "/items/new?kind=movie&pick=tmdb:movie/98", kaleb)
	assert.Equal(t, "/items/new/setup?kind=movie&pick=tmdb%3Amovie%2F98", rec.Header().Get("Location"))
}

func TestSetupWishlistsMatch(t *testing.T) {
	srv, svc := movieServer(t, fakeGladiators{})
	next, _ := save(t, srv, pickSequel, "wish", url.Values{"format": {"Blu-ray"}, "note": {"Steelbook"}})
	view := onlyItem(t, svc)
	assert.Equal(t, "Gladiator II", view.Item.Title)
	assert.Equal(t, int64(2024), *view.Item.Year)
	assert.Equal(t, 0, len(view.Copies))
	assert.Equal(t, 1, len(view.Wants))
	assert.Equal(t, "Blu-ray", view.Wants[0].Format)
	assert.Equal(t, "Steelbook", view.Wants[0].Note)
	_, err := svc.ItemByExternalID(t.Context(), "tmdb", "movie/558449")
	assert.NoError(t, err)

	body := get(srv, next, kaleb).Body.String()
	assert.Contains(t, body, "Added to your wishlist")
	assert.Contains(t, body, `<a href="/items/1">View</a>`)
	assert.Contains(t, body, ">Undo</button>")
	assert.Contains(t, body, `name="q" value=""`)

	// The next title starts on the format just used.
	assert.Equal(t, "Blu-ray", setupValues(t, get(srv, "/items/new/setup?kind=movie&pick=tmdb:movie/98", kaleb).Body.String()).Get("format"))
}

func TestSetupCopyClearsWish(t *testing.T) {
	for _, tt := range []struct {
		format string
		left   int
	}{{"DVD", 1}, {"Blu-ray", 0}} {
		t.Run(tt.format, func(t *testing.T) {
			srv, svc := movieServer(t, fakeGladiators{})
			save(t, srv, pickSequel, "wish", url.Values{"format": {"Blu-ray"}, "note": {"Steelbook"}})

			path := itemSetup(1)
			page := get(srv, path, kaleb).Body.String()
			assert.Equal(t, "Blu-ray", setupValues(t, page).Get("format"))
			assert.NotContains(t, page, `name="title"`)

			next, _ := save(t, srv, path, "copy", url.Values{"format": {tt.format}})
			view := onlyItem(t, svc)
			assert.Equal(t, 1, len(view.Copies))
			assert.Equal(t, `{"ripped":false}`, string(view.Copies[0].Details))
			assert.Equal(t, tt.left, len(view.Wants))
			body := get(srv, next, kaleb).Body.String()
			id := url.Values{"saved": {strings.TrimPrefix(next, "/?saved=")}}
			if tt.left == 1 {
				assert.NotContains(t, body, "off your wishlist")
				return
			}
			assert.Contains(t, body, "Took Blu-ray off your wishlist.")
			assert.Equal(t, http.StatusSeeOther, postForm(srv, "/items/new/keep", kaleb, id).Code)
			view = onlyItem(t, svc)
			assert.Equal(t, 1, len(view.Copies))
			assert.Equal(t, "Steelbook", view.Wants[0].Note)
			assert.NotContains(t, get(srv, next, kaleb).Body.String(), "Keep on wishlist")
		})
	}
}

func TestSetupUndo(t *testing.T) {
	srv, svc := movieServer(t, fakeGladiators{})
	next, form := save(t, srv, pickSequel, "copy", url.Values{"format": {"VHS"}, "note": {"Signed"}, "sort_title": {"Gladiator 2"}})
	id := url.Values{"saved": {strings.TrimPrefix(next, "/?saved=")}}

	// Someone in another household can't see or undo it.
	assert.NotContains(t, get(srv, next, "sub-dan").Body.String(), "Undo")
	assert.Equal(t, "/?expired=1", postForm(srv, "/items/new/undo", "sub-dan", id).Header().Get("Location"))
	onlyItem(t, svc)

	rec := postForm(srv, "/items/new/undo", kaleb, id)
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	views, err := svc.Search(t.Context(), catalog.SearchQuery{})
	assert.NoError(t, err)
	assert.Equal(t, 0, len(views))

	// The setup page is as it was.
	back := setupValues(t, get(srv, rec.Header().Get("Location"), kaleb).Body.String())
	for _, field := range []string{"title", "year", "sort_title", "provider", "external_id", "format", "note"} {
		assert.Equal(t, form.Get(field), back.Get(field), field)
	}
	assert.NotContains(t, get(srv, next, kaleb).Body.String(), "Undo")
	rec = postForm(srv, "/items/new/undo", kaleb, id)
	assert.Equal(t, "/?expired=1", rec.Header().Get("Location"))
	assert.Contains(t, get(srv, "/?expired=1", kaleb).Body.String(), "can't be undone")
}

func TestSetupRepeatedSubmit(t *testing.T) {
	srv, svc := movieServer(t, fakeGladiators{})
	next, form := save(t, srv, pickSequel, "copy", nil)
	rec := postForm(srv, "/items/new/setup", kaleb, form)
	assert.Equal(t, next, rec.Header().Get("Location"))
	assert.Equal(t, 1, len(onlyItem(t, svc).Copies))

	// The other button on the same page is a save of its own.
	form.Set("save", "wish")
	rec = postForm(srv, "/items/new/setup", kaleb, form)
	assert.NotEqual(t, next, rec.Header().Get("Location"))
	assert.Equal(t, 1, len(onlyItem(t, svc).Wants))
}

func TestSetupIdenticalWish(t *testing.T) {
	srv, svc := movieServer(t, fakeGladiators{})
	save(t, srv, pickSequel, "wish", nil)
	next, _ := save(t, srv, itemSetup(1), "wish", nil)
	body := get(srv, next, kaleb).Body.String()
	assert.Contains(t, body, "Already on your wishlist")
	assert.NotContains(t, body, ">Undo</button>")
	assert.Equal(t, 1, len(onlyItem(t, svc).Wants))
}

func TestSetupStalePageReusesItem(t *testing.T) {
	srv, svc := movieServer(t, fakeGladiators{})
	form := setupValues(t, get(srv, pickSequel, kaleb).Body.String())
	save(t, srv, pickSequel, "copy", nil)
	form.Set("title", "Renamed")
	form.Set("save", "copy")
	assert.Equal(t, http.StatusSeeOther, postForm(srv, "/items/new/setup", kaleb, form).Code)
	view := onlyItem(t, svc)
	assert.Equal(t, "Gladiator II", view.Item.Title)
	assert.Equal(t, 2, len(view.Copies))
	// Opening the match now leads to the existing item.
	assert.Contains(t, get(srv, pickSequel, kaleb).Body.String(), `name="item" value="1"`)
}

func TestMatchListAnnouncesCount(t *testing.T) {
	srv, _ := movieServer(t, fakeGladiators{})
	assert.Contains(t, get(srv, "/items/new?kind=movie", kaleb).Body.String(), `<p id="result-count" class="sr-only" role="status"></p>`)
	assert.Contains(t, getHTMX(srv, "/items/new?kind=movie&lookup=gladiator", kaleb).Body.String(),
		`<div hx-swap-oob="innerHTML:#result-count">2 matches</div>`)

	srv, _ = movieServer(t, fakeGladiators{err: errors.New("boom")})
	assert.Contains(t, getHTMX(srv, "/items/new?kind=movie&lookup=gladiator", kaleb).Body.String(),
		`<div hx-swap-oob="innerHTML:#result-count">TMDB didn&#39;t answer.`)
}

func TestSetupIgnoresBadMatch(t *testing.T) {
	srv, svc := movieServer(t, fakeGladiators{})
	for _, ref := range []catalog.ExternalRef{
		{Provider: "tmdb", ID: "<script>"},
		{Provider: "musicbrainz", ID: "abc"}, // not a movie's provider
	} {
		save(t, srv, "/items/new/setup?kind=movie&title=Gladiator+"+ref.Provider, "wish", url.Values{
			"provider": {ref.Provider}, "external_id": {ref.ID},
		})
		_, err := svc.ItemByExternalID(t.Context(), ref.Provider, ref.ID)
		assert.IsError(t, err, catalog.ErrNotFound)
	}
}

func TestSetupByHand(t *testing.T) {
	srv, svc := movieServer(t, fakeGladiators{})
	year := int64(1999)
	_, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: "The Matrix", Year: &year}, nil, nil)
	assert.NoError(t, err)

	form := setupValues(t, get(srv, "/items/new/setup?kind=movie&title=the+matrix", kaleb).Body.String())
	assert.Equal(t, "the matrix", form.Get("title"))
	form.Set("save", "wish")
	form.Set("note", "Any cut")
	form.Set("year", "99")
	rec := postForm(srv, "/items/new/setup", kaleb, form)
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Contains(t, rec.Body.String(), "use a four-digit year")
	assert.Equal(t, "Any cut", setupValues(t, rec.Body.String()).Get("note"))

	form.Set("year", "1999")
	rec = postForm(srv, "/items/new/setup", kaleb, form)
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, `href="/items/new/setup?format=&amp;item=1&amp;note=Any+cut"`)
	assert.Contains(t, body, `name="save" value="wish">Add as a new title</button>`)
	assert.Equal(t, "Any cut", setupValues(t, get(srv, "/items/new/setup?format=&item=1&note=Any+cut", kaleb).Body.String()).Get("note"))

	form = setupValues(t, body)
	form.Set("save", "wish")
	assert.Equal(t, http.StatusSeeOther, postForm(srv, "/items/new/setup", kaleb, form).Code)
	views, err := svc.Search(t.Context(), catalog.SearchQuery{})
	assert.NoError(t, err)
	assert.Equal(t, 2, len(views))

	// Another year is another movie.
	save(t, srv, "/items/new/setup?kind=movie&title=The+Matrix", "copy", url.Values{"year": {"2021"}})
}

func TestSetupRejects(t *testing.T) {
	srv, svc := movieServer(t, fakeGladiators{})
	assert.Equal(t, http.StatusNotFound, get(srv, itemSetup(99), kaleb).Code)
	assert.Equal(t, http.StatusNotFound, get(srv, "/items/new/setup?kind=nope", kaleb).Code)
	assert.Equal(t, http.StatusBadRequest, postForm(srv, "/items/new/setup", kaleb, url.Values{
		"kind": {"movie"}, "title": {"Neither"},
	}).Code)
	rec := postForm(srv, "/items/new/setup", kaleb, url.Values{
		"kind": {"movie"}, "title": {"X"}, "format": {"Betamax"}, "save": {"copy"},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Contains(t, rec.Body.String(), "isn&#39;t a Movie format")
	views, err := svc.Search(t.Context(), catalog.SearchQuery{})
	assert.NoError(t, err)
	assert.Equal(t, 0, len(views))
}
