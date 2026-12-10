package web_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
)

func TestAddFormDestination(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	body := get(srv, "/items/new", "sub-kaleb").Body.String()
	assert.Contains(t, body, "<h1>Add to collection</h1>")
	assert.Contains(t, body, "Your copy")
	assert.Contains(t, body, ">Add to collection</button>")

	body = get(srv, "/items/new?to=wishlist", "sub-kaleb").Body.String()
	assert.Contains(t, body, "<h1>Add to wishlist</h1>")
	assert.Contains(t, body, `class="panel dashed"`)
	assert.Contains(t, body, "Looking for")
	assert.NotContains(t, body, "Your copy")
	assert.Contains(t, body, ">Add to wishlist</button>")
}

func TestAddFormKeepsTitleAcrossLinks(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	body := get(srv, "/items/new?title=Rock+%26+Roll+%22Live%22", "sub-kaleb").Body.String()
	assert.Contains(t, body, `value="Rock &amp; Roll &#34;Live&#34;"`)
	assert.Contains(t, body, `href="/items/new?kind=tv&amp;title=Rock+%26+Roll+%22Live%22&amp;to=collection"`)
	assert.Contains(t, body, `href="/items/new?kind=movie&amp;title=Rock+%26+Roll+%22Live%22&amp;to=wishlist"`)
	assert.Contains(t, body, `aria-current="page"`)
}

func TestAddToWishlistCreatesEntries(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	rec := postForm(srv, "/items", "sub-kaleb", url.Values{
		"to": {"wishlist"}, "kind": {"tv"}, "title": {"The Rockford Files"},
		"want_seasons": {"1-2"}, "want_note": {"Blu-ray"},
	})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	view, err := svc.GetItem(t.Context(), 1)
	assert.NoError(t, err)
	assert.Equal(t, 0, len(view.Copies))
	assert.Equal(t, 2, len(view.Wants))
	assert.Equal(t, "Blu-ray", view.Wants[1].Note)
}

func TestAddCopyPagePrefillsSeason(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "tv", Title: "Downton Abbey"}, nil, nil)
	assert.NoError(t, err)
	body := get(srv, fmt.Sprintf("/items/%d/copies/new?season=2", item.ID), "sub-kaleb").Body.String()
	assert.Contains(t, body, "<h1>Add a copy of Downton Abbey</h1>")
	assert.Contains(t, fieldBlock(t, body, "season"), `value="2"`)
}

func TestAddWishPage(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "tv", Title: "Downton Abbey"}, nil, nil)
	assert.NoError(t, err)
	body := get(srv, fmt.Sprintf("/items/%d/wishlist/new?season=4", item.ID), "sub-kaleb").Body.String()
	assert.Contains(t, body, "<h1>Add Downton Abbey to the wishlist</h1>")
	assert.Contains(t, fieldBlock(t, body, "want_seasons"), `value="4"`)

	rec := postForm(srv, fmt.Sprintf("/items/%d/wishlist", item.ID), "sub-kaleb", url.Values{
		"household_id": {"1"}, "want_seasons": {"4-5"}, "want_note": {"Blu-ray"},
	})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	view, err := svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)
	assert.Equal(t, 2, len(view.Wants))
}

func TestEditWishRejectsSeveralSeasons(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "tv", Title: "Downton Abbey"}, nil, nil)
	assert.NoError(t, err)
	wish, err := svc.AddWant(t.Context(), item.ID, catalog.WantInput{HouseholdID: 1, Details: json.RawMessage(`{"season":4}`)})
	assert.NoError(t, err)

	body := get(srv, fmt.Sprintf("/wishlist/%d/edit", wish.ID), "sub-kaleb").Body.String()
	assert.Contains(t, fieldBlock(t, body, "want_seasons"), `value="4"`)

	rec := postForm(srv, fmt.Sprintf("/wishlist/%d", wish.ID), "sub-kaleb", url.Values{
		"household_id": {"1"}, "want_seasons": {"4-5"},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Contains(t, fieldBlock(t, rec.Body.String(), "want_seasons"), "edit one season at a time")

	rec = postForm(srv, fmt.Sprintf("/wishlist/%d", wish.ID), "sub-kaleb", url.Values{
		"household_id": {"1"}, "want_seasons": {"5"}, "want_note": {"DVD"},
	})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	got, err := svc.GetWant(t.Context(), wish.ID)
	assert.NoError(t, err)
	assert.Equal(t, `{"season":5}`, string(got.Details))
	assert.Equal(t, "DVD", got.Note)
}

func TestDeleteWish(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: "The Firm"}, nil,
		[]catalog.WantInput{{HouseholdID: 1}})
	assert.NoError(t, err)
	view, err := svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)

	rec := postForm(srv, fmt.Sprintf("/wishlist/%d/delete", view.Wants[0].ID), "sub-kaleb", url.Values{"confirm": {"yes"}})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, fmt.Sprintf("/items/%d", item.ID), rec.Header().Get("Location"))
	view, err = svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)
	assert.Equal(t, 0, len(view.Wants))
}
