package music

import (
	"context"
	"errors"
	"fmt"
	"net/url"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/provider/musicbrainz"
)

// MusicBrainz is the part of the MusicBrainz client music lookups use.
type MusicBrainz interface {
	SearchReleaseGroups(ctx context.Context, query string) ([]musicbrainz.ReleaseGroup, error)
	ReleaseGroup(ctx context.Context, id string) (musicbrainz.ReleaseGroup, error)
	ReleaseGroupOfRelease(ctx context.Context, releaseID string) (musicbrainz.ReleaseGroup, error)
}

// Lookup finds albums on MusicBrainz. A link to one pressing resolves to
// its album.
type Lookup struct{ client MusicBrainz }

var _ catalog.Lookup = (*Lookup)(nil)

func NewLookup(c MusicBrainz) *Lookup { return &Lookup{client: c} }

func (*Lookup) Provider() string      { return "musicbrainz" }
func (*Lookup) ProviderLabel() string { return "MusicBrainz" }

// PageURL is the release group's page on MusicBrainz.
func (*Lookup) PageURL(id string) string {
	return "https://musicbrainz.org/release-group/" + url.PathEscape(id)
}

func (*Lookup) IsRef(s string) bool {
	_, _, ok := musicbrainz.ParseRef(s)
	return ok
}

func (l *Lookup) Search(ctx context.Context, query string) ([]catalog.Match, error) {
	groups, err := l.client.SearchReleaseGroups(ctx, query)
	if err != nil {
		return nil, err
	}
	matches := make([]catalog.Match, len(groups))
	for i, g := range groups {
		matches[i] = albumMatch(g)
	}
	return matches, nil
}

func (l *Lookup) Fetch(ctx context.Context, ref string) (catalog.Match, error) {
	entity, id, ok := musicbrainz.ParseRef(ref)
	if !ok {
		return catalog.Match{}, catalog.ErrWrongRef
	}
	fetch := l.client.ReleaseGroup
	if entity == "release" {
		fetch = l.client.ReleaseGroupOfRelease
	}
	g, err := fetch(ctx, id)
	if err != nil {
		if errors.Is(err, musicbrainz.ErrNotFound) {
			return catalog.Match{}, catalog.ErrNotFound
		}
		return catalog.Match{}, fmt.Errorf("fetch %s %s: %w", entity, id, err)
	}
	return albumMatch(g), nil
}

func albumMatch(g musicbrainz.ReleaseGroup) catalog.Match {
	year := catalog.Year(g.FirstReleaseDate)
	meta := year
	if g.Artist != "" {
		if meta != "" {
			meta += " · "
		}
		meta += g.Artist
	}
	return catalog.Match{
		Provider: "musicbrainz",
		ID:       g.ID,
		Title:    g.Title,
		Meta:     meta,
		Values:   url.Values{"title": {g.Title}, "year": {year}, "artist": {g.Artist}},
	}
}
