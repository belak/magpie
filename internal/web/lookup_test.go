package web_test

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/tv"
	"github.com/belak/magpie/internal/provider/tmdb"
)

type fakeTMDB struct{ err error }

var rockford = tmdb.TV{ID: 2390, Name: "The Rockford Files", FirstAirDate: "1974-09-13", NumberOfSeasons: 6}

// columbo has no year or season count, as a sparse TMDB entry might not.
var columbo = tmdb.TV{ID: 1955, Name: "Columbo"}

func (f fakeTMDB) SearchTV(context.Context, string) ([]tmdb.TV, error) {
	return []tmdb.TV{rockford}, f.err
}
func (f fakeTMDB) TV(_ context.Context, id int) (tmdb.TV, error) {
	if f.err != nil {
		return tmdb.TV{}, f.err
	}
	for _, show := range []tmdb.TV{rockford, columbo} {
		if show.ID == id {
			return show, nil
		}
	}
	return tmdb.TV{}, tmdb.ErrNotFound
}

func lookupServer(t *testing.T, client fakeTMDB) (http.Handler, *catalog.Service) {
	t.Helper()
	srv, svc := newTestServerWithLookups(t, map[string]catalog.Lookup{"tv": tv.NewLookup(client)})
	h, err := svc.CreateHousehold(t.Context(), "Kaleb & Sereina")
	assert.NoError(t, err)
	u, err := svc.EnsureUser(t.Context(), "sub-kaleb", "", "")
	assert.NoError(t, err)
	assert.NoError(t, svc.SetUserHousehold(t.Context(), u.ID, h.ID))
	return srv, svc
}

func TestLookupPanelSearch(t *testing.T) {
	srv, _ := lookupServer(t, fakeTMDB{})
	body := get(srv, "/items/new?kind=tv&lookup=rockford", "sub-kaleb").Body.String()
	assert.Contains(t, body, "Look up details (optional)")
	assert.Contains(t, body, "Find details on TMDB, or enter them below.")
	assert.Contains(t, body, "The Rockford Files")
	assert.Contains(t, body, `name="pick" value="tmdb:tv/2390"`)
	assert.Contains(t, body, `name="kind" value="tv"`)
	// Each match links to its page on TMDB, to tell similar ones apart.
	assert.Contains(t, body, `<a class="provider" href="https://www.themoviedb.org/tv/2390" target="_blank" rel="noopener noreferrer">TMDB ↗</a>`)
}

func TestLookupPickPrefills(t *testing.T) {
	srv, _ := lookupServer(t, fakeTMDB{})
	body := get(srv, "/items/new?kind=tv&pick=tmdb:tv/2390", "sub-kaleb").Body.String()
	assert.Contains(t, body, `<a class="provider" href="https://www.themoviedb.org/tv/2390" target="_blank" rel="noopener noreferrer">TMDB ↗</a>`)
	assert.Contains(t, fieldBlock(t, body, "title"), `value="The Rockford Files"`)
	assert.Contains(t, fieldBlock(t, body, "year"), `value="1974"`)
	assert.Contains(t, fieldBlock(t, body, "season_count"), `value="6"`)
	assert.Contains(t, body, "From TMDB")
	assert.Contains(t, body, `name="external_id" value="tv/2390"`)
	assert.Contains(t, body, `name="provider" value="tmdb"`)
}

func TestLookupPastedLink(t *testing.T) {
	srv, _ := lookupServer(t, fakeTMDB{})
	body := get(srv, "/items/new?kind=tv&lookup="+url.QueryEscape("https://www.themoviedb.org/tv/2390-the-rockford-files"), "sub-kaleb").Body.String()
	assert.Contains(t, body, "Use this match")
	assert.Contains(t, body, `name="pick" value="tmdb:tv/2390"`)
	assert.NotContains(t, body, `name="external_id"`)
	assert.NotContains(t, fieldBlock(t, body, "season_count"), `value="6"`)

	body = get(srv, "/items/new?kind=tv&lookup="+url.QueryEscape("https://www.themoviedb.org/movie/603"), "sub-kaleb").Body.String()
	assert.Contains(t, body, "That link isn&#39;t for a TV item.")
	body = get(srv, "/items/new?kind=tv&lookup=tmdb:1", "sub-kaleb").Body.String()
	assert.Contains(t, body, "TMDB has nothing for that link.")
}

