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

func TestAddPage(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	body := get(srv, "/items/new", "sub-kaleb").Body.String()
	assert.Contains(t, body, "<h1>Add an item</h1>")
	assert.Contains(t, body, ">Save</button>")
	assert.Contains(t, body, `name="then" value="another"`)
	// No copies to start, so posting the form as loaded adds the item alone.
	assert.Contains(t, body, "Not owned yet.")
	assert.NotContains(t, body, `name="copy.`)
	for _, gone := range []string{"Looking for", "instead", `name="to"`} {
		assert.NotContains(t, body, gone)
	}
}

func TestAddItemWithCopies(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	rec := postForm(srv, "/items", "sub-kaleb", url.Values{
		"kind": {"movie"}, "title": {"The Firm"},
		"copy.0.shown": {"1"}, "copy.0.format": {"DVD"}, "copy.0.ripped": {"on"},
		"copy.1.shown": {"1"}, "copy.1.format": {"Blu-ray"},
	})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	view := onlyItem(t, svc)
	assert.Equal(t, "/items/"+fmt.Sprint(view.Item.ID), rec.Header().Get("Location"))
	got := map[string]string{}
	for _, c := range view.Copies {
		assert.Equal(t, int64(1), c.HouseholdID)
		got[c.Format] = string(c.Details)
	}
	assert.Equal(t, map[string]string{"DVD": `{"ripped":true}`, "Blu-ray": `{"ripped":false}`}, got)
}

func TestAddTVSeasons(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	rec := postForm(srv, "/items", "sub-kaleb", url.Values{
		"kind": {"tv"}, "title": {"Downton Abbey"}, "season_count": {"3"},
		"copy.0.shown": {"1"}, "copy.0.season": {"1"}, "copy.0.format": {"DVD"},
		"copy.1.shown": {"1"}, "copy.1.season": {"3"}, "copy.1.format": {"Blu-ray"}, "copy.1.ripped": {"on"},
	})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	got := map[string]string{}
	for _, c := range onlyItem(t, svc).Copies {
		got[string(c.Details)] = c.Format
	}
	assert.Equal(t, map[string]string{
		`{"season":1,"ripped":false}`: "DVD",
		`{"season":3,"ripped":true}`:  "Blu-ray",
	}, got)
}

