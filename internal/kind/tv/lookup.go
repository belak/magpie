package tv

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/provider/tmdb"
)

// TMDB is the part of the TMDB client TV lookups use.
type TMDB interface {
	SearchTV(ctx context.Context, query string) ([]tmdb.TV, error)
	TV(ctx context.Context, id int) (tmdb.TV, error)
}

// Lookup finds shows on TMDB. Fetching a show also fills its season count.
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
	shows, err := l.client.SearchTV(ctx, query)
	if err != nil {
		return nil, err
	}
	matches := make([]catalog.Match, 0, min(len(shows), 8))
	for _, s := range shows[:min(len(shows), 8)] {
		matches = append(matches, showMatch(s))
	}
	return matches, nil
}

func (l *Lookup) Fetch(ctx context.Context, ref string) (catalog.Match, error) {
	kind, id, ok := tmdb.ParseRef(ref)
	if !ok || (kind != "" && kind != "tv") {
		return catalog.Match{}, catalog.ErrWrongRef
	}
	s, err := l.client.TV(ctx, id)
	if err != nil {
		if errors.Is(err, tmdb.ErrNotFound) {
			return catalog.Match{}, catalog.ErrNotFound
		}
		return catalog.Match{}, fmt.Errorf("fetch show %d: %w", id, err)
	}
	m := showMatch(s)
	if s.NumberOfSeasons > 0 {
		m.Meta = joinMeta(m.Meta, seasonsText(s.NumberOfSeasons))
		m.Values.Set("season_count", strconv.Itoa(s.NumberOfSeasons))
	}
	return m, nil
}

func showMatch(s tmdb.TV) catalog.Match {
	year := catalog.Year(s.FirstAirDate)
	return catalog.Match{
		Provider: "tmdb",
		ID:       "tv/" + strconv.Itoa(s.ID),
		Title:    s.Name,
		Meta:     year,
		Values:   url.Values{"title": {s.Name}, "year": {year}},
	}
}

func seasonsText(n int) string {
	if n == 1 {
		return "1 season"
	}
	return strconv.Itoa(n) + " seasons"
}

func joinMeta(a, b string) string {
	if a == "" {
		return b
	}
	return a + " · " + b
}
