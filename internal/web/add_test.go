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

// onlyItem returns the catalog's one item.
func onlyItem(t *testing.T, svc *catalog.Service) catalog.ItemView {
	t.Helper()
	views, err := svc.Search(t.Context(), catalog.SearchQuery{})
	assert.NoError(t, err)
	assert.Equal(t, 1, len(views))
	return views[0]
}

func TestAddPageTitleFromSearch(t *testing.T) {
	srv, _ := lookupServer(t, fakeTMDB{})
	body := get(srv, "/items/new?kind=tv&title=Rock+%26+Roll+%22Live%22", "sub-kaleb").Body.String()
	assert.Contains(t, body, `name="lookup" value="Rock &amp; Roll &#34;Live&#34;"`)
	assert.Contains(t, body, `aria-current="page"`)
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
