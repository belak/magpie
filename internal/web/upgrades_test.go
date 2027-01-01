package web_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
)

func TestToolsLinksToFindUpgrades(t *testing.T) {
	srv, _, _ := newTestServerWithCollections(t, "sub-kaleb")
	body := get(srv, "/tools", "sub-kaleb").Body.String()
	assert.Contains(t, body, `<a href="/tools" aria-current="page">Tools</a>`)
	assert.Contains(t, body, `<h1>Tools</h1>`)
	assert.Contains(t, body, `<a class="result" href="/upgrades"><strong>Find upgrades</strong>`)
}

func TestFindUpgradesScopesSuggestionsBySeason(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, "sub-kaleb")
	item := tvItem(t, svc, "[1,2,3,4,5]", season(1))
	for _, cp := range []struct {
		season int
		format string
	}{{1, "DVD"}, {2, "DVD"}, {2, "VHS"}, {2, "Digital"}, {3, "DVD"}, {5, "DVD"}} {
		_, err := svc.AddCopy(t.Context(), item.ID, catalog.CopyInput{Format: cp.format, Details: tvSeason(cp.season)})
		assert.NoError(t, err)
	}
	_, err := svc.AddWant(t.Context(), item.ID, catalog.WantInput{Details: tvSeason(3)})
	assert.NoError(t, err)

	body := get(srv, "/upgrades", "sub-kaleb").Body.String()
	assert.Contains(t, body, `<a href="/tools" aria-current="location">Tools</a>`)
	assert.NotContains(t, body, "Possible upgrades for")
	for _, n := range []int{2, 5} {
		link := fmt.Sprintf(`href="/upgrades/%d?season=%d"`, item.ID, n)
		assert.Equal(t, 1, strings.Count(body, link))
	}
	for _, n := range []int{1, 3, 4} {
		assert.NotContains(t, body, fmt.Sprintf(`href="/upgrades/%d?season=%d"`, item.ID, n))
	}
	assert.Contains(t, body, "Season 2 · You own DVD, VHS · Suggested: Blu-ray")

	_, err = svc.AddWant(t.Context(), item.ID, catalog.WantInput{})
	assert.NoError(t, err)
	body = get(srv, "/upgrades", "sub-kaleb").Body.String()
	assert.Contains(t, body, "No upgrade suggestions.")
}

func TestReviewUpgradeAddsOnlyTheConfirmedSeason(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, "sub-kaleb")
	item := tvItem(t, svc, "[2,3]")
	for _, n := range []int{2, 3} {
		_, err := svc.AddCopy(t.Context(), item.ID, catalog.CopyInput{
			Format:  "DVD",
			Details: json.RawMessage(fmt.Sprintf(`{"season":%d}`, n)),
		})
		assert.NoError(t, err)
	}
	path := fmt.Sprintf("/upgrades/%d?season=3", item.ID)
	rec := get(srv, path, "sub-kaleb")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "Season 3 · You own DVD")
	assert.Contains(t, rec.Body.String(), `<option value="Blu-ray" selected>`)
	assert.Contains(t, rec.Body.String(), `name="want_note" value=""`)
	assert.Contains(t, rec.Body.String(), `href="/upgrades">Cancel</a>`)
	view, err := svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)
	assert.Equal(t, 0, len(view.Wants))

	form := url.Values{"want_format": {"4K"}, "want_note": {"Used is fine"}, "want_seasons": {"2"}}
	rec = postForm(srv, path, "sub-kaleb", form)
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, fmt.Sprintf("/upgrades?done=%d&season=3#upgrade-%d-3", item.ID, item.ID), rec.Header().Get("Location"))
	body := get(srv, fmt.Sprintf("/upgrades?done=%d&season=3", item.ID), "sub-kaleb").Body.String()
	assertInOrder(t, body, "Season 2 · You own DVD", ">Review", "Season 3 · You own DVD", "Wishlisted")
	assert.NotContains(t, get(srv, "/upgrades", "sub-kaleb").Body.String(), "Season 3 · You own DVD")

	// A stale review can't add the same suggestion twice.
	rec = postForm(srv, path, "sub-kaleb", form)
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	view, err = svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)
	assert.Equal(t, 1, len(view.Wants))
	assert.Equal(t, "4K", view.Wants[0].Format)
	assert.Equal(t, "Used is fine", view.Wants[0].Note)
	assert.Equal(t, `{"season":3}`, string(view.Wants[0].Details))
}

