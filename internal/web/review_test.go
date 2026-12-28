package web_test

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
)

func TestInlineCopyEditCanDelete(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: "The Firm"},
		[]catalog.CopyInput{{HouseholdID: 1, Format: "DVD"}}, nil)
	assert.NoError(t, err)
	view, err := svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)

	body := getHTMX(srv, fmt.Sprintf("/copies/%d/edit", view.Copies[0].ID), "sub-kaleb").Body.String()
	assert.Contains(t, body, fmt.Sprintf(`href="/copies/%d/delete"`, view.Copies[0].ID))
}

// addMovies adds "Movie 000" and on, with a copy of each for household 1.
func addMovies(t *testing.T, svc *catalog.Service, n int) {
	t.Helper()
	for i := range n {
		_, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: fmt.Sprintf("Movie %03d", i)},
			[]catalog.CopyInput{{HouseholdID: 1}}, nil)
		assert.NoError(t, err)
	}
}

func TestListShowsMore(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	addMovies(t, svc, 120)

	body := get(srv, "/?household=1&kind=movie", "sub-kaleb").Body.String()
	assert.Contains(t, body, "<span>50 of 120 items</span>")
	assert.Contains(t, body, "Movie 049")
	assert.NotContains(t, body, "Movie 050")
	// The filters stay, and a page without scripts opens at the new rows.
	next := "/?household=1&amp;kind=movie&amp;limit=100"
	assert.Contains(t, body, `href="`+next+`#more"`)
	assert.Contains(t, body, `hx-get="`+next+`"`)

	path := html.UnescapeString(next)
	body = get(srv, path, "sub-kaleb").Body.String()
	assert.Contains(t, body, "<span>100 of 120 items</span>")
	assert.Equal(t, 1, strings.Count(body, `id="more"`))
	assert.True(t, strings.Index(body, "Movie 049") < strings.Index(body, `id="more"`))
	assert.True(t, strings.Index(body, `id="more"`) < strings.Index(body, "Movie 050"))
	assert.Equal(t, 1, strings.Count(body, " autofocus")) // only the search box

	// Focus moves to the first new row, since Show more is gone.
	body = getHTMX(srv, path, "sub-kaleb").Body.String()
	assert.Contains(t, body, ` autofocus id="more"`)

	body = get(srv, "/?limit=150", "sub-kaleb").Body.String()
	assert.Contains(t, body, "<span>120 items</span>")
	assert.NotContains(t, body, "Show more")
}

func TestListIgnoresBadLimit(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	addMovies(t, svc, 60)
	for _, limit := range []string{"0", "-5", "7", "x"} {
		assert.Contains(t, get(srv, "/?limit="+limit, "sub-kaleb").Body.String(), "50 of 60 items", limit)
	}
}

func TestTextSearchIsCapped(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	addMovies(t, svc, 55)
	body := get(srv, "/?q=movie", "sub-kaleb").Body.String()
	assert.Contains(t, body, "Showing the first 50")
	assert.NotContains(t, body, "Movie 054")
	assert.NotContains(t, body, "Show more")
}

func TestSearchAnnouncesCount(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	addMovies(t, svc, 55)
	_, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: "Gladiator"}, nil, nil)
	assert.NoError(t, err)

	// The live region is on the page before anything is put in it.
	assert.Contains(t, get(srv, "/", "sub-kaleb").Body.String(), `<p id="result-count" class="sr-only" role="status"></p>`)
	for path, want := range map[string]string{
		"/":                         "50 of 56 items",
		"/?q=movie":                 "First 50 items",
		"/?q=gladiator":             "1 item",
		"/?q=gladiator&household=1": "Nothing matches these filters. 1 hidden by your filters.",
		"/?q=zebra":                 "Nothing matches.",
		"/?kind=music":              "Nothing matches these filters.",
	} {
		assert.Contains(t, getHTMX(srv, path, "sub-kaleb").Body.String(),
			`<div hx-swap-oob="innerHTML:#result-count">`+want+`</div>`, path)
	}
}