func TestLookupDuplicateNotice(t *testing.T) {
	srv, svc := lookupServer(t, fakeTMDB{})
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{
		Kind: "tv", Title: "The Rockford Files", External: &catalog.ExternalRef{Provider: "tmdb", ID: "tv/2390"},
	}, nil, nil)
	assert.NoError(t, err)

	body := get(srv, "/items/new?kind=tv&pick=tmdb:tv/2390", "sub-kaleb").Body.String()
	assert.Contains(t, body, "Already in the catalog.")
	assert.Contains(t, body, fmt.Sprintf(`href="/items/%d">Go to it`, item.ID))

	rec := postForm(srv, "/items", "sub-kaleb", url.Values{
		"kind": {"tv"}, "title": {"The Rockford Files"}, "provider": {"tmdb"}, "external_id": {"tv/2390"},
		"copy.0.shown": {"1"}, "copy.0.season": {"1"}, "copy.0.format": {"DVD"},
		"wish.0.shown": {"1"}, "wish.0.season": {"2"}, "wish.0.format": {"Blu-ray"},
	})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, fmt.Sprintf("/items/%d", item.ID), rec.Header().Get("Location"))
	view, err := svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)
	assert.Equal(t, 1, len(view.Copies))
	assert.Equal(t, 1, len(view.Wants))
}

func TestLookupProviderError(t *testing.T) {
	srv, _ := lookupServer(t, fakeTMDB{err: errors.New("boom")})
	rec := get(srv, "/items/new?kind=tv&lookup=rockford", "sub-kaleb")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "TMDB didn&#39;t answer.")
	assert.Contains(t, rec.Body.String(), ">Save</button>")

	rec = get(srv, "/items/new?kind=tv&pick=tmdb:tv/2390", "sub-kaleb")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "TMDB didn&#39;t answer.")
}

func TestLookupHTMXReturnsResults(t *testing.T) {
	srv, _ := lookupServer(t, fakeTMDB{})
	body := htmx(srv, "GET", "/items/new?kind=tv&lookup=rockford", nil).Body.String()
	assert.NotContains(t, body, "<html")
	assert.True(t, strings.HasPrefix(strings.TrimSpace(body), `<div id="lookup-results"`), body)
	assert.Contains(t, body, "The Rockford Files")

	page := get(srv, "/items/new?kind=tv", "sub-kaleb").Body.String()
	assert.Contains(t, page, `hx-target="#lookup-results"`)
	assert.Contains(t, page, `hx-sync="this:replace"`)
}

func TestLookupPastedLinkHTMXShowsCandidate(t *testing.T) {
	srv, _ := lookupServer(t, fakeTMDB{})
	rec := htmx(srv, "GET", "/items/new?kind=tv&lookup="+url.QueryEscape("https://www.themoviedb.org/tv/2390"), nil)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "", rec.Header().Get("HX-Redirect"))
	body := rec.Body.String()
	assert.True(t, strings.HasPrefix(strings.TrimSpace(body), `<div id="lookup-results"`))
	assert.Contains(t, body, "Use this match")
	assert.Contains(t, body, `form="add-item" formaction="/items/new" formnovalidate`)
	assert.Contains(t, body, `value="tmdb:tv/2390"`)
}

