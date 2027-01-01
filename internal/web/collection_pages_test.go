package web_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
)

// A new user on an empty database can set themselves up.
func TestCreateFirstCollection(t *testing.T) {
	srv, svc := newTestServer(t)
	assert.Contains(t, get(srv, "/items/new", kaleb).Body.String(), `href="/collections/new"`)
	assert.Contains(t, get(srv, "/collections", kaleb).Body.String(), "You aren't a member of any collection yet.")

	body := get(srv, "/collections/new", kaleb).Body.String()
	assertInOrder(t, body, `action="/collections"`, `name="name"`, `name="kind"`, `<option value="movie">Movie</option>`, ">Create collection</button>")
	rec := postForm(srv, "/collections", kaleb, url.Values{"name": {" Our Movies "}, "kind": {"movie"}})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/collections", rec.Header().Get("Location"))

	assertInOrder(t, get(srv, "/collections", kaleb).Body.String(), `href="/?collection=1"`, "Our Movies", "Movie", `href="/collections/1/edit"`)
	rec = postForm(srv, "/items/new/setup", kaleb, url.Values{"collection": {"1"}, "title": {"The Firm"}, "save": {"copy"}})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "Our Movies", onlyItem(t, svc).Collection.Name)
}

func TestCreateCollectionErrors(t *testing.T) {
	srv, _, _ := newTestServerWithCollections(t, kaleb)
	for _, tt := range []struct{ name, kind, field, message string }{
		{"", "tv", "name", "a name is required"},
		{"movies", "tv", "name", "already in a collection with that name"},
		{"Books", "", "kind", "kind"},
		{"Books", "book", "kind", "kind"},
	} {
		rec := postForm(srv, "/collections", kaleb, url.Values{"name": {tt.name}, "kind": {tt.kind}})
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		body := rec.Body.String()
		assert.Contains(t, body, `name="name" value="`+tt.name+`"`)
		assertInOrder(t, body, `name="`+tt.field+`"`, `role="alert"`, tt.message)
		if tt.kind == "tv" {
			assert.Contains(t, body, `<option value="tv" selected>`)
		}
	}
}

func TestEditCollection(t *testing.T) {
	srv, svc, cols := newTestServerWithCollections(t, kaleb)
	addItem(t, svc, moviesID, "The Firm", nil, nil)
	current := func(id int64) string {
		t.Helper()
		c, err := svc.Collection(t.Context(), id)
		assert.NoError(t, err)
		return c.Name + " " + c.Kind
	}

	// One with items can only be renamed.
	body := get(srv, "/collections/1/edit", kaleb).Body.String()
	assert.Contains(t, body, `name="name" value="Movies"`)
	assert.NotContains(t, body, "<select")
	assert.NotContains(t, body, "/collections/1/delete")
	rec := postForm(srv, "/collections/1", kaleb, url.Values{"name": {"Films"}})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "Films movie", current(1))
	// Even from a page opened while it was empty.
	rec = postForm(srv, "/collections/1", kaleb, url.Values{"name": {"Shows"}, "kind": {"tv"}})
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Contains(t, rec.Body.String(), "only an empty collection can change kind")
	assert.Equal(t, "Films movie", current(1))
	assert.Equal(t, http.StatusConflict, get(srv, "/collections/1/delete", kaleb).Code)
	assert.Equal(t, http.StatusConflict, postForm(srv, "/collections/1/delete", kaleb, url.Values{"confirm": {"yes"}}).Code)

	body = get(srv, "/collections/2/edit", kaleb).Body.String()
	assert.Contains(t, body, `<option value="tv" selected>TV</option>`)
	assert.Contains(t, body, `href="/collections/2/delete"`)
	assert.Equal(t, http.StatusSeeOther, postForm(srv, "/collections/2", kaleb, url.Values{"name": {"CDs"}, "kind": {"music"}}).Code)
	assert.Equal(t, "CDs music", current(2))

	assert.Contains(t, get(srv, "/collections/2/delete", kaleb).Body.String(), "Delete CDs?")
	assert.Equal(t, http.StatusOK, postForm(srv, "/collections/2/delete", kaleb, nil).Code)
	rec = postForm(srv, "/collections/2/delete", kaleb, url.Values{"confirm": {"yes"}})
	assert.Equal(t, "/collections", rec.Header().Get("Location"))
	after, err := svc.Collections(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, len(cols)-1, len(after))
}

