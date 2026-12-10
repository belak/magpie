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

func TestNewItemKindPicker(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	body := get(srv, "/items/new", "sub-kaleb").Body.String()
	assert.Contains(t, body, `href="/items/new?kind=tv"`)
	body = get(srv, "/items/new?kind=music", "sub-kaleb").Body.String()
	assert.Contains(t, body, `name="artist"`)
	assert.Equal(t, http.StatusNotFound, get(srv, "/items/new?kind=book", "sub-kaleb").Code)
}

func TestAddItemThenSearch(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	rec := postForm(srv, "/items", "sub-kaleb", url.Values{
		"kind": {"movie"}, "title": {"007: Skyfall"}, "year": {"2012"},
		"own": {"on"}, "format": {"Blu-ray"}, "ripped": {"on"},
	})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/items/1", rec.Header().Get("Location"))
	body := get(srv, "/?q=skyfall", "sub-kaleb").Body.String()
	assert.Contains(t, body, "Yours: Blu-ray · ripped")
}

func TestAddWantedItem(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	rec := postForm(srv, "/items", "sub-kaleb", url.Values{
		"kind": {"movie"}, "title": {"Beverly Hills Cop"}, "want": {"on"}, "want_note": {"for Dan"},
	})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Contains(t, get(srv, "/?q=beverly", "sub-kaleb").Body.String(), "Yours: wanted: for Dan")
}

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
	assert.Contains(t, get(srv, path+"/edit", "sub-kaleb").Body.String(), `value="Harry Potter and the Sorcerer&#39;s Stone"`)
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
	assert.Contains(t, rec.Body.String(), "Delete The Firm and its copies?")
	_, err = svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)

	rec = postForm(srv, path, "sub-kaleb", url.Values{"confirm": {"yes"}})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	_, err = svc.GetItem(t.Context(), item.ID)
	assert.IsError(t, err, catalog.ErrNotFound)
}

func TestEditCopyHTMXReturnsRow(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: "Falling Down"},
		&catalog.CopyInput{HouseholdID: 1, Format: "VHS"}, nil)
	assert.NoError(t, err)
	view, err := svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)
	path := fmt.Sprintf("/copies/%d", view.Copies[0].ID)

	rec := getHTMX(srv, path+"/edit", "sub-kaleb")
	assert.True(t, strings.HasPrefix(strings.TrimSpace(rec.Body.String()), "<tr"))
	assert.Contains(t, get(srv, path+"/edit", "sub-kaleb").Body.String(), "<html")

	form := url.Values{"household_id": {"1"}, "format": {"DVD"}, "ripped": {"on"}}
	req := httptest.NewRequest("POST", path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("HX-Request", "true")
	rec = do(srv, req, "sub-kaleb")
	assert.Equal(t, http.StatusOK, rec.Code)
	body := strings.TrimSpace(rec.Body.String())
	assert.True(t, strings.HasPrefix(body, "<tr"), body)
	assert.Contains(t, body, "DVD · ripped")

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

func TestSetAndRemoveWant(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{
		Kind: "tv", Title: "Downton Abbey", Details: json.RawMessage(`{"seasons":[1,2,3,4,5,6]}`),
	}, nil, nil)
	assert.NoError(t, err)
	path := fmt.Sprintf("/items/%d/want", item.ID)

	rec := postForm(srv, path, "sub-kaleb", url.Values{"want_note": {"Blu-ray"}, "want_seasons": {"4"}})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	view, err := svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)
	assert.Equal(t, `{"seasons":[4]}`, string(view.Wants[0].Details))

	rec = postForm(srv, path+"/delete", "sub-kaleb", nil)
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	view, err = svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)
	assert.Equal(t, 0, len(view.Wants))
}

func TestTVItemSeasonTable(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	rec := postForm(srv, "/items", "sub-kaleb", url.Values{
		"kind": {"tv"}, "title": {"Downton Abbey"}, "season_count": {"6"},
		"own": {"on"}, "format": {"Blu-ray"}, "seasons": {"1-3, 5-6"}, "ripped_seasons": {"1-3, 5"},
	})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	rec = postForm(srv, "/items/1/copies", "sub-kaleb", url.Values{
		"household_id": {"1"}, "format": {"DVD"}, "seasons": {"4"}, "ripped_seasons": {"4"},
	})
	assert.Equal(t, http.StatusSeeOther, rec.Code)

	body := get(srv, "/items/1", "sub-kaleb").Body.String()
	assert.Contains(t, body, "<td>4</td><td>✓</td><td>DVD</td>")
	assert.Contains(t, get(srv, "/?q=downton", "sub-kaleb").Body.String(),
		"Yours: Blu-ray S1-3, S5-6 · DVD S4 · not ripped: S6")
}

func TestTVCopyNeedsSeasons(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	rec := postForm(srv, "/items", "sub-kaleb", url.Values{
		"kind": {"tv"}, "title": {"House, M.D."}, "own": {"on"}, "seasons": {"x"},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Contains(t, rec.Body.String(), `value="House, M.D."`)
}