func TestApplyLookupMatchPreservesDraft(t *testing.T) {
	srv, svc := lookupServer(t, fakeTMDB{})
	rec := postForm(srv, "/items/new", "sub-kaleb", url.Values{
		"kind": {"tv"}, "pick": {"tmdb:tv/2390"}, "title": {"My title"},
		"sort_title": {"My sort title"}, "season_count": {"2"}, "notes": {"Thrifted"},
		"default_format": {"DVD"}, "default_ripped": {"on"},
		"copy.0.shown": {"1"}, "copy.0.season": {"1"}, "copy.0.format": {"Blu-ray"}, "copy.0.ripped": {"on"},
	})
	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, fieldBlock(t, body, "title"), `value="My title"`)
	assert.Contains(t, fieldBlock(t, body, "sort_title"), `value="My sort title"`)
	assert.Contains(t, fieldBlock(t, body, "year"), `value="1974"`)
	assert.Contains(t, fieldBlock(t, body, "season_count"), `value="2"`)
	assert.Contains(t, body, `name="notes">Thrifted</textarea>`)
	assert.Contains(t, body, `name="default_format" value="DVD"`)
	assert.Contains(t, body, `name="default_ripped" value="on"`)
	assert.Contains(t, body, `name="copy.0.season" value="1"`)
	assert.Contains(t, body, `name="copy.0.format" value="Blu-ray"`)
	assert.Contains(t, body, `name="copy.0.ripped" value="on"`)
	assert.Contains(t, body, "From TMDB")
	assert.Contains(t, body, `name="external_id" value="tv/2390"`)
	items, err := svc.Search(t.Context(), catalog.SearchQuery{})
	assert.NoError(t, err)
	assert.Equal(t, 0, len(items))
}

// formValues reads the add form's text fields as a browser would post them.
func formValues(t *testing.T, body string) url.Values {
	t.Helper()
	form := body[strings.Index(body, `<form id="add-item"`):]
	form = form[:strings.Index(form, "</form>")]
	values := url.Values{}
	for _, m := range regexp.MustCompile(`<input type="(?:hidden|text|number)" name="([^"]+)"[^>]*? value="([^"]*)"`).FindAllStringSubmatch(form, -1) {
		values.Set(m[1], html.UnescapeString(m[2]))
	}
	return values
}

func TestPickReplacesFilledDetails(t *testing.T) {
	srv, _ := lookupServer(t, fakeTMDB{})
	form := formValues(t, get(srv, "/items/new?kind=tv&title=rockford", "sub-kaleb").Body.String())
	assert.Equal(t, "rockford", form.Get("title"))

	// The search text gives way to the match.
	form.Set("pick", "tmdb:tv/2390")
	form = formValues(t, postForm(srv, "/items/new", "sub-kaleb", form).Body.String())
	assert.Equal(t, "The Rockford Files", form.Get("title"))
	assert.Equal(t, "1974", form.Get("year"))
	assert.Equal(t, "6", form.Get("season_count"))

	// A rejected save doesn't forget what was filled in.
	form.Set("sort_title", "Typed")
	rejected := url.Values{"copy.0.shown": {"1"}, "copy.0.season": {"x"}}
	for k, v := range form {
		rejected[k] = v
	}
	rec := postForm(srv, "/items", "sub-kaleb", rejected)
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Equal(t, "The Rockford Files", formValues(t, rec.Body.String()).Get("filled.title"))

	// Another pick replaces every filled-in detail, even with nothing, but
	// not what was typed.
	form.Set("pick", "tmdb:tv/1955")
	form = formValues(t, postForm(srv, "/items/new", "sub-kaleb", form).Body.String())
	assert.Equal(t, "Columbo", form.Get("title"))
	assert.Equal(t, "", form.Get("year"))
	assert.Equal(t, "", form.Get("season_count"))
	assert.Equal(t, "Typed", form.Get("sort_title"))
	assert.Equal(t, "tv/1955", form.Get("external_id"))
}

func TestPickKeepsTypedDetails(t *testing.T) {
	srv, _ := lookupServer(t, fakeTMDB{})
	form := formValues(t, get(srv, "/items/new?kind=tv&pick=tmdb:tv/2390", "sub-kaleb").Body.String())
	form.Set("title", "My title")
	form.Set("season_count", "2")
	form.Set("pick", "tmdb:tv/1955")
	form = formValues(t, postForm(srv, "/items/new", "sub-kaleb", form).Body.String())
	assert.Equal(t, "My title", form.Get("title"))
	assert.Equal(t, "2", form.Get("season_count"))
	assert.Equal(t, "", form.Get("year"))
}

