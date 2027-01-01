package catalog_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/movie"
	"github.com/belak/magpie/internal/store/storetest"
)

// fakeLookup knows two movies. Refs look like "tmdb:movie/1".
type fakeLookup struct {
	err    error
	before func() // runs before each answer
}

var fakeMatches = []catalog.Match{
	{Provider: "tmdb", ID: "movie/1", Title: "Gladiator"},
	{Provider: "tmdb", ID: "movie/2", Title: "Gladiator II"},
}

func (fakeLookup) Provider() string         { return "tmdb" }
func (fakeLookup) ProviderLabel() string    { return "TMDB" }
func (fakeLookup) IsRef(s string) bool      { return strings.HasPrefix(s, "tmdb:") }
func (fakeLookup) PageURL(id string) string { return "https://tmdb/" + id }

func (f fakeLookup) Search(ctx context.Context, _ string) ([]catalog.Match, error) {
	if f.before != nil {
		f.before()
	}
	if _, ok := ctx.Deadline(); !ok {
		return nil, errors.New("no deadline")
	}
	return fakeMatches, f.err
}

func (f fakeLookup) Fetch(_ context.Context, ref string) (catalog.Match, error) {
	if f.err != nil {
		return catalog.Match{}, f.err
	}
	id, ok := strings.CutPrefix(ref, "tmdb:")
	if !ok {
		return catalog.Match{}, catalog.ErrWrongRef
	}
	for _, m := range fakeMatches {
		if m.ID == id {
			return m, nil
		}
	}
	return catalog.Match{}, catalog.ErrNotFound
}

func withFake(svc *catalog.Service, l fakeLookup) *catalog.Service {
	return svc.WithLookups(map[string]catalog.Lookup{"movie": l})
}

func TestLookupByKind(t *testing.T) {
	svc, cols := newService(t)
	svc = withFake(svc, fakeLookup{}).For(addUser(t, svc, "alex", cols["other"]).ID)
	l, ok := svc.Lookup("movie")
	assert.True(t, ok)
	assert.Equal(t, "TMDB", l.ProviderLabel())
	_, ok = svc.Lookup("other")
	assert.False(t, ok)
	_, err := svc.FindMatches(t.Context(), cols["other"].ID, "lamp")
	assert.IsError(t, err, catalog.ErrNoLookup)
	_, err = svc.FetchMatch(t.Context(), cols["other"].ID, "tmdb:movie/1")
	assert.IsError(t, err, catalog.ErrNoLookup)
}

func TestFindMatchesMarksItems(t *testing.T) {
	svc, cols := newService(t)
	svc = withFake(svc, fakeLookup{})
	elsewhere := addCollection(t, svc, "VeggieTales", "movie")
	have := saveMatch(t, svc, cols["movie"].ID, "movie/1").Item
	saveMatch(t, svc, elsewhere.ID, "movie/2")

	found, err := svc.FindMatches(t.Context(), cols["movie"].ID, "gladiator")
	assert.NoError(t, err)
	assert.Equal(t, 2, len(found))
	assert.Equal(t, fakeMatches[0], found[0].Match)
	assert.Equal(t, have.ID, found[0].Item.Item.ID)
	assert.Zero(t, found[1].Item)

	found, err = svc.FindMatches(t.Context(), cols["movie"].ID, " ")
	assert.NoError(t, err)
	assert.Zero(t, found)
}

func TestFindMatchesLink(t *testing.T) {
	svc, cols := newService(t)
	svc = withFake(svc, fakeLookup{})
	found, err := svc.FindMatches(t.Context(), cols["movie"].ID, " tmdb:movie/2 ")
	assert.NoError(t, err)
	assert.Equal(t, []catalog.Found{{Match: fakeMatches[1]}}, found)
	_, err = svc.FindMatches(t.Context(), cols["movie"].ID, "https://musicbrainz.org/release/1")
	assert.IsError(t, err, catalog.ErrWrongRef)
	_, err = svc.FindMatches(t.Context(), cols["movie"].ID, "tmdb:movie/9")
	assert.IsError(t, err, catalog.ErrNotFound)
}

func TestFindMatchesProviderDown(t *testing.T) {
	svc, cols := newService(t)
	boom := errors.New("boom")
	svc = withFake(svc, fakeLookup{err: boom})
	for _, text := range []string{"gladiator", "tmdb:movie/1"} {
		_, err := svc.FindMatches(t.Context(), cols["movie"].ID, text)
		down, ok := errors.AsType[*catalog.ProviderError](err)
		assert.True(t, ok, text)
		assert.Equal(t, "TMDB", down.Provider)
		assert.IsError(t, err, boom)
	}
}

func TestFindMatchesDatabaseError(t *testing.T) {
	database := storetest.Open(t)
	svc := catalog.NewService(database, catalog.NewRegistry(movie.New()))
	movies := addCollection(t, svc, "Movies", "movie")
	// The provider answers, and then the database is gone.
	svc = withFake(svc, fakeLookup{before: func() { _ = database.Close() }})
	_, err := svc.FindMatches(t.Context(), movies.ID, "gladiator")
	assert.Error(t, err)
	_, ok := errors.AsType[*catalog.ProviderError](err)
	assert.False(t, ok)
}

func TestFetchMatch(t *testing.T) {
	svc, cols := newService(t)
	svc = withFake(svc, fakeLookup{})
	have := saveMatch(t, svc, cols["movie"].ID, "movie/1").Item
	found, err := svc.FetchMatch(t.Context(), cols["movie"].ID, "tmdb:movie/1")
	assert.NoError(t, err)
	assert.Equal(t, fakeMatches[0], found.Match)
	assert.Equal(t, have.ID, found.Item.Item.ID)
	_, err = svc.FetchMatch(t.Context(), cols["movie"].ID, "gladiator")
	assert.IsError(t, err, catalog.ErrWrongRef)
}
