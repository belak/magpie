package web_test

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"testing"

	"github.com/alecthomas/assert/v2"
)

func TestHouseholdsManageOnlyTheirOwnCollection(t *testing.T) {
	srv, svc := newTestServer(t)
	ctx := t.Context()
	members := []struct {
		subject string
		name    string
		id      int64
	}{
		{subject: "sub-north", name: "North Shelf"},
		{subject: "sub-south", name: "South Shelf"},
	}
	for i := range members {
		m := &members[i]
		h, err := svc.CreateHousehold(ctx, m.name)
		assert.NoError(t, err)
		m.id = h.ID
		u, err := svc.EnsureUser(ctx, m.subject, "", "")
		assert.NoError(t, err)
		assert.NoError(t, svc.SetUserHousehold(ctx, u.ID, h.ID))
	}

	// A new title and its draft copy can be added even with stale owner fields.
	southID := strconv.FormatInt(members[1].id, 10)
	rec := postForm(srv, "/items?household="+southID, members[0].subject, url.Values{
		"kind": {"movie"}, "title": {"The Firm"}, "household_id": {southID},
		"copy.0.shown": {"1"}, "copy.0.format": {"DVD"}, "copy.0.household_id": {southID},
	})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	view := onlyItem(t, svc)
	assert.Equal(t, 1, len(view.Copies))
	assert.Equal(t, members[0].id, view.Copies[0].HouseholdID)
	assert.NoError(t, svc.DeleteCopy(ctx, view.Copies[0].ID, members[0].id))
	itemID := view.Item.ID
	itemPath := fmt.Sprintf("/items/%d", itemID)

	// Shared metadata can be edited by a member of either household.
	rec = postForm(srv, itemPath, members[1].subject, url.Values{
		"title": {"The Firm"}, "notes": {"Shared notes"},
	})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Contains(t, get(srv, itemPath, members[0].subject).Body.String(), "Shared notes")

	for i, m := range members {
		otherID := strconv.FormatInt(members[1-i].id, 10)
		filter := "?household=" + otherID
		browse := get(srv, "/"+filter+"&show=owned", m.subject)
		assert.Equal(t, http.StatusOK, browse.Code)
		if i == 1 {
			assert.Contains(t, browse.Body.String(), "The Firm")
		}
		for _, route := range []struct{ path, label string }{
			{"/copies", ">Add copy</button>"},
			{"/wishlist", ">Add to wishlist</button>"},
		} {
			for _, form := range []string{
				get(srv, itemPath+route.path+"/new"+filter, m.subject).Body.String(),
				getHTMX(srv, itemPath+route.path+"/new"+filter, m.subject).Body.String(),
			} {
				assert.Contains(t, form, route.label)
				assert.NotContains(t, form, `name="household_id"`)
			}
			rec := postForm(srv, itemPath+route.path+filter, m.subject, url.Values{
				"household_id": {otherID}, "format": {"DVD"}, "want_note": {m.name + " wish"},
			})
			assert.Equal(t, http.StatusSeeOther, rec.Code)
			assert.Equal(t, itemPath, rec.Header().Get("Location"))
		}
	}

	before, err := svc.GetItem(ctx, itemID)
	assert.NoError(t, err)
	assert.Equal(t, 2, len(before.Copies))
	assert.Equal(t, 2, len(before.Wants))
	for i, m := range members {
		assert.Equal(t, m.id, before.Copies[i].HouseholdID)
		assert.Equal(t, m.id, before.Wants[i].HouseholdID)
	}
	for i, m := range members {
		other := members[1-i]
		ownCopy := fmt.Sprintf("/copies/%d", before.Copies[i].ID)
		ownWish := fmt.Sprintf("/wishlist/%d", before.Wants[i].ID)
		foreignCopy := fmt.Sprintf("/copies/%d", before.Copies[1-i].ID)
		foreignWish := fmt.Sprintf("/wishlist/%d", before.Wants[1-i].ID)
		for _, body := range []string{
			get(srv, itemPath, m.subject).Body.String(),
			getHTMX(srv, itemPath, m.subject).Body.String(),
			getHTMX(srv, ownCopy+"/edit", m.subject).Body.String(),
		} {
			assert.Contains(t, body, "<td>"+other.name+"</td>")
			assert.Contains(t, body, other.name+" wish")
			// Its Edit link, or its form when open.
			assert.Contains(t, body, `="`+ownCopy)
			assert.Contains(t, body, `href="`+ownWish+`/edit"`)
			assert.NotContains(t, body, foreignCopy+"/")
			assert.NotContains(t, body, foreignWish+"/")
		}
		for _, path := range []string{foreignCopy, foreignWish} {
			assert.Equal(t, http.StatusNotFound, get(srv, path+"/edit", m.subject).Code)
			assert.Equal(t, http.StatusNotFound, getHTMX(srv, path+"/edit", m.subject).Code)
			assert.Equal(t, http.StatusNotFound, get(srv, path+"/delete", m.subject).Code)
			rec := postForm(srv, path, m.subject, url.Values{
				"household_id": {strconv.FormatInt(m.id, 10)}, "format": {"4K"}, "want_note": {"Overwritten"},
			})
			assert.Equal(t, http.StatusNotFound, rec.Code)
			rec = postForm(srv, path+"/delete", m.subject, url.Values{"confirm": {"yes"}})
			assert.Equal(t, http.StatusNotFound, rec.Code)
		}
		rec := postForm(srv, itemPath+"/delete", m.subject, url.Values{"confirm": {"yes"}})
		assert.Equal(t, http.StatusConflict, rec.Code)
	}
	after, err := svc.GetItem(ctx, itemID)
	assert.NoError(t, err)
	assert.Equal(t, before, after)

	for i, m := range members {
		copyID, wishID := before.Copies[i].ID, before.Wants[i].ID
		copyPath, wishPath := fmt.Sprintf("/copies/%d", copyID), fmt.Sprintf("/wishlist/%d", wishID)
		form := url.Values{
			"household_id": {strconv.FormatInt(members[1-i].id, 10)}, "format": {"Blu-ray"}, "want_note": {"Revised"},
		}
		assert.Equal(t, http.StatusSeeOther, postForm(srv, copyPath, m.subject, form).Code)
		assert.Equal(t, http.StatusSeeOther, postForm(srv, wishPath, m.subject, form).Code)
		c, err := svc.GetCopy(ctx, copyID)
		assert.NoError(t, err)
		assert.Equal(t, m.id, c.HouseholdID)
		assert.Equal(t, "Blu-ray", c.Format)
		w, err := svc.GetWant(ctx, wishID)
		assert.NoError(t, err)
		assert.Equal(t, m.id, w.HouseholdID)
		assert.Equal(t, "Revised", w.Note)

		confirm := url.Values{"confirm": {"yes"}}
		assert.Equal(t, http.StatusSeeOther, postForm(srv, copyPath+"/delete", m.subject, confirm).Code)
		assert.Equal(t, http.StatusSeeOther, postForm(srv, wishPath+"/delete", m.subject, confirm).Code)
	}
	view, err = svc.GetItem(ctx, itemID)
	assert.NoError(t, err)
	assert.Equal(t, 0, len(view.Copies))
	assert.Equal(t, 0, len(view.Wants))
}
