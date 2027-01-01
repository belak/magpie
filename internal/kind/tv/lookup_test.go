package tv_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/tv"
	"github.com/belak/magpie/internal/provider/tmdb"
)

type fakeTMDB struct {
	shows   []tmdb.TV
	fetched []int
}

func (f *fakeTMDB) SearchTV(context.Context, string) ([]tmdb.TV, error) { return f.shows, nil }
func (f *fakeTMDB) TV(_ context.Context, id int) (tmdb.TV, error) {
	f.fetched = append(f.fetched, id)
	for _, s := range f.shows {
		if s.ID == id {
			return s, nil
		}
	}
	return tmdb.TV{}, tmdb.ErrNotFound
}

var rockford = tmdb.TV{ID: 2390, Name: "The Rockford Files", FirstAirDate: "1974-09-13", NumberOfSeasons: 6}

func TestParseRefTV(t *testing.T) {
	l := tv.NewLookup(&fakeTMDB{})
	for _, ref := range []string{
		"https://www.themoviedb.org/tv/1399-game-of-thrones/?language=en",
		"themoviedb.org/tv/1399",
		"tmdb:1399",
		"tmdb:tv/1399",
		"https://www.themoviedb.org/movie/603",
	} {
		assert.True(t, l.IsRef(ref), ref)
	}
	for _, words := range []string{"1399", "rockford", "the 4400", ""} {
		assert.False(t, l.IsRef(words), words)
	}
}

func TestTVFetchMatch(t *testing.T) {
	f := &fakeTMDB{shows: []tmdb.TV{rockford}}
	m, err := tv.NewLookup(f).Fetch(context.Background(), "https://www.themoviedb.org/tv/2390-the-rockford-files")
	assert.NoError(t, err)
	year := int64(1974)
	assert.Equal(t, catalog.Match{
		Provider: "tmdb", ID: "tv/2390", Title: "The Rockford Files", Meta: "1974 · 6 seasons",
		Year: &year, Details: json.RawMessage(`{"seasons":[1,2,3,4,5,6]}`),
	}, m)
}

func TestTVFetchDetails(t *testing.T) {
	for _, tt := range []struct {
		name  string
		count int
		want  string
	}{
		{"seasons", 3, `{"seasons":[1,2,3]}`},
		{"no season count", 0, `{"seasons":[]}`},
		{"too many to be true", 501, `{"seasons":[]}`},
		{"negative", -1, `{"seasons":[]}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := &fakeTMDB{shows: []tmdb.TV{{ID: 615, Name: "Futurama", FirstAirDate: "1999-03-28", NumberOfSeasons: tt.count}}}
			m, err := tv.NewLookup(f).Fetch(context.Background(), "tmdb:615")
			assert.NoError(t, err)
			assert.Equal(t, int64(1999), *m.Year)
			assert.Equal(t, tt.want, string(m.Details))
		})
	}
}

func TestTVSearchMatches(t *testing.T) {
	f := &fakeTMDB{shows: []tmdb.TV{rockford, {ID: 1, Name: "Rockford", FirstAirDate: ""}}}
	ms, err := tv.NewLookup(f).Search(context.Background(), "rockford")
	assert.NoError(t, err)
	assert.Equal(t, 2, len(ms))
	assert.Equal(t, "1974", ms[0].Meta)
	assert.Equal(t, "", ms[1].Meta)
	assert.Zero(t, ms[1].Year)
	assert.Equal(t, "tv/2390", ms[0].ID)
	m, err := tv.NewLookup(f).Fetch(context.Background(), "tmdb:tv/2390")
	assert.NoError(t, err)
	assert.Equal(t, "The Rockford Files", m.Title)
}

func TestFetchWrongRef(t *testing.T) {
	_, err := tv.NewLookup(&fakeTMDB{}).Fetch(context.Background(), "https://www.themoviedb.org/movie/603")
	assert.True(t, errors.Is(err, catalog.ErrWrongRef))
	_, err = tv.NewLookup(&fakeTMDB{}).Fetch(context.Background(), "rockford")
	assert.True(t, errors.Is(err, catalog.ErrWrongRef))
	_, err = tv.NewLookup(&fakeTMDB{}).Fetch(context.Background(), "tmdb:1")
	assert.True(t, errors.Is(err, catalog.ErrNotFound))
}
