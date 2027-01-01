package web_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
)

func TestOnlyEditorsEdit(t *testing.T) {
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
	item := "/items/" + itoa(saved.Item.ID)
	copyPath, wishPath := "/copies/"+itoa(saved.Copies[0].ID), "/wishlist/"+itoa(saved.Wants[0].ID)
	rip, upgrade := "/rip-needed/"+itoa(saved.Copies[0].ID), "/upgrades/"+itoa(tape.ID)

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
		item, "/items/new/setup?item=" + itoa(saved.Item.ID),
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

	for _, path := range []string{"/", "/?q=firm", "/?collection=1", "/?collection=1&q=firm&show=owned", "/wishlist", "/rip-needed", "/upgrades", "/collections"} {
		body := get(srv, path, "sub-dan").Body.String()
		for _, secret := range []string{"The Firm", "Dune", "Heat", ">Movies<"} {
			assert.NotContains(t, body, secret, path)
		}
	}

	// A viewer can look, but only look.
	setMember(t, svc, moviesID, "sub-vic", catalog.Viewer)
	for _, body := range []string{get(srv, item, "sub-vic").Body.String(), getHTMX(srv, item, "sub-vic").Body.String()} {
		assert.Contains(t, body, "<td>VHS </td>")
		for _, link := range []string{`/edit"`, "/copies/new", "/wishlist/new", `/delete"`, "/items/new/setup"} {
			assert.NotContains(t, body, link)
		}
	}
	assert.Contains(t, get(srv, item, "sub-vic").Body.String(), `<a href="/?collection=1">Movies</a>`)
	for _, full := range []bool{true, false} {
		for _, path := range gets {
			if path != item {
				assert.Equal(t, http.StatusNotFound, request("GET", path, "sub-vic", full), "GET %s", path)
			}
		}
		for _, path := range posts {
			assert.Equal(t, http.StatusNotFound, request("POST", path, "sub-vic", full), "POST %s", path)
		}
	}
	for _, path := range []string{"/rip-needed", "/upgrades", "/duplicates"} {
		assert.NotContains(t, get(srv, path, "sub-vic").Body.String(), "Heat", path)
	}
	assert.Equal(t, before, state())

	// An editor's requests work. A title in use can't be deleted.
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
	assert.Equal(t, 2, len(state()))
}
