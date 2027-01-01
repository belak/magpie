package web_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/movie"
	"github.com/belak/magpie/internal/kind/music"
	"github.com/belak/magpie/internal/kind/other"
	"github.com/belak/magpie/internal/kind/tv"
	"github.com/belak/magpie/internal/store/storetest"
	"github.com/belak/magpie/internal/web"
)

const userHeader = "X-Forwarded-User"

func newTestServer(t *testing.T) (http.Handler, *catalog.Service) {
	t.Helper()
	return newTestServerWithLookups(t, nil)
}

// newTestServerWithLookups is newTestServer with provider lookups wired in.
func newTestServerWithLookups(t *testing.T, lookups map[string]catalog.Lookup) (http.Handler, *catalog.Service) {
	t.Helper()
	kinds := catalog.NewRegistry(movie.New(), tv.New(), music.New(), other.New())
	svc := catalog.NewService(storetest.Open(t), kinds).WithLookups(lookups)
	srv, err := web.New(web.Config{
		Catalog:  svc,
		Kinds:    kinds,
		Identity: web.IdentityConfig{UserHeader: userHeader},
		Version:  "test",
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	assert.NoError(t, err)
	return srv, svc
}

// The collections newTestServerWithCollections makes.
const (
	moviesID int64 = iota + 1
	tvID
	musicID
	otherID
)

// newTestServerWithCollections has a collection of each kind, by kind, with
// subject a member of them all.
func newTestServerWithCollections(t *testing.T, subject string) (http.Handler, *catalog.Service, map[string]catalog.Collection) {
	t.Helper()
	srv, svc := newTestServer(t)
	return srv, svc, addCollections(t, svc, subject)
}

func addCollections(t *testing.T, svc *catalog.Service, subject string) map[string]catalog.Collection {
	t.Helper()
	cols := map[string]catalog.Collection{}
	for _, c := range []struct{ name, kind string }{
		{"Movies", "movie"}, {"TV", "tv"}, {"Music", "music"}, {"Other", "other"},
	} {
		cols[c.kind] = addCollection(t, svc, c.name, c.kind, subject)
	}
	return cols
}

// addCollection adds a collection with one editor.
func addCollection(t *testing.T, svc *catalog.Service, name, kind, subject string) catalog.Collection {
	t.Helper()
	c, err := svc.CreateCollection(t.Context(), name, kind)
	assert.NoError(t, err)
	addMember(t, svc, c.ID, subject)
	return c
}

func addMember(t *testing.T, svc *catalog.Service, collectionID int64, subject string) {
	t.Helper()
	setMember(t, svc, collectionID, subject, catalog.Editor)
}

func setMember(t *testing.T, svc *catalog.Service, collectionID int64, subject string, role catalog.Role) {
	t.Helper()
	u, err := svc.EnsureUser(t.Context(), subject, "", "")
	assert.NoError(t, err)
	assert.NoError(t, svc.SetMember(t.Context(), collectionID, u.ID, role))
}

func do(srv http.Handler, req *http.Request, subject string) *httptest.ResponseRecorder {
	if subject != "" {
		req.Header.Set(userHeader, subject)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec
}

func get(srv http.Handler, path, subject string) *httptest.ResponseRecorder {
	return do(srv, httptest.NewRequest("GET", path, nil), subject)
}

func getHTMX(srv http.Handler, path, subject string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", path, nil)
	req.Header.Set("HX-Request", "true")
	return do(srv, req, subject)
}

func postForm(srv http.Handler, path, subject string, form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return do(srv, req, subject)
}

func TestMissingIdentity(t *testing.T) {
	srv, _ := newTestServer(t)
	assert.Equal(t, http.StatusUnauthorized, get(srv, "/", "").Code)
}

func TestStaticNeedsNoIdentity(t *testing.T) {
	srv, _ := newTestServer(t)
	rec := get(srv, "/static/style.css", "")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "--modus-bg-main")
}

func TestNewUserHasNoCollections(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, kaleb)
	assert.Equal(t, http.StatusOK, get(srv, "/", "sub-new").Code)
	users, err := svc.Users(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, 2, len(users))
	assert.Equal(t, "sub-new", users[1].Subject)
	collections, err := svc.For(users[1].ID).Collections(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, 0, len(collections))
}

func TestFooterNamesUser(t *testing.T) {
	kinds := catalog.NewRegistry(movie.New())
	srv, err := web.New(web.Config{
		Catalog:  catalog.NewService(storetest.Open(t), kinds),
		Kinds:    kinds,
		Identity: web.IdentityConfig{UserHeader: userHeader, EmailHeader: "X-Email", NameHeader: "X-Name"},
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	assert.NoError(t, err)
	for _, tt := range []struct{ name, email, want string }{
		{"Alex Smith", "alex@example.com", "Alex Smith"},
		{" ", "alex@example.com", "alex"},
		{"", "", "Signed in"},
	} {
		req := httptest.NewRequest("GET", "/", nil)
		req.Header.Set("X-Name", tt.name)
		req.Header.Set("X-Email", tt.email)
		assert.Contains(t, do(srv, req, "sub-alex").Body.String(), "<span>"+tt.want+"</span>")
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestCrossOriginPostRejected(t *testing.T) {
	srv, _, _ := newTestServerWithCollections(t, "sub-kaleb")
	req := httptest.NewRequest("POST", "/items/new/setup", strings.NewReader("collection=1&title=The+Firm&save=copy"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	assert.Equal(t, http.StatusForbidden, do(srv, req, "sub-kaleb").Code)
}

func TestLayoutLinks(t *testing.T) {
	srv, _, _ := newTestServerWithCollections(t, "sub-kaleb")
	body := get(srv, "/", "sub-kaleb").Body.String()
	assert.Contains(t, body, `<a href="/items/new">Add item</a>`)
	assert.Contains(t, body, `aria-label="Magpie catalog" aria-current="page"`)
	bodyAdd := get(srv, "/items/new/setup?collection=1", "sub-kaleb").Body.String()
	assert.Contains(t, bodyAdd, `<a href="/items/new" aria-current="page">Add item</a>`)
	assert.Contains(t, body, `<span>Signed in</span>`)
	assert.Contains(t, body, "magpie test")
	assert.Contains(t, body, `href="/static/style.css"`)
	assert.Contains(t, body, `<header class="site">`)
}

func TestNewRequiresKindForms(t *testing.T) {
	// Embedding only catalog.Kind hides movie's form methods.
	bare := struct{ catalog.Kind }{movie.New()}
	_, err := web.New(web.Config{
		Kinds:  catalog.NewRegistry(bare),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	assert.Error(t, err)
}

// Each of these addresses is a page, and the part of it that htmx swaps in.
func TestPartialResponses(t *testing.T) {
	srv, svc := lookupServer(t, fakeTMDB{})
	saved, err := svc.Save(t.Context(), catalog.SaveInput{
		Item:   catalog.ItemInput{CollectionID: moviesID, Title: "The Firm"},
		Copies: []catalog.CopyInput{{Format: "DVD"}}, Wants: []catalog.WantInput{{Format: "4K"}},
	})
	assert.NoError(t, err)
	for _, path := range []string{
		"/",
		"/items/" + itoa(saved.Item.ID),
		"/items/new?collection=" + itoa(tvID) + "&lookup=rockford",
		"/copies/" + itoa(saved.Copies[0].ID) + "/edit",
		"/wishlist/" + itoa(saved.Wants[0].ID) + "/edit",
	} {
		for _, tt := range []struct {
			name    string
			headers []string
			whole   bool
		}{
			{"plain", nil, true},
			{"htmx", []string{"HX-Request"}, false},
			{"going back", []string{"HX-Request", "HX-History-Restore-Request"}, true},
		} {
			t.Run(tt.name+" "+path, func(t *testing.T) {
				req := httptest.NewRequest("GET", path, nil)
				for _, h := range tt.headers {
					req.Header.Set(h, "true")
				}
				rec := do(srv, req, kaleb)
				assert.Equal(t, http.StatusOK, rec.Code)
				assert.Equal(t, tt.whole, strings.Contains(rec.Body.String(), "<html"))
				assert.Equal(t, "HX-Request, HX-History-Restore-Request", strings.Join(rec.Header().Values("Vary"), ", "))
			})
		}
	}
}