func TestAddTVCopyNeedsSeason(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	rec := postForm(srv, "/items", "sub-kaleb", url.Values{
		"kind": {"tv"}, "title": {"Downton Abbey"},
		"copy.0.shown": {"1"}, "copy.0.season": {""}, "copy.0.format": {"DVD"},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Contains(t, rec.Body.String(), "pick a season")
	// The copy stays on the page to fix.
	assert.Contains(t, rowOf(t, rec.Body.String(), "copy.0.format"), `<option value="DVD" selected>`)
	views, err := svc.Search(t.Context(), catalog.SearchQuery{})
	assert.NoError(t, err)
	assert.Equal(t, 0, len(views))
}

func TestAddCopiesPanel(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	panel := func(q url.Values) string {
		return getHTMX(srv, "/items/new/copies?"+q.Encode(), "sub-kaleb").Body.String()
	}

	body := panel(url.Values{"kind": {"tv"}})
	assert.Contains(t, body, "Set the number of seasons to add copies.")

	// Seasons without a copy are gap rows with their own Add, and TV has
	// no header Add.
	body = panel(url.Values{"kind": {"tv"}, "season_count": {"2"}})
	assert.Contains(t, body, `name="add" value="2"`)
	assert.NotContains(t, body, `name="add" value=""`)
	assert.NotContains(t, body, `name="copy.`)
	assert.Contains(t, body, `hx-include="#draft-copy-kind, #kind-details [name='season_count'], #new-copies"`)
	assert.NotContains(t, body, "closest form")

	// Adding to season 2 starts like the last copy.
	body = panel(url.Values{
		"kind": {"tv"}, "season_count": {"2"}, "add": {"2"},
		"copy.0.shown": {"1"}, "copy.0.season": {"1"}, "copy.0.format": {"VHS"},
	})
	assert.Contains(t, body, `name="copy.1.season" value="2"`)
	assert.Contains(t, rowOf(t, body, "copy.1.format"), `<option value="VHS" selected>`)
	assert.NotContains(t, body, `name="add" value="2"`)

	// Removing drops just that copy.
	body = panel(url.Values{
		"kind": {"movie"}, "remove": {"0"},
		"copy.0.shown": {"1"}, "copy.0.format": {"VHS"},
		"copy.1.shown": {"1"}, "copy.1.format": {"DVD"},
	})
	assert.NotContains(t, body, `name="copy.0.`)
	assert.Contains(t, rowOf(t, body, "copy.1.format"), `<option value="DVD" selected>`)

	// The first copy of a later add starts like the last add's.
	body = panel(url.Values{"kind": {"movie"}, "add": {""}, "default_format": {"Blu-ray"}})
	assert.Contains(t, rowOf(t, body, "copy.0.format"), `<option value="Blu-ray" selected>`)
}

func TestAddAnother(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	rec := postForm(srv, "/items", "sub-kaleb", url.Values{
		"kind": {"movie"}, "title": {"The Firm"}, "then": {"another"},
		"copy.0.shown": {"1"}, "copy.0.format": {"Blu-ray"},
	})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	view := onlyItem(t, svc)
	next := rec.Header().Get("Location")
	assert.Equal(t, fmt.Sprintf("/items/new?added=%d&format=Blu-ray&kind=movie", view.Item.ID), next)

	body := get(srv, next, "sub-kaleb").Body.String()
	assert.Contains(t, body, fmt.Sprintf(`Added <a href="/items/%d">The Firm</a>.`, view.Item.ID))
	assert.Contains(t, body, `name="default_format" value="Blu-ray"`)
	assert.NotContains(t, body, `name="copy.`)
}

// onlyItem returns the catalog's one item.
func onlyItem(t *testing.T, svc *catalog.Service) catalog.ItemView {
	t.Helper()
	views, err := svc.Search(t.Context(), catalog.SearchQuery{})
	assert.NoError(t, err)
	assert.Equal(t, 1, len(views))
	return views[0]
}

// rowOf returns the markup from the input named name to the end of its
// table cell.
func rowOf(t *testing.T, body, name string) string {
	t.Helper()
	start := strings.Index(body, `name="`+name+`"`)
	assert.True(t, start >= 0, "no input named %s", name)
	end := strings.Index(body[start:], "</td>")
	assert.True(t, end >= 0)
	return body[start : start+end]
}

func TestAddPageIgnoresTo(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	rec := get(srv, "/items/new?to=wishlist", "sub-kaleb")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "<h1>Add an item</h1>")
}

func TestAddPageTitleFromSearch(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	body := get(srv, "/items/new?title=Rock+%26+Roll+%22Live%22", "sub-kaleb").Body.String()
	assert.Contains(t, body, `value="Rock &amp; Roll &#34;Live&#34;"`)
	assert.Contains(t, body, `formaction="/items/new?kind=tv"`)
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

func TestSharedTitleCannotBeDeletedFromWeb(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: "The Firm"}, nil, nil)
	assert.NoError(t, err)
	path := fmt.Sprintf("/items/%d", item.ID)
	assert.NotContains(t, get(srv, path, "sub-kaleb").Body.String(), path+"/delete")
	assert.NotContains(t, get(srv, path+"/edit", "sub-kaleb").Body.String(), path+"/delete")
	assert.Equal(t, http.StatusNotFound, get(srv, path+"/delete", "sub-kaleb").Code)
	rec := postForm(srv, path+"/delete", "sub-kaleb", url.Values{"confirm": {"yes"}})
	assert.Equal(t, http.StatusNotFound, rec.Code)
	_, err = svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)
}
