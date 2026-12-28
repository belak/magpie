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

func missingPath(item catalog.Item, action string, season int) string {
	return fmt.Sprintf("/missing-seasons/%d/%s?season=%d", item.ID, action, season)
}

func TestMissingSeasonsScopesByHouseholdAndWishlist(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	assert.Contains(t, get(srv, "/tools", "sub-kaleb").Body.String(), `href="/missing-seasons"`)
	dan, err := svc.CreateHousehold(t.Context(), "Dan")
	assert.NoError(t, err)
	item := tvItem(t, svc, "[1,2,3,4]", season(1, 1), season(dan.ID, 2))
	for _, w := range []catalog.WantInput{
		{HouseholdID: 1, Details: json.RawMessage(`{"season":3}`)},
		{HouseholdID: dan.ID},
	} {
		_, err := svc.AddWant(t.Context(), item.ID, w)
		assert.NoError(t, err)
	}
	unowned := tvItem(t, svc, "[1,2]", season(dan.ID, 1))

	body := get(srv, "/missing-seasons", "sub-kaleb").Body.String()
	assert.Contains(t, body, `<a href="/tools" aria-current="location">Tools</a>`)
	for _, n := range []int{2, 4} {
		assert.Contains(t, body, missingPath(item, "wishlist", n))
		assert.Contains(t, body, missingPath(item, "copy", n))
	}
	for _, n := range []int{1, 3} {
		assert.NotContains(t, body, missingPath(item, "copy", n))
	}
	assert.NotContains(t, body, missingPath(unowned, "copy", 2))

	_, err = svc.AddWant(t.Context(), item.ID, catalog.WantInput{HouseholdID: 1})
	assert.NoError(t, err)
	body = get(srv, "/missing-seasons", "sub-kaleb").Body.String()
	assert.Contains(t, body, "No missing seasons for your household.")
}

func TestMissingSeasonsWithoutJavaScript(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	item := tvItem(t, svc, "[1,2,3]", season(1, 1))

	wish := missingPath(item, "wishlist", 2)
	rec := get(srv, wish, "sub-kaleb")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "<html")
	assert.Contains(t, fieldBlock(t, rec.Body.String(), "want_seasons"), `value="2"`)
	form := url.Values{"want_format": {"Blu-ray"}, "want_seasons": {"2"}}
	rec = postForm(srv, wish, "sub-kaleb", form)
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/missing-seasons?wished=1", rec.Header().Get("Location"))
	rec = postForm(srv, wish, "sub-kaleb", form)
	assert.Equal(t, "/missing-seasons?changed=1", rec.Header().Get("Location"))

	cp := missingPath(item, "copy", 3)
	rec = get(srv, cp, "sub-kaleb")
	assert.Contains(t, rec.Body.String(), "<h1>Add a copy of Downton Abbey</h1>")
	assert.Contains(t, fieldBlock(t, rec.Body.String(), "season"), `value="3"`)
	rec = postForm(srv, cp, "sub-kaleb", url.Values{"format": {"CD"}, "season": {"3"}})
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	rec = postForm(srv, cp, "sub-kaleb", url.Values{"format": {"DVD"}, "season": {"3"}, "ripped": {"on"}})
	assert.Equal(t, "/missing-seasons?added=1", rec.Header().Get("Location"))

	view, err := svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)
	assert.Equal(t, 1, len(view.Wants))
	assert.Equal(t, `{"season":2}`, string(view.Wants[0].Details))
	assert.Equal(t, "Blu-ray", view.Wants[0].Format)
	assert.Equal(t, 2, len(view.Copies))
	assert.Equal(t, int64(1), view.Copies[1].HouseholdID)
	assert.Equal(t, "DVD", view.Copies[1].Format)
	assert.Equal(t, `{"season":3,"ripped":true}`, string(view.Copies[1].Details))
}

func TestMissingSeasonsInline(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	item := tvItem(t, svc, "[1,2,3]", season(1, 1))
	path := missingPath(item, "copy", 2)

	body := htmx(srv, http.MethodGet, path, nil).Body.String()
	assert.NotContains(t, body, "<html")
	assert.Contains(t, body, `id="missing-seasons"`)
	assert.Contains(t, body, `hx-post="`+path+`"`)
	assert.Contains(t, body, missingPath(item, "copy", 3))

	body = htmx(srv, http.MethodGet, path+"&close=1", nil).Body.String()
	assert.NotContains(t, body, "<form")
	assert.Contains(t, body, `hx-get="`+path+`" autofocus`)

	rec := htmx(srv, http.MethodPost, path, url.Values{"format": {"DVD"}, "season": {""}, "copy_notes": {"Box set"}})
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "pick a season")
	assert.Contains(t, rec.Body.String(), `value="Box set"`)

	body = htmx(srv, http.MethodPost, path, url.Values{"format": {"DVD"}, "season": {"2"}}).Body.String()
	assert.Contains(t, body, "Copy added.")
	assert.NotContains(t, body, path)

	body = htmx(srv, http.MethodPost, missingPath(item, "wishlist", 3), url.Values{"want_seasons": {"3"}}).Body.String()
	assert.Contains(t, body, "Added to your wishlist.")
	assert.Contains(t, body, "No missing seasons for your household.")
}

func TestMissingSeasonsRejectsBadPaths(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	item := tvItem(t, svc, "[1,2]", season(1, 1))
	for _, path := range []string{
		missingPath(item, "other", 2),
		missingPath(item, "copy", 0),
		fmt.Sprintf("/missing-seasons/%d/copy", item.ID),
	} {
		assert.Equal(t, http.StatusNotFound, get(srv, path, "sub-kaleb").Code)
	}
}
