package web_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
)

func TestAddItemValidationKeepsInput(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	rec := postForm(srv, "/items", "sub-kaleb", url.Values{
		"kind": {"movie"}, "title": {"Rocky IV"}, "year": {"86"},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Contains(t, rec.Body.String(), `value="Rocky IV"`)
	assert.Contains(t, rec.Body.String(), "four-digit year")

	rec = postForm(srv, "/items", "sub-kaleb", url.Values{
		"kind": {"movie"}, "title": {"Rocky IV"}, "year": {"nineteen"},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
}

func TestEditItem(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: "Harry Potter and the Sorcerer's Stone"}, nil, nil)
	assert.NoError(t, err)

	path := fmt.Sprintf("/items/%d", item.ID)
	edit := get(srv, path+"/edit", "sub-kaleb").Body.String()
	assert.Contains(t, edit, `value="Harry Potter and the Sorcerer&#39;s Stone"`)
	assert.NotContains(t, edit, `name="kind"`)
	rec := postForm(srv, path, "sub-kaleb", url.Values{
		"title": {"Harry Potter and the Sorcerer's Stone"}, "sort_title": {"Harry Potter 1"},
	})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	view, err := svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)
	assert.Equal(t, "Harry Potter 1", view.Item.SortTitle)
}

func TestDeleteItemNeedsConfirm(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: "The Firm"}, nil, nil)
	assert.NoError(t, err)
	path := fmt.Sprintf("/items/%d/delete", item.ID)

	rec := postForm(srv, path, "sub-kaleb", nil)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "<h1>Delete The Firm?</h1>")
	_, err = svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)

	rec = postForm(srv, path, "sub-kaleb", url.Values{"confirm": {"yes"}})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	_, err = svc.GetItem(t.Context(), item.ID)
	assert.IsError(t, err, catalog.ErrNotFound)
}

func TestEditCopyHTMXReturnsCollectionEditor(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: "Falling Down"},
		[]catalog.CopyInput{{HouseholdID: 1, Format: "VHS"}}, nil)
	assert.NoError(t, err)
	view, err := svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)
	path := fmt.Sprintf("/copies/%d", view.Copies[0].ID)

	rec := getHTMX(srv, path+"/edit", "sub-kaleb")
	assert.Contains(t, assertCollection(t, rec), `hx-post="`+path+`"`)
	assert.Contains(t, get(srv, path+"/edit", "sub-kaleb").Body.String(), "<html")

	form := url.Values{"household_id": {"1"}, "format": {"DVD"}, "ripped": {"on"}}
	req := httptest.NewRequest("POST", path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	rec = do(srv, req, "sub-kaleb")
	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, `id="copies"`)
	assert.Contains(t, body, `<td>DVD</td><td><span class="ripped">✓</span></td>`)

	rec = postForm(srv, path, "sub-kaleb", url.Values{"household_id": {"1"}, "format": {"Laserdisc"}})
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
}

func TestAddAndDeleteCopy(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "music", Title: "Romanza"}, nil, nil)
	assert.NoError(t, err)
	rec := postForm(srv, fmt.Sprintf("/items/%d/copies", item.ID), "sub-kaleb", url.Values{
		"household_id": {"1"}, "format": {"CD"},
	})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	view, err := svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)
	assert.Equal(t, 1, len(view.Copies))

	rec = postForm(srv, fmt.Sprintf("/copies/%d/delete", view.Copies[0].ID), "sub-kaleb", url.Values{"confirm": {"yes"}})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	view, err = svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)
	assert.Equal(t, 0, len(view.Copies))
}

func fieldBlock(t *testing.T, body, name string) string {
	t.Helper()
	i := strings.Index(body, `name="`+name+`"`)
	assert.True(t, i >= 0, "no field %q", name)
	rest := body[i:]
	j := len(rest)
	for _, end := range []string{"</p>", "</div>"} {
		if k := strings.Index(rest, end); k >= 0 && k < j {
			j = k
		}
	}
	return rest[:j]
}

