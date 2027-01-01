package movie_test

import (
	"context"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/kind/movie"
	"github.com/belak/magpie/internal/provider/tmdb"
)

type fakeTMDB struct{ movies []tmdb.Movie }

func (f fakeTMDB) SearchMovies(context.Context, string) ([]tmdb.Movie, error) { return f.movies, nil }
func (f fakeTMDB) Movie(_ context.Context, id int) (tmdb.Movie, error) {
	for _, m := range f.movies {
		if m.ID == id {
			return m, nil
		}
	}
	return tmdb.Movie{}, tmdb.ErrNotFound
}

func TestMovieSearchMatches(t *testing.T) {
	l := movie.NewLookup(fakeTMDB{movies: []tmdb.Movie{
		{ID: 603, Title: "The Matrix", ReleaseDate: "1999-03-31"},
		{ID: 604, Title: "The Matrix Reloaded", ReleaseDate: "2003-05-15"},
	}})
	ms, err := l.Search(context.Background(), "matrix")
	assert.NoError(t, err)
	assert.Equal(t, 2, len(ms))
	assert.Equal(t, "1999", ms[0].Meta)
	assert.Equal(t, int64(1999), *ms[0].Year)
	assert.Equal(t, `{}`, string(ms[0].Details))
	assert.Equal(t, "TMDB", l.ProviderLabel())
}

func TestMovieFetch(t *testing.T) {
	l := movie.NewLookup(fakeTMDB{movies: []tmdb.Movie{{ID: 603, Title: "The Matrix", ReleaseDate: "1999-03-31"}}})
	m, err := l.Fetch(context.Background(), "tmdb:603")
	assert.NoError(t, err)
	assert.Equal(t, "movie/603", m.ID)
	_, err = l.Fetch(context.Background(), "tmdb:tv/603")
	assert.Error(t, err)
	assert.True(t, l.IsRef("https://www.themoviedb.org/movie/603-the-matrix"))
	assert.False(t, l.IsRef("1984"))
}

func TestMovieWithoutReleaseDate(t *testing.T) {
	l := movie.NewLookup(fakeTMDB{movies: []tmdb.Movie{{ID: 603, Title: "The Matrix"}}})
	m, err := l.Fetch(context.Background(), "tmdb:603")
	assert.NoError(t, err)
	assert.Zero(t, m.Year)
	assert.Equal(t, "", m.Meta)
}
