package musicbrainz_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/provider"
	"github.com/belak/magpie/internal/provider/musicbrainz"
)

const ua = "Magpie/test ( https://github.com/belak/magpie )"

func serve(t *testing.T, routes map[string]string, seen func(*http.Request)) *musicbrainz.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, ua, r.Header.Get("User-Agent"))
		assert.Equal(t, "json", r.URL.Query().Get("fmt"))
		if seen != nil {
			seen(r)
		}
		fixture, ok := routes[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		data, err := os.ReadFile("testdata/" + fixture)
		assert.NoError(t, err)
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)
	return musicbrainz.New(ua).WithBaseURL(srv.URL).WithInterval(0)
}

func TestSearchReleaseGroups(t *testing.T) {
	var query, limit string
	c := serve(t, map[string]string{"/release-group": "search.json"}, func(r *http.Request) {
		query, limit = r.URL.Query().Get("query"), r.URL.Query().Get("limit")
	})
	groups, err := c.SearchReleaseGroups(context.Background(), "romanza")
	assert.NoError(t, err)
	assert.Equal(t, "romanza", query)
	assert.Equal(t, "8", limit)
	assert.Equal(t, musicbrainz.ReleaseGroup{
		ID: "5c8a6b6e-1111-4c47-8f2b-0a1b2c3d4e5f", Title: "Romanza",
		FirstReleaseDate: "1996", PrimaryType: "Album", Artist: "Andrea Bocelli",
	}, groups[0])
}

func TestArtistCredit(t *testing.T) {
	c := serve(t, map[string]string{"/release-group": "search.json"}, nil)
	groups, err := c.SearchReleaseGroups(context.Background(), "x")
	assert.NoError(t, err)
	assert.Equal(t, "Simon & Garfunkel", groups[1].Artist)
}

func TestQueryEscaping(t *testing.T) {
	cases := map[string]string{
		`AC/DC`:                             `AC\/DC`,
		`"Weird Al"`:                        `\"Weird Al\"`,
		`R&B: Live!`:                        `R\&B\: Live\!`,
		`(What's the Story) Morning Glory?`: `\(What's the Story\) Morning Glory\?`,
		`a+b-c~d*e^f[g]{h}|i\j`:             `a\+b\-c\~d\*e\^f\[g\]\{h\}\|i\\j`,
		`Rock AND`:                          `Rock and`,
		`NOT OR Fade Away`:                  `not or Fade Away`,
	}
	for in, want := range cases {
		assert.Equal(t, want, musicbrainz.EscapeQuery(in), in)
	}

	var query string
	c := serve(t, map[string]string{"/release-group": "search.json"}, func(r *http.Request) {
		query = r.URL.Query().Get("query")
	})
	_, err := c.SearchReleaseGroups(context.Background(), "AC/DC")
	assert.NoError(t, err)
	assert.Equal(t, `AC\/DC`, query)
}

func TestReleaseGroup(t *testing.T) {
	var inc string
	c := serve(t, map[string]string{"/release-group/5c8a6b6e-1111-4c47-8f2b-0a1b2c3d4e5f": "release_group.json"},
		func(r *http.Request) { inc = r.URL.Query().Get("inc") })
	group, err := c.ReleaseGroup(context.Background(), "5c8a6b6e-1111-4c47-8f2b-0a1b2c3d4e5f")
	assert.NoError(t, err)
	assert.Equal(t, "artists", inc)
	assert.Equal(t, "Andrea Bocelli", group.Artist)
}

func TestReleaseGroupOfRelease(t *testing.T) {
	c := serve(t, map[string]string{"/release/0f0e0d0c-3333-4c47-8f2b-0a1b2c3d4e5f": "release.json"}, nil)
	group, err := c.ReleaseGroupOfRelease(context.Background(), "0f0e0d0c-3333-4c47-8f2b-0a1b2c3d4e5f")
	assert.NoError(t, err)
	assert.Equal(t, "5c8a6b6e-1111-4c47-8f2b-0a1b2c3d4e5f", group.ID)
	assert.Equal(t, "Romanza", group.Title)
	assert.Equal(t, "Andrea Bocelli", group.Artist)
}

func TestRateLimit(t *testing.T) {
	c := serve(t, map[string]string{"/release-group": "search.json"}, nil).WithInterval(50 * time.Millisecond)
	start := time.Now()
	for range 3 {
		_, err := c.SearchReleaseGroups(context.Background(), "x")
		assert.NoError(t, err)
	}
	assert.True(t, time.Since(start) >= 100*time.Millisecond, time.Since(start).String())
}

func TestRateLimitRespectsContext(t *testing.T) {
	c := serve(t, map[string]string{"/release-group": "search.json"}, nil).WithInterval(time.Hour)
	_, err := c.SearchReleaseGroups(context.Background(), "x")
	assert.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err = c.SearchReleaseGroups(ctx, "x")
	assert.True(t, errors.Is(err, context.DeadlineExceeded))
}

func TestNotFound(t *testing.T) {
	c := serve(t, map[string]string{}, nil)
	_, err := c.ReleaseGroup(context.Background(), "nope")
	assert.True(t, errors.Is(err, musicbrainz.ErrNotFound))
}

func TestRateLimited(t *testing.T) {
	for _, code := range []int{http.StatusServiceUnavailable, http.StatusTooManyRequests} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "3")
			w.WriteHeader(code)
		}))
		t.Cleanup(srv.Close)
		_, err := musicbrainz.New("test").WithBaseURL(srv.URL).WithInterval(0).SearchReleaseGroups(context.Background(), "x")
		var limited *provider.RateLimitedError
		assert.True(t, errors.As(err, &limited), "status %d", code)
		assert.Equal(t, 3*time.Second, limited.RetryAfter)
	}
}
