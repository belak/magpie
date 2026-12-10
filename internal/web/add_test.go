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
		"household_id": {"1"}, "want_seasons": {"4"}, "want_note": {"Blu-ray"},
	})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	view, err := svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)
	assert.Equal(t, 1, len(view.Wants))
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

func TestAddPageItemOnly(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	body := get(srv, "/items/new", "sub-kaleb").Body.String()
	assert.Contains(t, body, "<h1>Add an item</h1>")
	assert.Contains(t, body, ">Add item</button>")
	for _, gone := range []string{"Your copy", "Looking for", "instead", `name="to"`} {
		assert.NotContains(t, body, gone)
	}
}

func TestAddPageIgnoresTo(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	rec := get(srv, "/items/new?to=wishlist", "sub-kaleb")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "<h1>Add an item</h1>")
}

func TestAddPageKeepsTitleAcrossKindLinks(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	body := get(srv, "/items/new?title=Rock+%26+Roll+%22Live%22", "sub-kaleb").Body.String()
	assert.Contains(t, body, `value="Rock &amp; Roll &#34;Live&#34;"`)
	assert.Contains(t, body, `href="/items/new?kind=tv&amp;title=Rock+%26+Roll+%22Live%22"`)
	assert.Contains(t, body, `aria-current="page"`)
}

func TestAddItemRedirectsToItem(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	rec := postForm(srv, "/items", "sub-kaleb", url.Values{
		"kind": {"movie"}, "title": {"Rocky IV"}, "format": {"DVD"}, "want_seasons": {"4"},
	})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/items/1", rec.Header().Get("Location"))
	view, err := svc.GetItem(t.Context(), 1)
	assert.NoError(t, err)
	assert.Equal(t, 0, len(view.Copies))
	assert.Equal(t, 0, len(view.Wants))
}

func TestAddItemFieldErrors(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	body := postForm(srv, "/items", "sub-kaleb", url.Values{
		"kind": {"tv"}, "title": {"House, M.D."}, "year": {"86"}, "season_count": {"8"},
	}).Body.String()
	assert.Contains(t, fieldBlock(t, body, "year"), "use a four-digit year")
	assert.NotContains(t, fieldBlock(t, body, "title"), `role="alert"`)
	assert.Contains(t, fieldBlock(t, body, "season_count"), `value="8"`)
}

func TestCopyFieldErrors(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	tvShow, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "tv", Title: "House, M.D."}, nil, nil)
	assert.NoError(t, err)
	movie, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: "Rocky IV"}, nil, nil)
	assert.NoError(t, err)

	rec := postForm(srv, fmt.Sprintf("/items/%d/copies", tvShow.ID), "sub-kaleb", url.Values{"household_id": {"1"}, "season": {""}})
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Contains(t, fieldBlock(t, rec.Body.String(), "season"), "pick a season")

	rec = postForm(srv, fmt.Sprintf("/items/%d/copies", movie.ID), "sub-kaleb", url.Values{"household_id": {"1"}, "format": {"Laserdisc"}})
	assert.Contains(t, fieldBlock(t, rec.Body.String(), "format"), "isn&#39;t a Movie format")
}

func TestEditWishRejectsRange(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "tv", Title: "Downton Abbey"}, nil, nil)
	assert.NoError(t, err)
	wish, err := svc.AddWant(t.Context(), item.ID, catalog.WantInput{HouseholdID: 1, Details: json.RawMessage(`{"season":4}`)})
	assert.NoError(t, err)

	rec := postForm(srv, fmt.Sprintf("/wishlist/%d", wish.ID), "sub-kaleb", url.Values{"household_id": {"1"}, "want_seasons": {"4-5"}})
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Contains(t, fieldBlock(t, rec.Body.String(), "want_seasons"), "one season per entry")

	rec = postForm(srv, fmt.Sprintf("/wishlist/%d", wish.ID), "sub-kaleb", url.Values{"household_id": {"1"}, "want_seasons": {"5"}, "want_note": {"DVD"}})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	got, err := svc.GetWant(t.Context(), wish.ID)
	assert.NoError(t, err)
	assert.Equal(t, `{"season":5}`, string(got.Details))
}

func TestDeleteLinkOnEditPage(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: "The Firm"}, nil, nil)
	assert.NoError(t, err)
	path := fmt.Sprintf("/items/%d", item.ID)
	assert.NotContains(t, get(srv, path, "sub-kaleb").Body.String(), path+"/delete")
	assert.Contains(t, get(srv, path+"/edit", "sub-kaleb").Body.String(), `href="`+path+`/delete"`)
}
