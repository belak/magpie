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
	svc := catalog.NewService(storetest.Open(t), kinds)
	srv, err := web.New(web.Config{
		Catalog:  svc,
		Kinds:    kinds,
		Lookups:  lookups,
		Identity: web.IdentityConfig{UserHeader: userHeader},
		Version:  "test",
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	assert.NoError(t, err)
	return srv, svc
}

// newTestServerWithHousehold also creates a household and puts subject in
// it.
func newTestServerWithHousehold(t *testing.T, subject, household string) (http.Handler, *catalog.Service) {
	t.Helper()
	srv, svc := newTestServer(t)
	h, err := svc.CreateHousehold(t.Context(), household)
	assert.NoError(t, err)
	u, err := svc.EnsureUser(t.Context(), subject, "", "")
	assert.NoError(t, err)
	assert.NoError(t, svc.SetUserHousehold(t.Context(), u.ID, h.ID))
	return srv, svc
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

func TestNewUserWaitsForAssignment(t *testing.T) {
	srv, svc := newTestServer(t)
	ctx := t.Context()
	h, err := svc.CreateHousehold(ctx, "North Shelf")
	assert.NoError(t, err)
	const subject = "sub-new"

	rec := get(srv, "/", subject)
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/household", rec.Header().Get("Location"))
	users, err := svc.Users(ctx)
	assert.NoError(t, err)
	assert.Equal(t, 1, len(users))
	assert.Equal(t, subject, users[0].Subject)
	assert.True(t, users[0].HouseholdID == nil)

	rec = get(srv, "/household", subject)
	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "Membership pending")
	assert.Contains(t, body, "An operator must assign you")
	assert.Contains(t, body, "<strong>"+strconv.FormatInt(users[0].ID, 10)+"</strong>")
	assert.NotContains(t, body, "<form")
	assert.NotContains(t, body, h.Name)
	assert.NotContains(t, body, `href="/items/new"`)

	attempts := []url.Values{
		{"household_id": {strconv.FormatInt(h.ID, 10)}},
		{"name": {"Self-created"}},
	}
	for _, form := range attempts {
		rec = postForm(srv, "/household", subject, form)
		assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
	}
	rec = postForm(srv, "/items", subject, url.Values{
		"kind": {"movie"}, "title": {"The Firm"},
	})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/household", rec.Header().Get("Location"))
	items, err := svc.Search(ctx, catalog.SearchQuery{})
	assert.NoError(t, err)
	assert.Equal(t, 0, len(items))
	users, err = svc.Users(ctx)
	assert.NoError(t, err)
	assert.True(t, users[0].HouseholdID == nil)
	households, err := svc.Households(ctx)
	assert.NoError(t, err)
	assert.Equal(t, []catalog.Household{h}, households)

	assert.NoError(t, svc.SetUserHousehold(ctx, users[0].ID, h.ID))
	rec = get(srv, "/household", subject)
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/", rec.Header().Get("Location"))
	rec = get(srv, "/", subject)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), h.Name)
}

func TestExistingMemberCannotSwitchHouseholds(t *testing.T) {
	const subject = "sub-member"
	srv, svc := newTestServerWithHousehold(t, subject, "North Shelf")
	other, err := svc.CreateHousehold(t.Context(), "South Shelf")
	assert.NoError(t, err)
	rec := get(srv, "/", subject)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "<span>North Shelf</span>")

	rec = postForm(srv, "/household", subject, url.Values{
		"household_id": {strconv.FormatInt(other.ID, 10)},
	})
	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
	rec = get(srv, "/", subject)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "<span>North Shelf</span>")
}

func TestCrossOriginPostRejected(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "North Shelf")
	req := httptest.NewRequest("POST", "/items", strings.NewReader("kind=movie&title=The+Firm"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	assert.Equal(t, http.StatusForbidden, do(srv, req, "sub-kaleb").Code)
}

func TestLayoutLinks(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	body := get(srv, "/", "sub-kaleb").Body.String()
	assert.Contains(t, body, `<a href="/items/new">Add item</a>`)
	assert.Contains(t, body, `aria-label="Magpie catalog" aria-current="page"`)
	bodyAdd := get(srv, "/items/new", "sub-kaleb").Body.String()
	assert.Contains(t, bodyAdd, `<a href="/items/new" aria-current="page">Add item</a>`)
	assert.Contains(t, body, `<span>Kaleb &amp; Sereina</span>`)
	assert.NotContains(t, body, `href="/household"`)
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
