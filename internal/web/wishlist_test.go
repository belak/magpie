package web_test

import (
	"html"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
)

func TestWishlistPage(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, kaleb)
	dans := addCollection(t, svc, "Dan's Movies", "movie", "sub-dan")
	assert.Contains(t, get(srv, "/wishlist", kaleb).Body.String(), "Nothing on your wishlist.")

	show := addShow(t, svc, 6, nil, []catalog.WantInput{
		{Details: tvSeason(0)},
		{Format: "DVD", Details: tvSeason(3)},
	})
	firm, err := svc.CreateItem(t.Context(), catalog.ItemInput{CollectionID: moviesID, Title: "The Firm"}, nil,
		[]catalog.WantInput{{Format: "Blu-ray", Note: "Steelbook"}, {}})
	assert.NoError(t, err)
	_, err = svc.CreateItem(t.Context(), catalog.ItemInput{CollectionID: dans.ID, Title: "Dune"}, nil,
		[]catalog.WantInput{{Format: "VHS"}})
	assert.NoError(t, err)

	body := html.UnescapeString(get(srv, "/wishlist", kaleb).Body.String())
	assert.Contains(t, body, `<a href="/wishlist" aria-current="page">Wishlist</a>`)
	assertInOrder(t, body,
		"The Expanse", "Season 3 · DVD", "Got it",
		"The Expanse", "All seasons · Any format", "Got it",
		"The Firm", "Blu-ray", "Steelbook", "Got it",
		"The Firm", "Any format", "Got it",
	)
	// Got it starts on what was wished for, leaving the rest to the page.
	for _, link := range []string{
		`href="` + itemSetup(show.ID) + `"`,
		`href="/items/new/setup?format=DVD&item=` + itoa(show.ID) + `&season=3"`,
		`href="/items/new/setup?format=Blu-ray&item=` + itoa(firm.ID) + `"`,
		`href="` + itemSetup(firm.ID) + `"`,
	} {
		assert.Contains(t, body, link)
	}
	assert.NotContains(t, body, "VHS")
	assert.NotContains(t, body, "Dune")

	body = get(srv, "/wishlist?collection=1", kaleb).Body.String()
	assert.Contains(t, body, `<span aria-current="true">Movies</span>`)
	assert.Contains(t, body, `<a href="/wishlist">All</a>`)
	assert.Contains(t, body, "The Firm")
	assert.NotContains(t, body, "The Expanse")
	assert.Contains(t, get(srv, "/wishlist?collection=3", kaleb).Body.String(), "Nothing matches.")
	// An unknown collection is no filter.
	body = get(srv, "/wishlist?collection=bogus", kaleb).Body.String()
	assert.Contains(t, body, `<span aria-current="true">All</span>`)
	assert.Contains(t, body, "The Firm")
}

func TestGotItKeepsSeasonWithoutCount(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, kaleb)
	// A wish lists its own season, so use one that isn't wished for.
	item := addShow(t, svc, 0, nil, nil)
	form := asksForSeasons(t, get(srv, itemSetup(item.ID)+"&season=3&format=DVD", kaleb).Body.String())
	form.Set("save", "seasons")

	// It's kept through a mistake in the count too.
	form.Set("season_count", "nope")
	rec := postForm(srv, "/items/new/setup", kaleb, form)
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	form = asksForSeasons(t, rec.Body.String())

	form.Set("save", "seasons")
	form.Set("season_count", "6")
	rec = postForm(srv, "/items/new/setup", kaleb, form)
	assert.Equal(t, http.StatusSeeOther, rec.Code, rec.Body.String())
	page := setupValues(t, get(srv, rec.Header().Get("Location"), kaleb).Body.String())
	assert.Equal(t, []string{"3"}, page["season"])
	assert.Equal(t, "DVD", page.Get("format"))
}

