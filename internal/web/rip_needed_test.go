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

func TestToolsLinksToRipNeeded(t *testing.T) {
	srv, _, _ := newTestServerWithCollections(t, "sub-kaleb")
	body := get(srv, "/tools", "sub-kaleb").Body.String()
	assert.Contains(t, body, `<a class="result" href="/rip-needed"><strong>Rip Needed</strong>`)
}

func TestRipNeededListsUnrippedCopies(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, "sub-kaleb")
	dans := addCollection(t, svc, "Dan's Movies", "movie", "sub-dan")

	item := tvItem(t, svc, "[1,2,3,4]", catalog.CopyInput{
		Format: "Blu-ray", Details: json.RawMessage(`{"season":1,"ripped":true}`),
	})
	unripped, err := svc.AddCopy(t.Context(), item.ID, season(2))
	assert.NoError(t, err)
	rocky, err := svc.CreateItem(t.Context(), catalog.ItemInput{CollectionID: dans.ID, Title: "Rocky IV"}, nil, nil)
	assert.NoError(t, err)
	dansCopy, err := svc.AddCopy(t.Context(), rocky.ID, catalog.CopyInput{Format: "DVD"})
	assert.NoError(t, err)

	rec := get(srv, "/rip-needed", "sub-kaleb")
	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, `<h1>Rip Needed</h1>`)
	assert.Contains(t, body, `<a href="/tools" aria-current="location">Tools</a>`)
	assert.Contains(t, body, "Downton Abbey")
	assert.Contains(t, body, "Season 2 · Blu-ray")
	assert.NotContains(t, body, "Season 1")
	assert.NotContains(t, body, "Season 3")
	assert.NotContains(t, body, "Season 4")
	assert.NotContains(t, body, "Rocky IV")

	editPath := fmt.Sprintf("/rip-needed/%d", unripped.ID)
	assert.Contains(t, body, `href="`+editPath+`" hx-get="`+editPath+`"`)
	otherPath := fmt.Sprintf("/rip-needed/%d", dansCopy.ID)
	assert.Equal(t, http.StatusNotFound, get(srv, otherPath, "sub-kaleb").Code)
	form := url.Values{"format": {"Blu-ray"}, "season": {"3"}, "ripped": {"on"}}
	assert.Equal(t, http.StatusNotFound, postForm(srv, otherPath, "sub-kaleb", form).Code)
	assert.Equal(t, http.StatusNotFound, postForm(srv, otherPath+"/ripped", "sub-kaleb", form).Code)
	got, err := svc.GetCopy(t.Context(), dansCopy.ID)
	assert.NoError(t, err)
	assert.Equal(t, dansCopy, got)
}

func TestRipNeededFiltersByCollection(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, "sub-kaleb")
	tvItem(t, svc, "[1]", season(1))
	movie, err := svc.CreateItem(t.Context(), catalog.ItemInput{CollectionID: moviesID, Title: "The Firm"},
		[]catalog.CopyInput{{Format: "DVD"}}, nil)
	assert.NoError(t, err)
	view, err := svc.GetItem(t.Context(), movie.ID)
	assert.NoError(t, err)

	body := get(srv, "/rip-needed?collection=1", "sub-kaleb").Body.String()
	assert.Contains(t, body, `<span aria-current="true">Movies</span>`)
	assert.Contains(t, body, "The Firm")
	assert.NotContains(t, body, "Downton Abbey")
	assert.Contains(t, get(srv, "/rip-needed?collection=3", "sub-kaleb").Body.String(), "Nothing matches.")
	assert.Contains(t, get(srv, "/rip-needed", "sub-kaleb").Body.String(), `<span aria-current="true">All</span>`)

	// Without scripts, the filter survives marking a copy.
	path := fmt.Sprintf("/rip-needed/%d/ripped?collection=1", view.Copies[0].ID)
	assert.Contains(t, body, `action="`+path+`"`)
	rec := postForm(srv, path, "sub-kaleb", url.Values{"ripped": {"on"}})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, fmt.Sprintf("/rip-needed?collection=1&done=%d#copy-%d", view.Copies[0].ID, view.Copies[0].ID), rec.Header().Get("Location"))
}

// ripFixture has season 2, with a note, and season 1 to rip.
func ripFixture(t *testing.T, svc *catalog.Service) (c catalog.Copy, path string) {
	t.Helper()
	item := tvItem(t, svc, "[1,2]")
	in := season(2)
	in.Notes = "Box set"
	c, err := svc.AddCopy(t.Context(), item.ID, in)
	assert.NoError(t, err)
	_, err = svc.AddCopy(t.Context(), item.ID, season(1))
	assert.NoError(t, err)
	return c, fmt.Sprintf("/rip-needed/%d", c.ID)
}

