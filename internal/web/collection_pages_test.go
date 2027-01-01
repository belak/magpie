package web_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
)

// A new user on an empty database can set themselves up.
func TestCreateFirstCollection(t *testing.T) {
	srv, svc := newTestServer(t)
	assert.Contains(t, get(srv, "/items/new", kaleb).Body.String(), `href="/collections/new"`)
	assert.Contains(t, get(srv, "/collections", kaleb).Body.String(), "You can't edit any collections yet.")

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

func TestOnlyEditorsEditCollections(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, kaleb)
	before, err := svc.Collections(t.Context())
	assert.NoError(t, err)
	assert.NotContains(t, get(srv, "/collections", "sub-dan").Body.String(), "/edit")
	form := url.Values{"name": {"Mine"}, "kind": {"tv"}, "confirm": {"yes"}}
	setMember(t, svc, moviesID, "sub-vic", catalog.Viewer)
	assert.Equal(t, http.StatusNotFound, get(srv, "/collections/1/members", "sub-dan").Code)
	assert.Equal(t, http.StatusNotFound, get(srv, "/collections/1/edit", "sub-vic").Code)
	for _, path := range []string{"/collections/1", "/collections/1/delete", "/collections/1/members", "/collections/1/members/1/remove"} {
		form := url.Values{"name": {"Mine"}, "user": {"2"}, "role": {"editor"}, "confirm": {"yes"}}
		assert.Equal(t, http.StatusNotFound, postForm(srv, path, "sub-vic", form).Code, path)
	}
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
	members := func() string {
		t.Helper()
		members, err := svc.Members(t.Context(), moviesID)
		assert.NoError(t, err)
		var out []string
		for _, m := range members {
			out = append(out, m.Subject+" "+string(m.Role))
		}
		return strings.Join(out, ", ")
	}
	edit := func() string { return text(srv, "/collections/1/edit", kaleb) }
	post := func(user, role string) *httptest.ResponseRecorder {
		t.Helper()
		return postForm(srv, "/collections/1/members", kaleb, url.Values{"user": {user}, "role": {role}})
	}

	// Alone, there's nobody to add and no way to leave.
	assertInOrder(t, edit(), ">Members<", kaleb, "(you)", "Editor", "There's nobody else to add yet.", "has to sign in once")
	assert.NotContains(t, edit(), `name="user"`)
	assert.NotContains(t, edit(), "/remove")
	rec := postForm(srv, "/collections/1/members/1/remove", kaleb, url.Values{"confirm": {"yes"}})
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Contains(t, rec.Body.String(), "a collection needs at least one editor")

	_, err := svc.EnsureUser(t.Context(), "sub-dan", "dan@example.com", "Dan")
	assert.NoError(t, err)
	assertInOrder(t, edit(), `action="/collections/1/members"`, `<option value="2">Dan (dan@example.com)</option>`,
		`<option value="viewer">`, `<option value="editor">`, ">Add</button>")
	for _, tt := range []struct{ user, role, message string }{
		{"", "viewer", "unknown user"}, {"99", "viewer", "unknown user"}, {"2", "", "choose viewer or editor"},
	} {
		rec = post(tt.user, tt.role)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assertInOrder(t, rec.Body.String(), `name="user"`, `role="alert"`, tt.message)
	}
	assert.Equal(t, "sub-kaleb editor", members())

	rec = post("2", "viewer")
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/collections/1/members", rec.Header().Get("Location"))
	assert.Equal(t, "/collections/1/edit", get(srv, "/collections/1/members", kaleb).Header().Get("Location"))
	assert.Equal(t, "sub-kaleb editor, sub-dan viewer", members())
	// The only editor can't leave, even with a viewer there.
	assertInOrder(t, edit(), "Dan", "Viewer · dan@example.com", ">Make editor<", `href="/collections/1/members/2/remove"`, "nobody else to add")
	assert.NotContains(t, edit(), ">Leave<")
	assert.Equal(t, http.StatusUnprocessableEntity, post("1", "viewer").Code)

	assert.Equal(t, http.StatusSeeOther, post("2", "editor").Code)
	assert.Equal(t, "sub-kaleb editor, sub-dan editor", members())
	assertInOrder(t, edit(), `href="/collections/1/members/1/remove"`, ">Leave<", "Editor · dan@example.com", ">Make viewer<")

	// Removing someone asks first.
	assertInOrder(t, text(srv, "/collections/1/members/2/remove", kaleb), "Remove Dan from Movies?", "This removes", "Remove Dan</button>")
	assert.Equal(t, http.StatusOK, postForm(srv, "/collections/1/members/2/remove", kaleb, nil).Code)
	assert.Equal(t, http.StatusNotFound, get(srv, "/collections/1/members/99/remove", kaleb).Code)
	assert.Equal(t, "sub-kaleb editor, sub-dan editor", members())

	// Leaving goes to the list, since the collection is now a 404.
	assertInOrder(t, text(srv, "/collections/1/members/1/remove", kaleb), "Leave Movies?", "Leave Movies</button>")
	rec = postForm(srv, "/collections/1/members/1/remove", kaleb, url.Values{"confirm": {"yes"}})
	assert.Equal(t, "/collections", rec.Header().Get("Location"))
	assert.Equal(t, http.StatusNotFound, get(srv, "/collections/1/members", kaleb).Code)
	assert.Equal(t, "sub-dan editor", members())
}

func TestViewOnlyCollection(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, kaleb)
	assert.NotContains(t, text(srv, "/collections", kaleb), "View only")
	setMember(t, svc, moviesID, "sub-vic", catalog.Viewer)
	assertInOrder(t, text(srv, "/collections", "sub-vic"), ">Yours<", "You can't edit any collections yet.",
		">View only<", ">Movies</a>", `href="/collections/1/members"`)

	body := text(srv, "/collections/1/members", "sub-vic")
	assertInOrder(t, body, "<h1>Movies</h1>", kaleb, "Editor", "sub-vic", "(you)", "Viewer", `href="/collections/1/members/2/remove"`, ">Leave<")
	for _, control := range []string{"members/1/remove", ">Make ", `name="user"`, "/edit", "/delete"} {
		assert.NotContains(t, body, control)
	}
	assert.Equal(t, http.StatusNotFound, get(srv, "/collections/1/members/1/remove", "sub-vic").Code)

	assertInOrder(t, text(srv, "/collections/1/members/2/remove", "sub-vic"), "Leave Movies?", `href="/collections/1/members"`)
	rec := postForm(srv, "/collections/1/members/2/remove", "sub-vic", url.Values{"confirm": {"yes"}})
	assert.Equal(t, "/collections", rec.Header().Get("Location"))
	assert.NotContains(t, text(srv, "/collections", "sub-vic"), "Movies")
}
