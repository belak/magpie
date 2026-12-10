package music_test

import (
	"context"
	"net/url"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/kind/music"
	"github.com/belak/magpie/internal/provider/musicbrainz"
)

const (
	groupID   = "5c8a6b6e-1111-4c47-8f2b-0a1b2c3d4e5f"
	releaseID = "0f0e0d0c-3333-4c47-8f2b-0a1b2c3d4e5f"
)

var romanza = musicbrainz.ReleaseGroup{ID: groupID, Title: "Romanza", FirstReleaseDate: "1996", PrimaryType: "Album", Artist: "Andrea Bocelli"}

type fakeMB struct{ calls []string }

func (f *fakeMB) SearchReleaseGroups(context.Context, string) ([]musicbrainz.ReleaseGroup, error) {
	return []musicbrainz.ReleaseGroup{romanza}, nil
}
func (f *fakeMB) ReleaseGroup(_ context.Context, id string) (musicbrainz.ReleaseGroup, error) {
	f.calls = append(f.calls, "group:"+id)
	return romanza, nil
}
func (f *fakeMB) ReleaseGroupOfRelease(_ context.Context, id string) (musicbrainz.ReleaseGroup, error) {
	f.calls = append(f.calls, "release:"+id)
	return romanza, nil
}

func TestParseRefMusic(t *testing.T) {
	l := music.NewLookup(&fakeMB{})
	for _, ref := range []string{
		"https://musicbrainz.org/release-group/" + groupID,
		"https://musicbrainz.org/release/" + releaseID + "?foo=bar",
		groupID,
		"5C8A6B6E-1111-4C47-8F2B-0A1B2C3D4E5F",
	} {
		assert.True(t, l.IsRef(ref), ref)
	}
	assert.False(t, l.IsRef("romanza"))
	assert.True(t, l.IsRef("musicbrainz:"+groupID))
}

func TestMusicFetchRelease(t *testing.T) {
	f := &fakeMB{}
	l := music.NewLookup(f)
	m, err := l.Fetch(context.Background(), "https://musicbrainz.org/release/"+releaseID)
	assert.NoError(t, err)
	assert.Equal(t, []string{"release:" + releaseID}, f.calls)
	assert.Equal(t, groupID, m.ID)
	assert.Equal(t, "1996 · Andrea Bocelli", m.Meta)
	assert.Equal(t, url.Values{"title": {"Romanza"}, "year": {"1996"}, "artist": {"Andrea Bocelli"}}, m.Values)

	_, err = l.Fetch(context.Background(), "5C8A6B6E-1111-4C47-8F2B-0A1B2C3D4E5F")
	assert.NoError(t, err)
	assert.Equal(t, "group:"+groupID, f.calls[1])
	assert.Equal(t, "musicbrainz", l.Provider())
}

func TestMusicSearch(t *testing.T) {
	ms, err := music.NewLookup(&fakeMB{}).Search(context.Background(), "romanza")
	assert.NoError(t, err)
	assert.Equal(t, "Romanza", ms[0].Title)
	assert.Equal(t, "1996 · Andrea Bocelli", ms[0].Meta)
}