func TestMarkRippedKeepsRow(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, "sub-kaleb")
	c, path := ripFixture(t, svc)
	ripped := c
	ripped.Details = json.RawMessage(`{"season":2,"ripped":true}`)

	// htmx gets only the row, which stays with Undo.
	for range 2 { // marking it twice changes nothing
		body := htmx(srv, http.MethodPost, path+"/ripped", url.Values{"ripped": {"on"}}).Body.String()
		assert.True(t, strings.HasPrefix(body, fmt.Sprintf(`<div class="result tool-row" id="copy-%d"`, c.ID)), body)
		assert.Contains(t, body, "✓ Ripped")
		assert.Contains(t, body, " autofocus>Undo")
		assert.NotContains(t, body, "Season 1")
		assert.NotContains(t, body, ">Mark ripped")
		got, err := svc.GetCopy(t.Context(), c.ID)
		assert.NoError(t, err)
		assert.Equal(t, ripped, got)
	}
	body := htmx(srv, http.MethodPost, path+"/ripped", url.Values{"ripped": {""}}).Body.String()
	assert.Contains(t, body, " autofocus>Mark ripped")
	assert.NotContains(t, body, "Undo")
	got, err := svc.GetCopy(t.Context(), c.ID)
	assert.NoError(t, err)
	assert.Equal(t, c, got)
}

func TestMarkRippedWithoutJavaScript(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, "sub-kaleb")
	c, path := ripFixture(t, svc)
	rec := postForm(srv, path+"/ripped", "sub-kaleb", url.Values{"ripped": {"on"}})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	next := rec.Header().Get("Location")
	assert.Equal(t, fmt.Sprintf("/rip-needed?done=%d#copy-%d", c.ID, c.ID), next)
	next, _, _ = strings.Cut(next, "#")
	body := get(srv, next, "sub-kaleb").Body.String()
	// Still after season 1, where it was.
	assertInOrder(t, body, "Season 1 · Blu-ray", "Mark ripped", "Season 2 · Blu-ray", "✓ Ripped", "Undo")
	assert.NotContains(t, get(srv, "/rip-needed", "sub-kaleb").Body.String(), "Season 2")

	rec = postForm(srv, path+"/ripped", "sub-kaleb", url.Values{"ripped": {""}})
	assert.Equal(t, fmt.Sprintf("/rip-needed#copy-%d", c.ID), rec.Header().Get("Location"))
	assert.Contains(t, get(srv, "/rip-needed", "sub-kaleb").Body.String(), "Season 2")
}

func TestRipNeededInlineEdit(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, "sub-kaleb")
	c, path := ripFixture(t, svc)

	body := htmx(srv, http.MethodGet, path, nil).Body.String()
	assert.NotContains(t, body, "<html")
	assert.Contains(t, body, `<h2 tabindex="-1" autofocus>Edit a copy of Downton Abbey</h2>`)
	assert.Contains(t, body, `action="`+path+`" hx-post="`+path+`"`)
	assert.Contains(t, fieldBlock(t, body, "season"), `value="2"`)
	assert.Contains(t, body, `href="/rip-needed" hx-get="`+path+`"`)
	// Other rows aren't touched.
	assert.NotContains(t, body, "Season 1")

	body = htmx(srv, http.MethodGet, path+"?close=1", nil).Body.String()
	assert.NotContains(t, body, "<h2")
	assert.Contains(t, body, `hx-get="`+path+`" autofocus`)

	fields := url.Values{
		"format": {"DVD"}, "season": {""}, "copy_notes": {"Slipcover"},
	}
	rec := htmx(srv, http.MethodPost, path, fields)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "pick a season")
	assert.Contains(t, rec.Body.String(), `name="copy_notes" value="Slipcover"`)

	fields.Set("season", "2")
	body = htmx(srv, http.MethodPost, path, fields).Body.String()
	assert.Contains(t, body, "Season 2 · DVD")
	assert.Contains(t, body, "Saved")
	assert.Contains(t, body, "Mark ripped")

	fields.Set("ripped", "on")
	body = htmx(srv, http.MethodPost, path, fields).Body.String()
	assert.Contains(t, body, "✓ Ripped")
	saved, err := svc.GetCopy(t.Context(), c.ID)
	assert.NoError(t, err)
	assert.Equal(t, "Slipcover", saved.Notes)

	// A form left open since then shows the copy instead of changing it.
	fields.Set("copy_notes", "Stale")
	assert.Contains(t, htmx(srv, http.MethodPost, path, fields).Body.String(), "✓ Ripped")
	saved, err = svc.GetCopy(t.Context(), c.ID)
	assert.NoError(t, err)
	assert.Equal(t, "Slipcover", saved.Notes)
}

func TestRipNeededEditWithoutJavaScript(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, "sub-kaleb")
	c, path := ripFixture(t, svc)

	body := get(srv, path, "sub-kaleb").Body.String()
	assert.Contains(t, body, `<h1>Edit a copy of Downton Abbey</h1>`)
	assert.Contains(t, body, `method="post" action="`+path+`"`)
	assert.Contains(t, body, `href="/rip-needed">Cancel</a>`)

	done := fmt.Sprintf("/rip-needed?done=%d#copy-%d", c.ID, c.ID)
	form := url.Values{"format": {"Blu-ray"}, "season": {"2"}}
	rec := postForm(srv, path, "sub-kaleb", form)
	assert.Equal(t, done, rec.Header().Get("Location"))
	assert.Contains(t, get(srv, "/rip-needed?done="+itoa(c.ID), "sub-kaleb").Body.String(), "Saved")
	form.Set("ripped", "on")
	rec = postForm(srv, path, "sub-kaleb", form)
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, done, rec.Header().Get("Location"))
	assert.Equal(t, done, get(srv, path, "sub-kaleb").Header().Get("Location"))
}
