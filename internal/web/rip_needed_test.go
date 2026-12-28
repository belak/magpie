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

func TestToolsLinksToRipNeeded(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	body := get(srv, "/tools", "sub-kaleb").Body.String()
	assert.Contains(t, body, `<a class="result" href="/rip-needed"><strong>Rip Needed</strong>`)
}

func TestRipNeededListsUnrippedCopiesForYourHousehold(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	dan, err := svc.CreateHousehold(t.Context(), "Dan")
	assert.NoError(t, err)

	item := tvItem(t, svc, "[1,2,3,4]", catalog.CopyInput{
		HouseholdID: 1, Format: "Blu-ray", Details: json.RawMessage(`{"season":1,"ripped":true}`),
	})
	unripped, err := svc.AddCopy(t.Context(), item.ID, season(1, 2))
	assert.NoError(t, err)
	dansCopy, err := svc.AddCopy(t.Context(), item.ID, season(dan.ID, 3))
	assert.NoError(t, err)
	_, err = svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: "Rocky IV"},
		[]catalog.CopyInput{{HouseholdID: dan.ID, Format: "DVD"}}, nil)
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
	assert.Equal(t, http.StatusNotFound, postForm(srv, otherPath, "sub-kaleb", url.Values{
		"household_id": {"1"}, "format": {"Blu-ray"}, "season": {"3"}, "ripped": {"on"},
	}).Code)
}

func TestRipNeededInlineEdit(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	other, err := svc.CreateHousehold(t.Context(), "Other Shelf")
	assert.NoError(t, err)
	item := tvItem(t, svc, "[1,2]")
	copy, err := svc.AddCopy(t.Context(), item.ID, season(1, 2))
	assert.NoError(t, err)
	_, err = svc.AddCopy(t.Context(), item.ID, season(1, 1))
	assert.NoError(t, err)
	path := fmt.Sprintf("/rip-needed/%d", copy.ID)

	rec := htmx(srv, http.MethodGet, path, nil)
	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.NotContains(t, body, "<html")
	assert.Contains(t, body, `id="rip-queue" hx-target="#rip-queue" hx-swap="outerHTML"`)
	assert.Contains(t, body, `<h2 tabindex="-1" autofocus>Edit a copy of Downton Abbey</h2>`)
	assert.Contains(t, body, `action="`+path+`" hx-post="`+path+`"`)
	assert.Contains(t, fieldBlock(t, body, "season"), `value="2"`)
	assert.Contains(t, body, `name="ripped"`)
	assert.NotContains(t, body, `name="household_id"`)
	assert.Contains(t, body, `href="/rip-needed" hx-get="`+path+`"`)
	assert.Contains(t, body, "Season 1 · Blu-ray")

	rec = htmx(srv, http.MethodGet, path+"?close=1", nil)
	assert.Equal(t, http.StatusOK, rec.Code)
	body = rec.Body.String()
	assert.NotContains(t, body, "<form")
	assert.Contains(t, body, `hx-get="`+path+`" autofocus`)

	fields := url.Values{
		"household_id": {fmt.Sprint(other.ID)}, "format": {"Blu-ray"}, "season": {""},
		"ripped": {"on"}, "copy_notes": {"Box set"},
	}
	rec = htmx(srv, http.MethodPost, path, fields)
	assert.Equal(t, http.StatusOK, rec.Code)
	body = rec.Body.String()
	assert.Contains(t, body, "pick a season")
	assert.Contains(t, body, `name="copy_notes" value="Box set"`)
	assert.Contains(t, body, `name="ripped" checked`)

	fields.Set("season", "2")
	rec = htmx(srv, http.MethodPost, path, fields)
	assert.Equal(t, http.StatusOK, rec.Code)
	body = rec.Body.String()
	assert.Contains(t, body, "Copy saved.")
	assert.Contains(t, body, "Season 1 · Blu-ray")
	assert.NotContains(t, body, "Season 2 · Blu-ray")
	assert.NotContains(t, body, "<form")

	saved, err := svc.GetCopy(t.Context(), copy.ID)
	assert.NoError(t, err)
	assert.Equal(t, int64(1), saved.HouseholdID)
	assert.Equal(t, "Box set", saved.Notes)
	assert.Contains(t, string(saved.Details), `"ripped":true`)
}

func TestRipNeededEditWithoutJavaScript(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	item := tvItem(t, svc, "[2]")
	copy, err := svc.AddCopy(t.Context(), item.ID, season(1, 2))
	assert.NoError(t, err)
	path := fmt.Sprintf("/rip-needed/%d", copy.ID)

	rec := get(srv, path, "sub-kaleb")
	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, `<h1>Edit a copy of Downton Abbey</h1>`)
	assert.Contains(t, body, `method="post" action="`+path+`"`)
	assert.Contains(t, body, `href="/rip-needed">Cancel</a>`)

	rec = postForm(srv, path, "sub-kaleb", url.Values{
		"household_id": {"1"}, "format": {"Blu-ray"}, "season": {"2"}, "ripped": {"on"},
	})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/rip-needed?saved=1", rec.Header().Get("Location"))
	body = get(srv, rec.Header().Get("Location"), "sub-kaleb").Body.String()
	assert.Contains(t, body, "Copy saved.")
	assert.Contains(t, body, "No copies to rip for your household.")

	rec = get(srv, path, "sub-kaleb")
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/rip-needed?changed=1", rec.Header().Get("Location"))
}