func TestTextSearchSortsBySortTitle(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	titles := []string{
		"Austin Powers: International Man of Mystery",
		"Austin Powers: The Spy Who Shagged Me",
		"Austin Powers in Goldmember",
	}
	for i, title := range titles {
		_, err := svc.CreateItem(t.Context(), catalog.ItemInput{
			Kind: "movie", Title: title, SortTitle: fmt.Sprintf("Austin Powers %d", i+1),
		}, nil, nil)
		assert.NoError(t, err)
	}

	body := get(srv, "/?q=austin+powers", "sub-kaleb").Body.String()
	last := -1
	for _, title := range titles {
		at := strings.Index(body, title)
		assert.True(t, at > last, "%q is missing or out of order", title)
		last = at
	}
}

func TestTextSearchSortsNumbersByValue(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	for _, title := range []string{"Volume 10", "Volume 9"} {
		_, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: title}, nil, nil)
		assert.NoError(t, err)
	}
	body := get(srv, "/?q=volume", "sub-kaleb").Body.String()
	assert.True(t, strings.Index(body, "Volume 9") < strings.Index(body, "Volume 10"), body)
}

func TestSearchDoesNotPushHistory(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	body := get(srv, "/", "sub-kaleb").Body.String()
	assert.Contains(t, body, `hx-replace-url="true"`)
	assert.NotContains(t, body, "hx-push-url")
}

func TestHistoryRestoreGetsFullPage(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	req := httptest.NewRequest("GET", "/?q=x", nil)
	req.Header.Set("HX-Request", "true")
	req.Header.Set("HX-History-Restore-Request", "true")
	rec := do(srv, req, "sub-kaleb")
	assert.True(t, strings.Contains(rec.Body.String(), "<html"))
	assert.Equal(t, "HX-Request", rec.Header().Get("Vary"))
}

func TestInlineCopySaveRefreshesTable(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{
		Kind: "tv", Title: "Downton Abbey", Details: json.RawMessage(`{"seasons":[1,2,3]}`),
	}, []catalog.CopyInput{{HouseholdID: 1, Format: "DVD", Details: json.RawMessage(`{"season":1}`)}}, nil)
	assert.NoError(t, err)
	view, err := svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)

	form := url.Values{"household_id": {"1"}, "format": {"DVD"}, "season": {"3"}}
	req := httptest.NewRequest("POST", fmt.Sprintf("/copies/%d", view.Copies[0].ID), strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	body := do(srv, req, "sub-kaleb").Body.String()
	assert.Contains(t, body, `id="copies"`)
	assert.Contains(t, body, "<td>1-2</td>")
	assert.Contains(t, body, "<td>3</td><td>DVD </td>")
}

func TestInlineCopySaveErrorKeepsEditorOpen(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: "The Firm"},
		[]catalog.CopyInput{{HouseholdID: 1, Format: "DVD"}}, nil)
	assert.NoError(t, err)
	view, err := svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)

	form := url.Values{"household_id": {"1"}, "format": {"Laserdisc"}}
	req := httptest.NewRequest("POST", fmt.Sprintf("/copies/%d", view.Copies[0].ID), strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	rec := do(srv, req, "sub-kaleb")
	body := assertCollection(t, rec)
	assert.Contains(t, body, "Laserdisc")
	assert.Contains(t, body, `hx-post="/copies/1"`)
}

func TestDeleteWishShowsSeason(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "tv", Title: "Downton Abbey"}, nil,
		[]catalog.WantInput{
			{HouseholdID: 1, Note: "Blu-ray", Details: json.RawMessage(`{"season":7}`)},
			{HouseholdID: 1, Details: json.RawMessage(`{}`)},
		})
	assert.NoError(t, err)
	view, err := svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)

	body := get(srv, fmt.Sprintf("/wishlist/%d/delete", view.Wants[0].ID), "sub-kaleb").Body.String()
	assert.Contains(t, body, "Season 7, Any format, Blu-ray (yours)")
	body = get(srv, fmt.Sprintf("/wishlist/%d/delete", view.Wants[1].ID), "sub-kaleb").Body.String()
	assert.Contains(t, body, "All seasons, Any format (yours)")
}

func TestTVNothingOwnedNoSeasons(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "tv", Title: "The Rockford Files"}, nil,
		[]catalog.WantInput{{HouseholdID: 1, Details: json.RawMessage(`{}`)}})
	assert.NoError(t, err)
	body := get(srv, fmt.Sprintf("/items/%d", item.ID), "sub-kaleb").Body.String()
	assert.Contains(t, body, "Not owned yet.")
}
