package web_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
)

func htmx(srv http.Handler, method, path string, form url.Values) *httptest.ResponseRecorder {
	var body *strings.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	} else {
		body = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, body)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	req.Header.Set("HX-Request", "true")
	return do(srv, req, "sub-kaleb")
}

func downtonWithGap(t *testing.T, svc *catalog.Service) {
	t.Helper()
	_, err := svc.CreateItem(t.Context(), catalog.ItemInput{
		Kind: "tv", Title: "Downton Abbey", Details: json.RawMessage(`{"seasons":[1,2]}`),
	}, []catalog.CopyInput{{HouseholdID: 1, Format: "DVD", Details: json.RawMessage(`{"season":1}`)}}, nil)
	assert.NoError(t, err)
}

func assertCollection(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	assert.Equal(t, http.StatusOK, rec.Code)
	body := strings.TrimSpace(rec.Body.String())
	assert.True(t, strings.HasPrefix(body, `<div id="item-collection"`), body)
	assert.Equal(t, 1, strings.Count(body, `id="item-collection"`))
	assert.Contains(t, body, `id="copies"`)
	assert.Contains(t, body, `id="wishlist"`)
	assert.NotContains(t, body, "<html")
	assert.Equal(t, "", rec.Header().Get("HX-Retarget"))
	assert.Equal(t, "", rec.Header().Get("HX-Reswap"))
	return body
}

func TestInlineAddCopyOpensCollectionEditor(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	downtonWithGap(t, svc)
	body := assertCollection(t, htmx(srv, "GET", "/items/1/copies/new?season=2", nil))
	assert.Contains(t, fieldBlock(t, body, "season"), `value="2"`)
	assert.Contains(t, body, `hx-post="/items/1/copies"`)
	assert.Contains(t, body, `hx-target="#item-collection"`)
	assert.True(t, strings.Index(body, "<form") < strings.Index(body, "<table"))
	assert.NotContains(t, body, `name="want_seasons"`)
}

func TestInlineAddCopySaveClosesEditor(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	downtonWithGap(t, svc)
	body := assertCollection(t, htmx(srv, "POST", "/items/1/copies", url.Values{
		"household_id": {"1"}, "format": {"Blu-ray"}, "season": {"2"},
	}))
	assert.Contains(t, body, "<td>2</td><td>Blu-ray</td>")
	assert.NotContains(t, body, "<form")
}

func TestInlineAddWishOpensCollectionEditor(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	downtonWithGap(t, svc)
	body := assertCollection(t, htmx(srv, "GET", "/items/1/wishlist/new", nil))
	assert.Contains(t, body, `name="want_seasons"`)
	assert.Contains(t, body, `hx-post="/items/1/wishlist"`)
	assert.NotContains(t, body, `name="copy_notes"`)
}

func TestInlineAddWishRefreshesCopySeasonGroups(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	downtonWithGap(t, svc)
	body := assertCollection(t, htmx(srv, "POST", "/items/1/wishlist", url.Values{
		"household_id": {"1"}, "want_seasons": {"3"}, "want_format": {"Blu-ray"},
	}))
	assert.Contains(t, body, `href="/items/1/copies/new?season=3"`)
	assert.Contains(t, body, "<td>3</td><td>Blu-ray ")
	assert.NotContains(t, body, "<form")
}

func TestInlineAddErrorKeepsDraftInCollection(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	downtonWithGap(t, svc)
	body := assertCollection(t, htmx(srv, "POST", "/items/1/copies", url.Values{
		"household_id": {"1"}, "season": {""}, "format": {"DVD"}, "ripped": {"on"}, "copy_notes": {"Thrift store"},
	}))
	assert.Contains(t, body, "pick a season")
	assert.Contains(t, body, `value="Thrift store"`)
	assert.Contains(t, body, `value="DVD" selected`)
	assert.Contains(t, body, `name="ripped" checked`)

	body = assertCollection(t, htmx(srv, "POST", "/items/1/wishlist", url.Values{
		"household_id": {"1"}, "want_seasons": {"2-3"}, "want_format": {"Blu-ray"}, "want_note": {"Box set"},
	}))
	assert.Contains(t, body, "one season per entry")
	assert.Contains(t, fieldBlock(t, body, "want_seasons"), `value="2-3"`)
	assert.Contains(t, body, `<option value="Blu-ray" selected>`)
	assert.Contains(t, fieldBlock(t, body, "want_note"), `value="Box set"`)
}

func TestInlineCancelRestoresCollection(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	downtonWithGap(t, svc)
	body := assertCollection(t, htmx(srv, "GET", "/items/1/copies/new", nil))
	assert.Contains(t, body, `href="/items/1" hx-get="/items/1" data-collection-cancel>Cancel</a>`)
	body = assertCollection(t, htmx(srv, "GET", "/items/1", nil))
	assert.Contains(t, body, `href="/items/1/copies/new?season=2"`)
	assert.NotContains(t, body, "<form")
}

func TestAddLinksStillWorkWithoutJS(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	downtonWithGap(t, svc)
	body := get(srv, "/items/1", "sub-kaleb").Body.String()
	assert.Contains(t, body, `href="/items/1/copies/new"`)
	assert.Contains(t, body, `href="/items/1/wishlist/new"`)
	assert.Contains(t, body, `hx-get="/items/1/copies/new"`)
	assert.Contains(t, get(srv, "/items/1/copies/new", "sub-kaleb").Body.String(), "<html")
	assert.Contains(t, get(srv, "/items/1/wishlist/new", "sub-kaleb").Body.String(), "<html")
}
