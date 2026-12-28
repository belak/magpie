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

func TestAddPage(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	body := get(srv, "/items/new?kind=tv", "sub-kaleb").Body.String()
	assert.Contains(t, body, "<h1>Add an item</h1>")
	assert.Contains(t, body, ">Save</button>")
	assert.Contains(t, body, `name="then" value="another"`)
	// No copies to start, so posting the form as loaded adds the item alone.
	assert.Contains(t, body, "Not owned yet.")
	assert.NotContains(t, body, `name="copy.`)
	assert.Contains(t, body, `id="wishlist"`)
	assert.NotContains(t, body, `name="wish.`)
	for _, gone := range []string{"instead", `name="to"`} {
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
	assert.Contains(t, rec.Body.String(), `<span role="alert">pick a season</span>`)
	// The copy stays on the page to fix.
	assert.Contains(t, fieldBlock(t, rec.Body.String(), "format"), `<option value="DVD" selected>`)
	views, err := svc.Search(t.Context(), catalog.SearchQuery{})
	assert.NoError(t, err)
	assert.Equal(t, 0, len(views))
}

func TestAddAnother(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	rec := postForm(srv, "/items", "sub-kaleb", url.Values{
		"kind": {"tv"}, "title": {"Columbo"}, "then": {"another"},
		"copy.0.shown": {"1"}, "copy.0.season": {"1"}, "copy.0.format": {"Blu-ray"},
	})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	view := onlyItem(t, svc)
	next := rec.Header().Get("Location")
	assert.Equal(t, fmt.Sprintf("/items/new?added=%d&format=Blu-ray&kind=tv", view.Item.ID), next)

	body := get(srv, next, "sub-kaleb").Body.String()
	assert.Contains(t, body, fmt.Sprintf(`Added <a href="/items/%d">Columbo</a>.`, view.Item.ID))
	assert.Contains(t, body, `name="default_format" value="Blu-ray"`)
	assert.NotContains(t, body, `name="copy.`)
}

func TestAddItemWithWishes(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	rec := postForm(srv, "/items", "sub-kaleb", url.Values{
		"kind": {"tv"}, "title": {"Downton Abbey"}, "season_count": {"3"},
		"copy.0.shown": {"1"}, "copy.0.season": {"1"}, "copy.0.format": {"DVD"},
		"wish.0.shown": {"1"}, "wish.0.season": {"2"}, "wish.0.format": {"Blu-ray"}, "wish.0.note": {"box set"},
		"wish.1.shown": {"1"}, "wish.1.season": {""}, "wish.1.format": {""},
	})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	view := onlyItem(t, svc)
	assert.Equal(t, 1, len(view.Copies))
	got := map[string]string{}
	for _, w := range view.Wants {
		assert.Equal(t, int64(1), w.HouseholdID)
		got[string(w.Details)] = w.Format + "/" + w.Note
	}
	assert.Equal(t, map[string]string{`{"season":2}`: "Blu-ray/box set", `{}`: "/"}, got)
}

func TestAddWishErrorKeepsDraft(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	rec := postForm(srv, "/items", "sub-kaleb", url.Values{
		"kind": {"tv"}, "title": {"Downton Abbey"},
		"wish.0.shown": {"1"}, "wish.0.season": {"4-5"}, "wish.0.format": {"DVD"}, "wish.0.note": {"box set"},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, `<span role="alert">one season per entry</span>`)
	assert.Contains(t, fieldBlock(t, body, "want_seasons"), `value="4-5"`)
	assert.Contains(t, fieldBlock(t, body, "want_format"), `<option value="DVD" selected>`)
	assert.Contains(t, fieldBlock(t, body, "want_note"), `value="box set"`)
	views, err := svc.Search(t.Context(), catalog.SearchQuery{})
	assert.NoError(t, err)
	assert.Equal(t, 0, len(views))
}

func TestAddAnotherKeepsWishFormat(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	rec := postForm(srv, "/items", "sub-kaleb", url.Values{
		"kind": {"tv"}, "title": {"Columbo"}, "then": {"another"},
		"wish.0.shown": {"1"}, "wish.0.format": {"Blu-ray"}, "wish.0.note": {"steelbook"},
	})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	next := rec.Header().Get("Location")
	assert.Equal(t, "/items/new?added=1&kind=tv&wish_format=Blu-ray", next)
	body := get(srv, next, "sub-kaleb").Body.String()
	assert.Contains(t, body, `name="default_wish_format" value="Blu-ray"`)
	assert.NotContains(t, body, `name="wish.`)
}

// onlyItem returns the catalog's one item.
func onlyItem(t *testing.T, svc *catalog.Service) catalog.ItemView {
	t.Helper()
	views, err := svc.Search(t.Context(), catalog.SearchQuery{})
	assert.NoError(t, err)
	assert.Equal(t, 1, len(views))
	return views[0]
}

func TestAddPageIgnoresTo(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	rec := get(srv, "/items/new?kind=tv&to=wishlist", "sub-kaleb")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "<h1>Add an item</h1>")
}

func TestAddPageTitleFromSearch(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	body := get(srv, "/items/new?kind=tv&title=Rock+%26+Roll+%22Live%22", "sub-kaleb").Body.String()
	assert.Contains(t, body, `value="Rock &amp; Roll &#34;Live&#34;"`)
	assert.Contains(t, body, `formaction="/items/new?kind=movie"`)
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

// draft posts one step of the add page's unsaved copies and wishlist.
func draft(t *testing.T, srv http.Handler, step string, form url.Values) string {
	t.Helper()
	q := url.Values{"draft": {step}}
	for k, v := range form {
		q[k] = v
	}
	return assertCollection(t, htmx(srv, "POST", "/items/new/collection", q))
}

func TestDraftCopyOpensInPlace(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	saved := url.Values{
		"kind": {"tv"}, "season_count": {"3"},
		"copy.0.shown": {"1"}, "copy.0.season": {"1"}, "copy.0.format": {"VHS"}, "copy.0.ripped": {"on"}, "copy.0.notes": {"box set"},
	}
	body := draft(t, srv, "copy.new.2", saved)
	// Between seasons 1 and 3, starting like the last copy but its note.
	assertInOrder(t, body, "<td>1</td>", `name="season"`, "<td>3</td>")
	assert.Contains(t, fieldBlock(t, body, "season"), `value="2"`)
	assert.Contains(t, fieldBlock(t, body, "format"), `<option value="VHS" selected>`)
	assert.Contains(t, fieldBlock(t, body, "ripped"), "checked")
	assert.Contains(t, fieldBlock(t, body, "copy_notes"), `value=""`)

	body = draft(t, srv, "copy.edit.0", saved)
	assertInOrder(t, body, "<thead>", `name="season"`, "<td>2</td>")
	assert.Contains(t, fieldBlock(t, body, "copy_notes"), `value="box set"`)
	assert.NotContains(t, body, "<td>1</td>")
	// Still there to cancel back to.
	assert.Contains(t, body, `name="copy.0.format" value="VHS"`)
}

func TestDraftStartsLikeLastAdd(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	form := url.Values{"kind": {"movie"}, "default_format": {"DVD"}, "default_ripped": {"on"}, "default_wish_format": {"4K"}}
	body := draft(t, srv, "copy.new", form)
	assert.Contains(t, fieldBlock(t, body, "format"), `<option value="DVD" selected>`)
	assert.Contains(t, fieldBlock(t, body, "ripped"), "checked")
	body = draft(t, srv, "wish.new", form)
	assert.Contains(t, fieldBlock(t, body, "want_format"), `<option value="4K" selected>`)
}

// openCopy is a form with a new copy being filled in.
func openCopy(season string) url.Values {
	return url.Values{
		"kind": {"tv"}, "title": {"Downton Abbey"}, "season_count": {"3"}, "editing": {"copy"}, "at": {"1"},
		"season": {season}, "format": {"DVD"}, "copy_notes": {"box set"},
	}
}

func TestDraftSave(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	body := draft(t, srv, "save", openCopy("1"))
	assert.Contains(t, body, `<td>1</td><td>DVD <div class="muted">box set</div></td>`)
	assert.NotContains(t, body, `name="editing"`)

	body = draft(t, srv, "save", openCopy(""))
	assert.Contains(t, body, "pick a season")
	assert.Contains(t, fieldBlock(t, body, "copy_notes"), `value="box set"`)
	assertInOrder(t, body, "<thead>", `name="season"`, "<td>2</td>")
}

func TestDraftOpeningAnotherKeepsTheFirst(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	body := draft(t, srv, "copy.new.2", openCopy("1"))
	assert.Contains(t, body, `name="copy.0.season" value="1"`)
	assert.Contains(t, fieldBlock(t, body, "season"), `value="2"`)

	// An invalid one stays open instead.
	body = draft(t, srv, "wish.new", openCopy(""))
	assert.Contains(t, body, "pick a season")
	assert.NotContains(t, body, `name="want_format"`)
}

func TestDraftCancelAndRemove(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	assert.NotContains(t, draft(t, srv, "cancel", openCopy("1")), `name="copy.0.`)

	form := url.Values{
		"kind": {"movie"}, "editing": {"wish"}, "editing_index": {"0"}, "want_format": {"4K"},
		"wish.0.shown": {"1"}, "wish.0.format": {"VHS"},
		"wish.1.shown": {"1"}, "wish.1.format": {"DVD"},
	}
	body := draft(t, srv, "cancel", form)
	assert.Contains(t, body, `name="wish.0.format" value="VHS"`)
	body = draft(t, srv, "save", form)
	assert.Contains(t, body, `name="wish.0.format" value="4K"`)
	body = draft(t, srv, "remove", form)
	assert.NotContains(t, body, `name="wish.0.`)
	assert.Contains(t, body, `name="wish.1.format" value="DVD"`)
}

func TestDraftSeasonChangeKeepsOpenForm(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	body := draft(t, srv, "", openCopy("1"))
	assert.Contains(t, fieldBlock(t, body, "copy_notes"), `value="box set"`)
	assert.Contains(t, body, "<td>3</td>")
	assert.NotContains(t, body, "data-focus")
}

func TestAddItemSavesOpenForm(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	rec := postForm(srv, "/items", "sub-kaleb", openCopy(""))
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Contains(t, rec.Body.String(), "pick a season")

	rec = postForm(srv, "/items", "sub-kaleb", openCopy("2"))
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	view := onlyItem(t, svc)
	assert.Equal(t, 1, len(view.Copies))
	assert.Equal(t, "box set", view.Copies[0].Notes)
	assert.Equal(t, `{"season":2,"ripped":false}`, string(view.Copies[0].Details))
}

func TestDraftCollectionRejectsForeignImport(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	rec := htmx(srv, "POST", "/items/new/collection", url.Values{"kind": {"movie"}, "import": {"99"}})
	assert.Equal(t, http.StatusNotFound, rec.Code)
}