func TestReviewUpgradeInline(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, "sub-kaleb")
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{CollectionID: moviesID, Title: "The Firm"},
		[]catalog.CopyInput{{Format: "DVD"}}, nil)
	assert.NoError(t, err)
	path := fmt.Sprintf("/upgrades/%d", item.ID)
	body := get(srv, "/upgrades", "sub-kaleb").Body.String()
	assert.Contains(t, body, `href="`+path+`" hx-get="`+path+`"`)

	rec := getHTMX(srv, path, "sub-kaleb")
	assert.Equal(t, http.StatusOK, rec.Code)
	body = rec.Body.String()
	assert.NotContains(t, body, "<html")
	assert.Contains(t, body, fmt.Sprintf(`id="upgrade-%d-0"`, item.ID))
	assert.Contains(t, body, `<h2 tabindex="-1" autofocus>Review The Firm</h2>`)
	assert.Contains(t, body, `hx-post="`+path+`"`)
	assert.Contains(t, body, `<option value="Blu-ray" selected>`)
	assert.Contains(t, body, `<option value="">Any format</option>`)
	assert.Contains(t, body, ">Add to wishlist</button>")

	body = getHTMX(srv, path+"?close=1", "sub-kaleb").Body.String()
	assert.NotContains(t, body, `<h2`)
	assert.Contains(t, body, `hx-get="`+path+`" autofocus`)
	view, err := svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)
	assert.Equal(t, 0, len(view.Wants))

	rec = htmx(srv, "POST", path, url.Values{"want_format": {"CD"}, "want_note": {"Used is fine"}})
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `name="want_note" value="Used is fine"`)
	assert.Contains(t, rec.Body.String(), `isn&#39;t a Movie format`)

	rec = htmx(srv, "POST", path, url.Values{

		"want_format": {"4K"}, "want_note": {"Used is fine"},
	})
	assert.Equal(t, http.StatusOK, rec.Code)
	body = rec.Body.String()
	assert.NotContains(t, body, `<html`)
	assert.NotContains(t, body, path)
	assert.Contains(t, body, "Wishlisted")
	assert.Contains(t, get(srv, "/upgrades", "sub-kaleb").Body.String(), "No upgrade suggestions.")
	view, err = svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)
	assert.Equal(t, 1, len(view.Wants))
	assert.Equal(t, "4K", view.Wants[0].Format)
	assert.Equal(t, "Used is fine", view.Wants[0].Note)
}

func TestFindUpgradesSuggestsCDForMusic(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, "sub-kaleb")
	_, err := svc.CreateItem(t.Context(), catalog.ItemInput{CollectionID: musicID, Title: "Romanza"},
		[]catalog.CopyInput{{Format: "Digital"}}, nil)
	assert.NoError(t, err)
	body := get(srv, "/upgrades", "sub-kaleb").Body.String()
	assert.Contains(t, body, "You own Digital · Suggested: CD")
}

func TestDismissUpgrade(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, "sub-kaleb")
	item := addShow(t, svc, 2, []catalog.CopyInput{
		{Format: "DVD", Details: tvSeason(1)},
		{Format: "DVD", Details: tvSeason(2)},
	}, nil)
	const first, second = "Season 1 · You own DVD", "Season 2 · You own DVD"
	path := fmt.Sprintf("/upgrades/%d/dismiss?season=1", item.ID)
	list := func(subject string) string { return get(srv, "/upgrades", subject).Body.String() }
	assert.Contains(t, list(kaleb), `action="`+path+`"`)

	// The row stays, with Undo.
	dismiss, undo := url.Values{"dismissed": {"on"}}, url.Values{"dismissed": {""}}
	for range 2 {
		body := htmx(srv, http.MethodPost, path, dismiss).Body.String()
		assert.True(t, strings.HasPrefix(body, fmt.Sprintf(`<div class="result tool-row" id="upgrade-%d-1"`, item.ID)), body)
		assert.Contains(t, body, "Dismissed")
		assert.Contains(t, body, " autofocus>Undo")
	}
	assert.NotContains(t, list(kaleb), first)
	assert.Contains(t, list(kaleb), second)
	assert.NotContains(t, list("sub-other"), first)

	// A review left open doesn't bring it back.
	assert.Contains(t, htmx(srv, http.MethodPost, fmt.Sprintf("/upgrades/%d?season=1", item.ID), url.Values{}).Body.String(), "Dismissed")
	assert.Equal(t, 0, len(onlyItem(t, svc).Wants))

	assert.Contains(t, htmx(srv, http.MethodPost, path, undo).Body.String(), ">Dismiss")
	assert.Contains(t, list(kaleb), first)

	rec := postForm(srv, path, kaleb, dismiss)
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, fmt.Sprintf("/upgrades?done=%d&season=1#upgrade-%d-1", item.ID, item.ID), rec.Header().Get("Location"))
	assertInOrder(t, get(srv, fmt.Sprintf("/upgrades?done=%d&season=1", item.ID), kaleb).Body.String(), first, "Dismissed", "Undo", second)

	// There's nothing to dismiss on a season without a suggestion.
	rec = postForm(srv, fmt.Sprintf("/upgrades/%d/dismiss?season=9", item.ID), kaleb, dismiss)
	assert.Equal(t, "/upgrades?changed=1", rec.Header().Get("Location"))
	assert.Contains(t, get(srv, "/upgrades?changed=1", kaleb).Body.String(), "That upgrade is no longer suggested.")
}
