package web_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
)

func TestOnlyMembersEdit(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, kaleb)
	saved, err := svc.Save(t.Context(), catalog.SaveInput{
		Item:   catalog.ItemInput{CollectionID: moviesID, Title: "The Firm"},
		Copies: []catalog.CopyInput{{Format: "VHS"}},
		Wants:  []catalog.WantInput{{Format: "4K"}},
	})
	assert.NoError(t, err)
	empty, err := svc.CreateItem(t.Context(), catalog.ItemInput{CollectionID: moviesID, Title: "Dune"}, nil, nil)
	assert.NoError(t, err)
	tape, err := svc.CreateItem(t.Context(), catalog.ItemInput{CollectionID: moviesID, Title: "Heat"},
		[]catalog.CopyInput{{Format: "VHS"}}, nil)
	assert.NoError(t, err)
	show := addShow(t, svc, 3, nil, nil)
	item := "/items/" + itoa(saved.Item.ID)
	copyPath, wishPath := "/copies/"+itoa(saved.Copies[0].ID), "/wishlist/"+itoa(saved.Wants[0].ID)
	rip, upgrade := "/rip-needed/"+itoa(saved.Copies[0].ID), "/upgrades/"+itoa(tape.ID)

	// Anyone can look.
	for _, body := range []string{
		get(srv, item, "sub-dan").Body.String(),
		getHTMX(srv, item, "sub-dan").Body.String(),
		get(srv, "/items/"+itoa(show.ID), "sub-dan").Body.String(),
	} {
		for _, link := range []string{`/edit"`, "/copies/new", "/wishlist/new", `/delete"`, "/items/new/setup"} {
			assert.NotContains(t, body, link)
		}
	}
	page := get(srv, item, "sub-dan")
	assert.Equal(t, http.StatusOK, page.Code)
	assert.Contains(t, page.Body.String(), "<td>VHS </td>")
	assert.Contains(t, page.Body.String(), `<a href="/?collection=1">Movies</a>`)
	assert.Contains(t, getHTMX(srv, item, "sub-dan").Body.String(), "<td>VHS </td>")

	state := func() []catalog.ItemView {
		t.Helper()
		views, err := svc.Search(t.Context(), catalog.SearchQuery{})
		assert.NoError(t, err)
		return views
	}
	before := state()
	form := url.Values{
		"title": {"Changed"}, "format": {"DVD"}, "want_format": {"DVD"}, "confirm": {"yes"},
		"ripped": {"on"}, "dismissed": {"on"},
	}
	gets := []string{
		item + "/edit", item + "/delete", item + "/copies/new", item + "/wishlist/new",
		"/items/" + itoa(empty.ID) + "/edit", "/items/" + itoa(empty.ID) + "/delete",
		copyPath + "/edit", copyPath + "/delete", wishPath + "/edit", wishPath + "/delete", rip, upgrade,
	}
	posts := []string{
		item, item + "/delete", item + "/copies", item + "/wishlist", "/items/" + itoa(empty.ID) + "/delete",
		copyPath, copyPath + "/delete", wishPath, wishPath + "/delete",
		rip, rip + "/ripped", upgrade, upgrade + "/dismiss",
	}
	request := func(method, path, subject string, full bool) int {
		req, err := http.NewRequestWithContext(t.Context(), method, path, strings.NewReader(form.Encode()))
		assert.NoError(t, err)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if !full {
			req.Header.Set("HX-Request", "true")
		}
		return do(srv, req, subject).Code
	}
	for _, full := range []bool{true, false} {
		for _, path := range gets {
			assert.Equal(t, http.StatusNotFound, request("GET", path, "sub-dan", full), "GET %s", path)
		}
		for _, path := range posts {
			assert.Equal(t, http.StatusNotFound, request("POST", path, "sub-dan", full), "POST %s", path)
		}
	}
	assert.Equal(t, before, state())

	// A member's requests work. A title in use can't be deleted.
	for _, path := range gets {
		want := http.StatusOK
		if path == item+"/delete" {
			want = http.StatusConflict
		}
		assert.Equal(t, want, request("GET", path, kaleb, true), "GET %s", path)
	}
	for _, path := range []string{
		item, item + "/copies", item + "/wishlist", upgrade + "/dismiss", rip + "/ripped", copyPath, wishPath,
		copyPath + "/delete", wishPath + "/delete", "/items/" + itoa(empty.ID) + "/delete",
	} {
		assert.Equal(t, http.StatusSeeOther, request("POST", path, kaleb, true), "POST %s", path)
	}
	assert.Equal(t, 3, len(state()))
}