func TestPickReplacesSearchTextAfterKindSwitch(t *testing.T) {
	srv, _ := lookupServer(t, fakeTMDB{})
	form := formValues(t, get(srv, "/items/new?title=rockford", "sub-kaleb").Body.String())
	form.Set("switch_kind", "tv")
	form = formValues(t, postForm(srv, "/items/new", "sub-kaleb", form).Body.String())
	assert.Equal(t, "rockford", form.Get("title"))
	form.Set("pick", "tmdb:tv/2390")
	form = formValues(t, postForm(srv, "/items/new", "sub-kaleb", form).Body.String())
	assert.Equal(t, "The Rockford Files", form.Get("title"))
}

func TestApplyLookupMatchFailureKeepsDraft(t *testing.T) {
	srv, _ := lookupServer(t, fakeTMDB{err: errors.New("boom")})
	rec := postForm(srv, "/items/new", "sub-kaleb", url.Values{
		"kind": {"tv"}, "pick": {"tmdb:tv/2390"}, "title": {"Draft"}, "season_count": {"501"},
	})
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "TMDB didn&#39;t answer.")
	assert.Contains(t, fieldBlock(t, rec.Body.String(), "title"), `value="Draft"`)
	assert.Contains(t, fieldBlock(t, rec.Body.String(), "season_count"), `value="501"`)
	assert.NotContains(t, rec.Body.String(), `name="external_id"`)
}

func TestLookupWrongProviderLink(t *testing.T) {
	srv, _ := lookupServer(t, fakeTMDB{})
	body := get(srv, "/items/new?kind=tv&lookup="+url.QueryEscape("https://musicbrainz.org/release-group/5c8a6b6e-1111-4c47-8f2b-0a1b2c3d4e5f"), "sub-kaleb").Body.String()
	assert.Contains(t, body, "That link isn&#39;t for a TV item.")
	assert.NotContains(t, body, "The Rockford Files")
}

func TestLookupPanelSurvivesValidationError(t *testing.T) {
	srv, _ := lookupServer(t, fakeTMDB{})
	body := postForm(srv, "/items", "sub-kaleb", url.Values{"kind": {"tv"}, "title": {"x"}, "year": {"86"}}).Body.String()
	assert.Contains(t, body, `id="lookup"`)
}

func TestAddKindSwitchPreservesSharedDraft(t *testing.T) {
	srv, svc := lookupServer(t, fakeTMDB{})
	body := get(srv, "/items/new?kind=tv", "sub-kaleb").Body.String()
	assert.Contains(t, body, `formaction="/items/new?kind=movie" formnovalidate name="switch_kind" value="movie"`)

	rec := postForm(srv, "/items/new?kind=movie", "sub-kaleb", url.Values{
		"kind": {"tv"}, "switch_kind": {"movie"}, "title": {"Rockford Files"},
		"year": {"1974"}, "sort_title": {"Rockford"}, "notes": {"My draft"},
		"season_count": {"6"}, "provider": {"tmdb"}, "external_id": {"tv/2390"},
		"copy.0.shown": {"1"}, "copy.0.format": {"DVD"},
		"wish.0.shown": {"1"}, "wish.0.format": {"DVD"},
	})
	assert.Equal(t, http.StatusOK, rec.Code)
	body = rec.Body.String()
	assert.Contains(t, body, `name="kind" value="movie"`)
	assert.Contains(t, fieldBlock(t, body, "title"), `value="Rockford Files"`)
	assert.Contains(t, fieldBlock(t, body, "year"), `value="1974"`)
	assert.Contains(t, fieldBlock(t, body, "sort_title"), `value="Rockford"`)
	assert.Contains(t, body, `name="notes">My draft</textarea>`)
	assert.NotContains(t, body, `name="season_count"`)
	assert.NotContains(t, body, `name="external_id"`)
	assert.NotContains(t, body, `name="copy.0.format"`)
	assert.NotContains(t, body, `name="wish.0.format"`)
	items, err := svc.Search(t.Context(), catalog.SearchQuery{})
	assert.NoError(t, err)
	assert.Equal(t, 0, len(items))
}

