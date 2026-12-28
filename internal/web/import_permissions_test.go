package web_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/importer"
)

func TestImportQueuesAreIsolated(t *testing.T) {
	srv, svc, imports := importServer(t)
	ctx := t.Context()
	other, err := svc.CreateHousehold(ctx, "South Shelf")
	assert.NoError(t, err)
	u, err := svc.EnsureUser(ctx, "sub-south", "", "")
	assert.NoError(t, err)
	assert.NoError(t, svc.SetUserHousehold(ctx, u.ID, other.ID))

	item, err := svc.CreateItem(ctx, catalog.ItemInput{
		Kind: "movie", Title: "The Firm",
		External: &catalog.ExternalRef{Provider: "tmdb", ID: "movie/37233"},
	}, nil, nil)
	assert.NoError(t, err)
	members := []struct {
		subject string
		house   int64
		marker  string
		format  string
	}{
		{"sub-kaleb", 1, "North private movie", "DVD"},
		{"sub-south", other.ID, "South private movie", "Blu-ray"},
	}
	for i, m := range members {
		rec := postForm(srv, "/import", m.subject, url.Values{
			"kind": {"movie"}, "format": {m.format},
			"lines":        {"1993\tThe Firm\n1994\t" + m.marker},
			"household_id": {itoa(members[1-i].house)},
		})
		assert.Equal(t, http.StatusSeeOther, rec.Code)
		assert.Contains(t, rec.Header().Get("Location"), "queued=2")
	}
	for _, m := range members {
		for _, path := range []string{"/import", "/import/status"} {
			rec := get(srv, path, m.subject)
			assert.Equal(t, http.StatusOK, rec.Code)
			assert.Contains(t, rec.Body.String(), "Matching 2 lines…")
		}
	}

	queues := matchQueues(t, imports, 1, other.ID)
	for i, m := range members {
		own, foreign := queues[m.house], queues[members[1-i].house]
		assert.Equal(t, 2, len(own))
		assert.Equal(t, 2, len(foreign))
		assert.Equal(t, importer.StateProposed, own[0].State)
		assert.Equal(t, "The Firm", own[0].Title)
		assert.Equal(t, m.format, own[0].Format)
		assert.Equal(t, importer.StateNoMatch, own[1].State)
		ownID, foreignID := itoa(own[0].ID), itoa(foreign[0].ID)
		for _, path := range []string{"/import", "/import/status"} {
			rec := get(srv, path, m.subject)
			assert.Equal(t, http.StatusOK, rec.Code)
			body := rec.Body.String()
			assert.Contains(t, body, "To confirm (1)")
			assert.Contains(t, body, `name="line" value="`+ownID+`"`)
			assert.NotContains(t, body, `name="line" value="`+foreignID+`"`)
			assert.Contains(t, body, m.marker)
			assert.NotContains(t, body, members[1-i].marker)
		}
		addPage := "/items/new?kind=movie&import=" + foreignID
		assert.Equal(t, http.StatusNotFound, get(srv, addPage, m.subject).Code)
		assert.Equal(t, http.StatusNotFound, getHTMX(srv, addPage, m.subject).Code)
		assert.Equal(t, http.StatusNotFound, postForm(srv, "/items/new", m.subject, url.Values{
			"kind": {"movie"}, "import": {foreignID}, "pick": {"tmdb:movie/37233"},
		}).Code)
		assert.Equal(t, http.StatusNotFound, postForm(srv, "/items", m.subject, url.Values{
			"kind": {"movie"}, "title": {"Crafted add"}, "import": {foreignID},
			"copy.0.shown": {"1"}, "copy.0.format": {"DVD"},
		}).Code)
		foreignPath := "/import/" + foreignID
		assert.Equal(t, http.StatusNotFound, postForm(srv, foreignPath+"/confirm", m.subject, url.Values{
			"provider": {"tmdb"}, "external_id": {"movie/37233"},
		}).Code)
		assert.Equal(t, http.StatusNotFound, postForm(srv, foreignPath+"/skip", m.subject, nil).Code)
		rec := postForm(srv, "/import/confirm", m.subject, url.Values{"line": {foreignID}})
		assert.Equal(t, "/import?confirmed=0", rec.Header().Get("Location"))
	}
	for _, m := range members {
		lines, err := imports.Entries(ctx, m.house)
		assert.NoError(t, err)
		assert.Equal(t, queues[m.house], lines)
	}
	view := onlyItem(t, svc)
	assert.Equal(t, item.ID, view.Item.ID)
	assert.Equal(t, 0, len(view.Copies))

	northID, southID := itoa(queues[1][0].ID), itoa(queues[other.ID][0].ID)
	rec := postForm(srv, "/import/confirm", "sub-kaleb", url.Values{
		"line": {southID, northID, "99999", "bad", northID},
	})
	assert.Equal(t, "/import?confirmed=1", rec.Header().Get("Location"))
	view = onlyItem(t, svc)
	assert.Equal(t, 1, len(view.Copies))
	assert.Equal(t, int64(1), view.Copies[0].HouseholdID)
	assert.Equal(t, "DVD", view.Copies[0].Format)
	lines, err := imports.Entries(ctx, other.ID)
	assert.NoError(t, err)
	assert.Equal(t, queues[other.ID], lines)

	rec = postForm(srv, "/import/"+southID+"/confirm", "sub-south", url.Values{
		"provider": {"tmdb"}, "external_id": {"movie/37233"}, "household_id": {"1"},
	})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	view = onlyItem(t, svc)
	assert.Equal(t, item.ID, view.Item.ID)
	assert.Equal(t, 2, len(view.Copies))
	assert.Equal(t, other.ID, view.Copies[1].HouseholdID)
	assert.Equal(t, "Blu-ray", view.Copies[1].Format)
	lines, err = imports.Entries(ctx, other.ID)
	assert.NoError(t, err)
	assert.Equal(t, importer.StateAdded, lines[0].State)

	rec = postForm(srv, "/import/clear-finished", "sub-kaleb", nil)
	assert.Equal(t, "/import?cleared=1", rec.Header().Get("Location"))
	body := get(srv, "/import/clear", "sub-kaleb").Body.String()
	assert.Contains(t, body, "1 line, including any still to match")
	rec = postForm(srv, "/import/clear", "sub-kaleb", url.Values{"confirm": {"yes"}})
	assert.Equal(t, "/import?cleared=1", rec.Header().Get("Location"))
	left, err := imports.Entries(ctx, 1)
	assert.NoError(t, err)
	assert.Equal(t, 0, len(left))
	left, err = imports.Entries(ctx, other.ID)
	assert.NoError(t, err)
	assert.Equal(t, lines, left)
	assert.Equal(t, view, onlyItem(t, svc))
}