func TestOnlyMembersEditCollections(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, kaleb)
	before, err := svc.Collections(t.Context())
	assert.NoError(t, err)
	assert.NotContains(t, get(srv, "/collections", "sub-dan").Body.String(), "/edit")
	form := url.Values{"name": {"Mine"}, "kind": {"tv"}, "confirm": {"yes"}}
	for _, path := range []string{"/collections/1/edit", "/collections/1/delete", "/collections/99/edit", "/collections/1/members/1/remove"} {
		assert.Equal(t, http.StatusNotFound, get(srv, path, "sub-dan").Code, path)
	}
	for _, path := range []string{"/collections/1", "/collections/1/delete", "/collections/99", "/collections/1/members", "/collections/1/members/1/remove"} {
		assert.Equal(t, http.StatusNotFound, postForm(srv, path, "sub-dan", form).Code, path)
	}
	after, err := svc.Collections(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, before, after)
}

func TestCollectionMembers(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, kaleb)
	members := func() []catalog.User {
		t.Helper()
		users, err := svc.Members(t.Context(), moviesID)
		assert.NoError(t, err)
		return users
	}
	edit := func(subject string) string { return get(srv, "/collections/1/edit", subject).Body.String() }

	// Alone, there's nobody to add and no way to leave.
	assertInOrder(t, edit(kaleb), ">Members<", kaleb, "(you)", "There's nobody else to add yet.", "has to sign in once")
	assert.NotContains(t, edit(kaleb), `name="user"`)
	assert.NotContains(t, edit(kaleb), "/remove")
	rec := postForm(srv, "/collections/1/members/1/remove", kaleb, url.Values{"confirm": {"yes"}})
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Contains(t, rec.Body.String(), "a collection needs at least one member")
	assert.Equal(t, 1, len(members()))

	dan, err := svc.EnsureUser(t.Context(), "sub-dan", "dan@example.com", "Dan")
	assert.NoError(t, err)
	assertInOrder(t, edit(kaleb), `action="/collections/1/members"`, `<option value="2">Dan (dan@example.com)</option>`, ">Add</button>")
	for _, user := range []string{"", "99"} {
		rec = postForm(srv, "/collections/1/members", kaleb, url.Values{"user": {user}})
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assertInOrder(t, rec.Body.String(), `name="user"`, `role="alert"`, "unknown user")
	}
	rec = postForm(srv, "/collections/1/members", kaleb, url.Values{"user": {"2"}})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/collections/1/edit", rec.Header().Get("Location"))
	assert.Equal(t, 2, len(members()))
	assert.Equal(t, dan, members()[1])
	body := edit(kaleb)
	assertInOrder(t, body, `href="/collections/1/members/1/remove"`, "Leave", "Dan", "dan@example.com", `href="/collections/1/members/2/remove"`)
	assert.NotContains(t, body, `name="user"`)

	// Removing someone asks first.
	assertInOrder(t, get(srv, "/collections/1/members/2/remove", kaleb).Body.String(), "Remove Dan from Movies?", "This removes", "Remove Dan</button>")
	assert.Equal(t, http.StatusOK, postForm(srv, "/collections/1/members/2/remove", kaleb, nil).Code)
	assert.Equal(t, http.StatusNotFound, get(srv, "/collections/1/members/99/remove", kaleb).Code)
	assert.Equal(t, 2, len(members()))

	// Leaving goes to the list, since the edit page is now a 404.
	assertInOrder(t, get(srv, "/collections/1/members/1/remove", kaleb).Body.String(), "Leave Movies?", "Leave Movies</button>")
	rec = postForm(srv, "/collections/1/members/1/remove", kaleb, url.Values{"confirm": {"yes"}})
	assert.Equal(t, "/collections", rec.Header().Get("Location"))
	assert.Equal(t, http.StatusNotFound, get(srv, "/collections/1/edit", kaleb).Code)
	assert.Equal(t, 1, len(members()))
	assert.Equal(t, "sub-dan", members()[0].Subject)
}