func TestPickKeepsWishes(t *testing.T) {
	srv, _ := lookupServer(t, fakeTMDB{})
	body := postForm(srv, "/items/new", "sub-kaleb", url.Values{
		"kind": {"tv"}, "pick": {"tmdb:tv/2390"},
		"wish.0.shown": {"1"}, "wish.0.season": {"2"}, "wish.0.format": {"DVD"}, "wish.0.note": {"box set"},
	}).Body.String()
	assert.Contains(t, body, `name="external_id" value="tv/2390"`)
	assert.Contains(t, body, `name="wish.0.season" value="2"`)
	assert.Contains(t, body, `name="wish.0.format" value="DVD"`)
	assert.Contains(t, body, `name="wish.0.note" value="box set"`)
}

func TestNoLookupPanelWithoutProvider(t *testing.T) {
	srv, _ := lookupServer(t, fakeTMDB{})
	assert.NotContains(t, get(srv, "/items/new?kind=movie", "sub-kaleb").Body.String(), `id="lookup"`)
	assert.NotContains(t, get(srv, "/items/new?kind=other", "sub-kaleb").Body.String(), `id="lookup"`)
	assert.Contains(t, get(srv, "/items/new?kind=tv", "sub-kaleb").Body.String(), `id="lookup"`)
}

func TestCreateStoresExternal(t *testing.T) {
	srv, svc := lookupServer(t, fakeTMDB{})
	rec := postForm(srv, "/items", "sub-kaleb", url.Values{
		"kind": {"tv"}, "title": {"The Rockford Files"}, "provider": {"tmdb"}, "external_id": {"tv/2390"},
	})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	got, err := svc.ItemByExternalID(t.Context(), "tmdb", "tv/2390")
	assert.NoError(t, err)
	assert.Equal(t, "The Rockford Files", got.Title)

	// A malformed ID isn't stored.
	postForm(srv, "/items", "sub-kaleb", url.Values{
		"kind": {"tv"}, "title": {"Z"}, "provider": {"tmdb"}, "external_id": {"<script>"},
	})
	_, err = svc.ItemByExternalID(t.Context(), "tmdb", "<script>")
	assert.IsError(t, err, catalog.ErrNotFound)

	// A provider that isn't the kind's isn't stored.
	_, err = svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: "x"}, nil, nil)
	assert.NoError(t, err)
	postForm(srv, "/items", "sub-kaleb", url.Values{
		"kind": {"movie"}, "title": {"Y"}, "provider": {"musicbrainz"}, "external_id": {"abc"},
	})
	_, err = svc.ItemByExternalID(t.Context(), "musicbrainz", "abc")
	assert.IsError(t, err, catalog.ErrNotFound)
}

func TestLookupClearedSearchStaysCleared(t *testing.T) {
	srv, _ := lookupServer(t, fakeTMDB{})
	body := htmx(srv, "GET", "/items/new?kind=tv&title=rockford&lookup=", nil).Body.String()
	assert.NotContains(t, body, `value="rockford"`)
	assert.NotContains(t, body, `name="lookup"`) // the input isn't replaced at all
}

func TestItemPageLinksToProvider(t *testing.T) {
	srv, svc := lookupServer(t, fakeTMDB{})
	for _, tt := range []struct {
		name string
		in   catalog.ItemInput
		want bool
	}{
		{"matched", catalog.ItemInput{
			Kind: "tv", Title: "The Rockford Files",
			External: &catalog.ExternalRef{Provider: "tmdb", ID: "tv/2390"},
		}, true},
		{"entered by hand", catalog.ItemInput{Kind: "tv", Title: "Columbo"}, false},
		{"provider not configured", catalog.ItemInput{
			Kind: "movie", Title: "The Firm",
			External: &catalog.ExternalRef{Provider: "tmdb", ID: "movie/37233"},
		}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			item, err := svc.CreateItem(t.Context(), tt.in, nil, nil)
			assert.NoError(t, err)
			body := get(srv, fmt.Sprintf("/items/%d", item.ID), "sub-kaleb").Body.String()
			assert.Contains(t, body, "<h1>"+tt.in.Title+"</h1>")
			if tt.want {
				assert.Contains(t, body, `<a class="provider" href="https://www.themoviedb.org/tv/2390"`)
			} else {
				assert.NotContains(t, body, `class="provider"`)
			}
		})
	}
}