func TestManualImportRejectsInvalidClaims(t *testing.T) {
	srv, svc, imports := importServer(t)
	entry := queueAndMatch(t, imports, "1993\tThe Firm\n")[0]
	for _, ids := range [][]string{{""}, {"0"}, {"-1"}, {"abc"}, {"99999"}, {itoa(entry.ID), "99999"}} {
		rec := postForm(srv, "/items", "sub-kaleb", url.Values{
			"import": ids, "kind": {"movie"}, "title": {"Not an ordinary add"},
			"copy.0.shown": {"1"}, "copy.0.format": {"DVD"},
		})
		assert.Equal(t, http.StatusNotFound, rec.Code, ids)
	}
	rec := postForm(srv, "/items", "sub-kaleb", url.Values{
		"import": {itoa(entry.ID)}, "kind": {"tv"}, "title": {"Wrong kind"},
	})
	assert.Equal(t, http.StatusNotFound, rec.Code)
	left, err := imports.Entries(t.Context(), 1)
	assert.NoError(t, err)
	assert.Equal(t, []importer.Entry{entry}, left)
	views, err := svc.Search(t.Context(), catalog.SearchQuery{})
	assert.NoError(t, err)
	assert.Equal(t, 0, len(views))
}

func TestFinishedImportLineIsNotAddedTwice(t *testing.T) {
	srv, svc, imports := importServer(t)
	entry := queueAndMatch(t, imports, "1993\tThe Firm\n")[0]
	id := itoa(entry.ID)
	add := url.Values{
		"import": {id}, "kind": {"movie"}, "title": {"The Firm"},
		"copy.0.shown": {"1"}, "copy.0.format": {"DVD"},
	}
	confirm := url.Values{"provider": {"tmdb"}, "external_id": {"movie/37233"}}
	for _, post := range []struct {
		path string
		form url.Values
	}{{"/items", add}, {"/items", add}, {"/import/" + id + "/confirm", confirm}} {
		rec := postForm(srv, post.path, "sub-kaleb", post.form)
		assert.Equal(t, http.StatusSeeOther, rec.Code)
		assert.Equal(t, "/import", rec.Header().Get("Location"))
		assert.Equal(t, 1, len(onlyItem(t, svc).Copies))
	}
}
