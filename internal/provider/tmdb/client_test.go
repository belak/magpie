package tmdb_test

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
	"github.com/belak/magpie/internal/provider/tmdb"
)

// serve answers path with the named fixture, checking auth and the query.
func serve(t *testing.T, path, fixture, query string) *tmdb.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer test-token", r.Header.Get("Authorization"))
		if r.URL.Path != path {
			http.NotFound(w, r)
			return
		}
		assert.Equal(t, query, r.URL.Query().Get("query"))
		data, err := os.ReadFile("testdata/" + fixture)
		assert.NoError(t, err)
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)
	return tmdb.New("test-token").WithBaseURL(srv.URL).WithInterval(0)
}

func status(t *testing.T, code int) *tmdb.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if code == http.StatusTooManyRequests {
			w.Header().Set("Retry-After", "7")
		}
		w.WriteHeader(code)
	}))
	t.Cleanup(srv.Close)
	return tmdb.New("test-token").WithBaseURL(srv.URL).WithInterval(0)
}

func TestSearchTV(t *testing.T) {
	c := serve(t, "/search/tv", "search_tv.json", "the rockford files")
	shows, err := c.SearchTV(context.Background(), "the rockford files")
	assert.NoError(t, err)
	assert.Equal(t, 2, len(shows))
	assert.Equal(t, tmdb.TV{ID: 2390, Name: "The Rockford Files", OriginalName: "The Rockford Files", FirstAirDate: "1974-09-13"}, shows[0])
}

func TestTVDetails(t *testing.T) {
	c := serve(t, "/tv/2390", "tv.json", "")
	show, err := c.TV(context.Background(), 2390)
	assert.NoError(t, err)
	assert.Equal(t, 6, show.NumberOfSeasons)
	assert.Equal(t, "The Rockford Files", show.Name)
}

func TestSearchMovies(t *testing.T) {
	c := serve(t, "/search/movie", "search_movie.json", "the matrix")
	movies, err := c.SearchMovies(context.Background(), "the matrix")
	assert.NoError(t, err)
	assert.Equal(t, []tmdb.Movie{
		{ID: 603, Title: "The Matrix", OriginalTitle: "The Matrix", ReleaseDate: "1999-03-31"},
		{ID: 604, Title: "The Matrix Reloaded", OriginalTitle: "The Matrix Reloaded", ReleaseDate: "2003-05-15"},
	}, movies)
}

func TestMovieDetails(t *testing.T) {
	c := serve(t, "/movie/603", "movie.json", "")
	movie, err := c.Movie(context.Background(), 603)
	assert.NoError(t, err)
	assert.Equal(t, "1999-03-31", movie.ReleaseDate)
}

func TestNotFound(t *testing.T) {
	_, err := status(t, http.StatusNotFound).TV(context.Background(), 1)
	assert.True(t, errors.Is(err, tmdb.ErrNotFound))
}

func TestServerError(t *testing.T) {
	_, err := status(t, http.StatusInternalServerError).SearchTV(context.Background(), "x")
	assert.Error(t, err)
	assert.False(t, errors.Is(err, tmdb.ErrNotFound))
}

func TestRateLimited(t *testing.T) {
	_, err := status(t, http.StatusTooManyRequests).SearchMovies(context.Background(), "x")
	var limited *provider.RateLimitedError
	assert.True(t, errors.As(err, &limited))
	assert.Equal(t, 7*time.Second, limited.RetryAfter)
}

func TestPacing(t *testing.T) {
	c := status(t, http.StatusNotFound).WithInterval(50 * time.Millisecond)
	start := time.Now()
	for range 3 {
		_, _ = c.Movie(context.Background(), 1)
	}
	assert.True(t, time.Since(start) >= 100*time.Millisecond, time.Since(start).String())
}