func TestItemPageFoldsUnownedSeasons(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, kaleb)
	item := addShow(t, svc, 9, []catalog.CopyInput{
		{Format: "DVD", Details: tvSeason(1)},
		{Format: "DVD", Details: tvSeason(6)},
		{Format: "DVD", Details: tvSeason(12)},
	}, []catalog.WantInput{{Details: tvSeason(11)}})
	body := get(srv, "/items/1", kaleb).Body.String()
	grid := `<td colspan="2">—</td><td class="actions"><a href="` + itemSetup(item.ID) + `" data-leaves-editor>Add`
	assertInOrder(t, body,
		"<td>1</td>", "<td>2-5</td>"+grid, "<td>6</td>", "<td>7-9</td>"+grid,
		// Season 10 isn't listed, so 11 isn't part of the run, and it's
		// alone.
		"<td>11</td>", `href="/items/1/copies/new?season=11"`, "<td>12</td>",
	)
	assert.Equal(t, 1, strings.Count(body, `href="/items/1/copies/new?season=`))

	// A form open on one season splits the run around it.
	body = assertCollection(t, htmx(srv, "GET", "/items/1/copies/new?season=3", nil))
	assertInOrder(t, body, "<td>1</td>", "<td>2</td>", "<form", "<td>4-5</td>", "<td>6</td>")
}

func TestDeleteUnusedTitle(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, kaleb)
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{CollectionID: moviesID, Title: "The Firm"}, nil, nil)
	assert.NoError(t, err)
	const path, link = "/items/1/delete", `href="/items/1/delete"`
	confirm := url.Values{"confirm": {"yes"}}
	assert.Contains(t, get(srv, "/items/1/edit", kaleb).Body.String(), link)

	assert.NotContains(t, get(srv, "/items/1", kaleb).Body.String(), link)

	page := get(srv, path, kaleb).Body.String()
	assert.Contains(t, page, "Delete The Firm?")
	assert.Contains(t, page, ">Delete The Firm</button>")

	// A wish or copy keeps it, even one added since the page opened.
	wish, err := svc.AddWant(t.Context(), item.ID, catalog.WantInput{})
	assert.NoError(t, err)
	assert.NotContains(t, get(srv, "/items/1/edit", kaleb).Body.String(), link)
	inUse := get(srv, path, kaleb)
	assert.Equal(t, http.StatusConflict, inUse.Code)
	assert.Contains(t, inUse.Body.String(), "This title has a copy or a wish, so it can't be deleted.")
	assert.Equal(t, http.StatusConflict, postForm(srv, path, kaleb, confirm).Code)
	assert.NoError(t, svc.DeleteWant(t.Context(), wish.ID))
	c, err := svc.AddCopy(t.Context(), item.ID, catalog.CopyInput{})
	assert.NoError(t, err)
	assert.NotContains(t, get(srv, "/items/1/edit", kaleb).Body.String(), link)
	assert.Equal(t, http.StatusConflict, postForm(srv, path, kaleb, confirm).Code)
	assert.NoError(t, svc.DeleteCopy(t.Context(), c.ID))

	// Posting without confirming only asks.
	assert.Equal(t, http.StatusOK, postForm(srv, path, kaleb, url.Values{}).Code)
	rec := postForm(srv, path, kaleb, confirm)
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/", rec.Header().Get("Location"))
	noItems(t, svc)
	assert.Equal(t, http.StatusNotFound, get(srv, path, kaleb).Code)
}

func TestWishlistListsSharedCollections(t *testing.T) {
	srv, svc, movies, _, dans := dansServer(t)
	setMember(t, svc, dans, kaleb, catalog.Viewer)
	empty := addCollection(t, svc, "Dan's TV", "tv", "sub-dan").ID
	setMember(t, svc, empty, kaleb, catalog.Viewer)
	hidden := addCollection(t, svc, "Dan's Secrets", "movie", "sub-dan").ID
	addItem(t, svc, hidden, "Heat", nil, []catalog.WantInput{{Format: "DVD"}})
	addItem(t, svc, dans, "Dune", nil, []catalog.WantInput{{Format: "VHS", Note: "Widescreen"}})
	assertInOrder(t, text(srv, "/wishlist", kaleb), "Nothing on your wishlist.", "Dan's Movies", "Dune", "VHS", "Widescreen")

	addItem(t, svc, movies, "Alien", nil, []catalog.WantInput{{Format: "4K"}})
	body := text(srv, "/wishlist", kaleb)
	assertInOrder(t, body, "Looking for", "Alien", "Got it", ">Dan's Movies</span>", "Dune")
	assert.Equal(t, 1, strings.Count(body, "Got it"))
	for _, name := range []string{"Dan's TV", "Dan's Secrets", "Heat"} {
		assert.NotContains(t, body, name)
	}
	assert.NotContains(t, text(srv, "/wishlist?collection="+itoa(movies), kaleb), "Dune")
}
