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

func TestInlineAddCopyRow(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	downtonWithGap(t, svc)
	body := strings.TrimSpace(htmx(srv, "GET", "/items/1/copies/new?season=2", nil).Body.String())
	assert.True(t, strings.HasPrefix(body, "<tr"), body)
	assert.Contains(t, fieldBlock(t, body, "season"), `value="2"`)
	assert.Contains(t, body, `hx-post="/items/1/copies"`)
	assert.Contains(t, body, `hx-target="#copies"`)
}

func TestInlineAddCopySaveReturnsPanel(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	downtonWithGap(t, svc)
	body := htmx(srv, "POST", "/items/1/copies", url.Values{"household_id": {"1"}, "format": {"Blu-ray"}, "season": {"2"}}).Body.String()
	assert.Contains(t, body, `id="copies"`)
	assert.Contains(t, body, "<td>2</td><td>Blu-ray</td>")
	assert.NotContains(t, body, "<html")
}

func TestInlineAddWishRow(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	downtonWithGap(t, svc)
	body := strings.TrimSpace(htmx(srv, "GET", "/items/1/wishlist/new", nil).Body.String())
	assert.True(t, strings.HasPrefix(body, "<tr"), body)
	assert.Contains(t, body, `name="want_seasons"`)
	assert.Contains(t, body, `hx-target="#wishlist"`)
}

func TestInlineAddWishSaveReturnsPanel(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	downtonWithGap(t, svc)
	body := htmx(srv, "POST", "/items/1/wishlist", url.Values{"household_id": {"1"}, "want_seasons": {"2"}, "want_note": {"Blu-ray"}}).Body.String()
	assert.Contains(t, body, `id="wishlist"`)
	assert.Contains(t, body, "<td>2</td><td>Blu-ray</td>")
}

func TestInlineAddErrorStaysInRow(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	downtonWithGap(t, svc)
	rec := htmx(srv, "POST", "/items/1/copies", url.Values{"household_id": {"1"}, "season": {""}})
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "closest tr", rec.Header().Get("HX-Retarget"))
	assert.Contains(t, rec.Body.String(), "pick a season")

	rec = htmx(srv, "POST", "/items/1/wishlist", url.Values{"household_id": {"1"}, "want_seasons": {"2-3"}})
	assert.Equal(t, "closest tr", rec.Header().Get("HX-Retarget"))
	assert.Contains(t, rec.Body.String(), "one season per entry")
}

func TestInlineAddCancelRestoresPanel(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	downtonWithGap(t, svc)
	body := htmx(srv, "GET", "/items/1?panel=copies", nil).Body.String()
	assert.True(t, strings.HasPrefix(strings.TrimSpace(body), `<section class="panel" id="copies"`), body)
	assert.Contains(t, body, `href="/items/1/copies/new?season=2"`)
	body = htmx(srv, "GET", "/items/1?panel=wishlist", nil).Body.String()
	assert.True(t, strings.HasPrefix(strings.TrimSpace(body), `<section class="panel dashed" id="wishlist"`), body)
	assert.Contains(t, htmx(srv, "GET", "/items/1/copies/new", nil).Body.String(), `hx-get="/items/1?panel=copies"`)
}

func TestInlineAddRowsHaveNoIDs(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	downtonWithGap(t, svc)
	for _, path := range []string{"/items/1/copies/new?season=2", "/items/1/wishlist/new"} {
		assert.NotContains(t, htmx(srv, "GET", path, nil).Body.String(), ` id="`, path)
	}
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
