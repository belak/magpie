package movie

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/provider/tmdb"
)

// TMDB is the part of the TMDB client movie lookups use.
type TMDB interface {
	SearchMovies(ctx context.Context, query string) ([]tmdb.Movie, error)
	Movie(ctx context.Context, id int) (tmdb.Movie, error)
}

// Lookup finds movies on TMDB.
type Lookup struct{ client TMDB }

var _ catalog.Lookup = (*Lookup)(nil)

func NewLookup(c TMDB) *Lookup { return &Lookup{client: c} }

func (*Lookup) Provider() string      { return "tmdb" }
func (*Lookup) ProviderLabel() string { return "TMDB" }

// PageURL is the match's page on TMDB; IDs are like "movie/603".
func (*Lookup) PageURL(id string) string { return "https://www.themoviedb.org/" + id }

func (*Lookup) IsRef(s string) bool {
	_, _, ok := tmdb.ParseRef(s)
	return ok
}

func (l *Lookup) Search(ctx context.Context, query string) ([]catalog.Match, error) {
	movies, err := l.client.SearchMovies(ctx, query)
	if err != nil {
		return nil, err
	}
	matches := make([]catalog.Match, 0, min(len(movies), 8))
	for _, m := range movies[:min(len(movies), 8)] {
		matches = append(matches, match(m))
	}
	return matches, nil
}

func (l *Lookup) Fetch(ctx context.Context, ref string) (catalog.Match, error) {
	kind, id, ok := tmdb.ParseRef(ref)
	if !ok || (kind != "" && kind != "movie") {
		return catalog.Match{}, catalog.ErrWrongRef
	}
	m, err := l.client.Movie(ctx, id)
	if err != nil {
		if errors.Is(err, tmdb.ErrNotFound) {
			return catalog.Match{}, catalog.ErrNotFound
		}
		return catalog.Match{}, fmt.Errorf("fetch movie %d: %w", id, err)
	}
	return match(m), nil
}

func match(m tmdb.Movie) catalog.Match {
	return catalog.Match{
		Provider: "tmdb",
		ID:       "movie/" + strconv.Itoa(m.ID),
		Title:    m.Title,
		Meta:     catalog.Year(m.ReleaseDate),
		Year:     catalog.YearNumber(m.ReleaseDate),
		Details:  json.RawMessage(`{}`),
	}
}
