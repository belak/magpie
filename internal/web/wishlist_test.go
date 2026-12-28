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
	srv, svc := newTestServerWithHousehold(t, kaleb, "Kaleb & Sereina")
	cedar, err := svc.CreateHousehold(t.Context(), "Cedar")
	assert.NoError(t, err)
	assert.Contains(t, get(srv, "/wishlist", kaleb).Body.String(), "Nothing on your wishlist.")

	show := addShow(t, svc, 6, nil, []catalog.WantInput{
		{HouseholdID: 1, Details: tvSeason(0)},
		{HouseholdID: 1, Format: "DVD", Details: tvSeason(3)},
		{HouseholdID: cedar.ID, Format: "VHS", Details: tvSeason(4)},
	})
	firm, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: "The Firm"}, nil,
		[]catalog.WantInput{{HouseholdID: 1, Format: "Blu-ray", Note: "Steelbook"}, {HouseholdID: 1}})
	assert.NoError(t, err)
	_, err = svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: "Dune"}, nil,
		[]catalog.WantInput{{HouseholdID: cedar.ID}})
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

	body = get(srv, "/wishlist?kind=movie", kaleb).Body.String()
	assert.Contains(t, body, `<span aria-current="true">Movie</span>`)
	assert.Contains(t, body, `<a href="/wishlist">All</a>`)
	assert.Contains(t, body, "The Firm")
	assert.NotContains(t, body, "The Expanse")
	assert.Contains(t, get(srv, "/wishlist?kind=music", kaleb).Body.String(), "Nothing matches.")
	// An unknown kind is no filter.
	body = get(srv, "/wishlist?kind=bogus", kaleb).Body.String()
	assert.Contains(t, body, `<span aria-current="true">All</span>`)
	assert.Contains(t, body, "The Firm")
}

func TestGotItKeepsSeasonWithoutCount(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, kaleb, "Kaleb & Sereina")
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
	srv, svc := newTestServerWithHousehold(t, kaleb, "Kaleb & Sereina")
	item := addShow(t, svc, 9, []catalog.CopyInput{
		{HouseholdID: 1, Format: "DVD", Details: tvSeason(1)},
		{HouseholdID: 1, Format: "DVD", Details: tvSeason(6)},
		{HouseholdID: 1, Format: "DVD", Details: tvSeason(12)},
	}, []catalog.WantInput{{HouseholdID: 1, Details: tvSeason(11)}})
	body := get(srv, "/items/1", kaleb).Body.String()
	grid := `<td colspan="3">—</td><td class="actions"><a href="` + itemSetup(item.ID) + `" data-leaves-editor>Add`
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

func TestItemPageAddsToAnotherHouseholdsSeason(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, kaleb, "Kaleb & Sereina")
	cedar, err := svc.CreateHousehold(t.Context(), "Cedar")
	assert.NoError(t, err)
	addShow(t, svc, 2, []catalog.CopyInput{
		{HouseholdID: cedar.ID, Format: "DVD", Details: tvSeason(1)},
		{HouseholdID: cedar.ID, Format: "Blu-ray", Details: tvSeason(1)},
		{HouseholdID: 1, Format: "DVD", Details: tvSeason(2)},
		{HouseholdID: cedar.ID, Format: "DVD", Details: tvSeason(2)},
	}, nil)
	const add = `href="/items/1/copies/new?season=1"`
	body := get(srv, "/items/1", kaleb).Body.String()
	assert.Equal(t, 1, strings.Count(body, add))
	assert.NotContains(t, body, "copies/new?season=2")

	// The form goes under Cedar's copies, which stay.
	body = assertCollection(t, htmx(srv, "GET", "/items/1/copies/new?season=1", nil))
	assertInOrder(t, body, "<table>", "<td>DVD </td>", "<td>Blu-ray </td>", "<form", "<td>2</td>")
	assert.NotContains(t, body, add)
	body = assertCollection(t, htmx(srv, "POST", "/items/1/copies", url.Values{"at": {"1"}, "season": {""}}))
	assertInOrder(t, body, "<td>Blu-ray </td>", "pick a season", "<td>2</td>")

	body = assertCollection(t, htmx(srv, "POST", "/items/1/copies", url.Values{"at": {"1"}, "season": {"1"}, "format": {"4K"}}))
	assert.NotContains(t, body, "copies/new?season=")
	assert.Equal(t, []string{"DVD 2", "4K 1"}, holdings(t, svc, 1, 1))
}

func TestDeleteUnusedTitle(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, kaleb, "Kaleb & Sereina")
	cedar, err := svc.CreateHousehold(t.Context(), "Cedar")
	assert.NoError(t, err)
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: "The Firm"}, nil, nil)
	assert.NoError(t, err)
	const path, link = "/items/1/delete", `href="/items/1/delete"`
	confirm := url.Values{"confirm": {"yes"}}
	assert.Contains(t, get(srv, "/items/1/edit", kaleb).Body.String(), link)

	assert.NotContains(t, get(srv, "/items/1", kaleb).Body.String(), link)

	page := get(srv, path, kaleb).Body.String()
	assert.Contains(t, page, "Delete The Firm?")
	assert.Contains(t, page, ">Delete The Firm</button>")

	// Anyone's wish or copy keeps it, even one added since the page opened.
	wish, err := svc.AddWant(t.Context(), item.ID, catalog.WantInput{HouseholdID: cedar.ID})
	assert.NoError(t, err)
	assert.NotContains(t, get(srv, "/items/1/edit", kaleb).Body.String(), link)
	assert.Equal(t, http.StatusConflict, get(srv, path, kaleb).Code)
	assert.Equal(t, http.StatusConflict, postForm(srv, path, kaleb, confirm).Code)
	assert.NoError(t, svc.DeleteWant(t.Context(), wish.ID, cedar.ID))
	c, err := svc.AddCopy(t.Context(), item.ID, catalog.CopyInput{HouseholdID: cedar.ID})
	assert.NoError(t, err)
	assert.NotContains(t, get(srv, "/items/1/edit", kaleb).Body.String(), link)
	assert.Equal(t, http.StatusConflict, postForm(srv, path, kaleb, confirm).Code)
	assert.NoError(t, svc.DeleteCopy(t.Context(), c.ID, cedar.ID))

	// Posting without confirming only asks.
	assert.Equal(t, http.StatusOK, postForm(srv, path, kaleb, url.Values{}).Code)
	rec := postForm(srv, path, kaleb, confirm)
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/", rec.Header().Get("Location"))
	noItems(t, svc)
	assert.Equal(t, http.StatusNotFound, get(srv, path, kaleb).Code)
}