func TestInlineCopySaveReturnsCollection(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{
		Kind: "tv", Title: "Downton Abbey", Details: json.RawMessage(`{"seasons":[1,2]}`),
	}, []catalog.CopyInput{{HouseholdID: 1, Format: "DVD", Details: json.RawMessage(`{"season":1}`)}}, nil)
	assert.NoError(t, err)
	view, err := svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)

	form := url.Values{"household_id": {"1"}, "format": {"Blu-ray"}, "season": {"1"}, "ripped": {"on"}}
	req := httptest.NewRequest("POST", fmt.Sprintf("/copies/%d", view.Copies[0].ID), strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	body := do(srv, req, "sub-kaleb").Body.String()
	assert.Contains(t, body, `id="copies"`)
	assert.Contains(t, body, "<td>1</td><td>Blu-ray</td>")
}

func TestEditWishlistFormatAndNote(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: "The Firm"}, nil, nil)
	assert.NoError(t, err)
	wish, err := svc.AddWant(t.Context(), item.ID, catalog.WantInput{HouseholdID: 1, Note: "Blu-ray"})
	assert.NoError(t, err)
	path := fmt.Sprintf("/wishlist/%d", wish.ID)
	body := get(srv, path+"/edit", "sub-kaleb").Body.String()
	assert.Contains(t, body, `<option value="">Any format</option>`)
	assert.Contains(t, body, `name="want_note" value="Blu-ray"`)
	assert.NotContains(t, body, `<option value="Blu-ray" selected>`)

	rec := postForm(srv, path, "sub-kaleb", url.Values{
		"household_id": {"1"}, "want_format": {"4K"}, "want_note": {"Steelbook"},
	})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	body = get(srv, path+"/edit", "sub-kaleb").Body.String()
	assert.Contains(t, body, `<option value="4K" selected>`)
	assert.Contains(t, body, `name="want_note" value="Steelbook"`)
}

func TestDeletePageListsWhatGoes(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	dan, err := svc.CreateHousehold(t.Context(), "Dan")
	assert.NoError(t, err)
	year := int64(1985)
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: "Rocky IV", Year: &year},
		[]catalog.CopyInput{{HouseholdID: 1, Format: "Blu-ray"}}, []catalog.WantInput{{HouseholdID: dan.ID, Format: "4K"}})
	assert.NoError(t, err)
	_, err = svc.AddCopy(t.Context(), item.ID, catalog.CopyInput{HouseholdID: dan.ID, Format: "DVD"})
	assert.NoError(t, err)

	body := get(srv, fmt.Sprintf("/items/%d/delete", item.ID), "sub-kaleb").Body.String()
	assert.Contains(t, body, "<h1>Delete Rocky IV?</h1>")
	assert.Contains(t, body, `class="panel danger"`)
	assert.Contains(t, body, "Rocky IV (Movie, 1985)")
	assert.Contains(t, body, "2 copies: Blu-ray (yours), DVD (Dan)")
	assert.Contains(t, body, "1 wishlist entry: 4K (Dan)")
	assert.Contains(t, body, ">Delete Rocky IV</button>")

	_, err = svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)
}

func TestDeleteCopyPage(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{
		Kind: "tv", Title: "Downton Abbey", Details: json.RawMessage(`{"seasons":[4]}`),
	}, []catalog.CopyInput{{HouseholdID: 1, Format: "DVD", Details: json.RawMessage(`{"season":4}`)}}, nil)
	assert.NoError(t, err)
	view, err := svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)

	body := get(srv, fmt.Sprintf("/copies/%d/delete", view.Copies[0].ID), "sub-kaleb").Body.String()
	assert.Contains(t, body, "Season 4, DVD (yours)")
	assert.Contains(t, body, ">Delete this copy</button>")
}

func TestEditItemButton(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: "The Firm"}, nil, nil)
	assert.NoError(t, err)
	body := get(srv, fmt.Sprintf("/items/%d/edit", item.ID), "sub-kaleb").Body.String()
	assert.Contains(t, body, ">Save changes</button>")
}

func TestHouseholdPage(t *testing.T) {
	srv, _ := newTestServer(t)
	body := get(srv, "/household", "sub-new").Body.String()
	assert.Contains(t, body, "<h1>Which household are you in?</h1>")
	assert.Contains(t, body, ">Create household</button>")
}
