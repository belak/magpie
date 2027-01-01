package music_test

import (
	"encoding/json"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/kind/music"
)

func TestMusicSearchTextAndValidation(t *testing.T) {
	k := music.New()
	out, err := k.ValidateDetails(json.RawMessage(`{"artist":" Jonathan Stout "}`))
	assert.NoError(t, err)
	assert.Equal(t, `{"artist":"Jonathan Stout"}`, string(out))
	assert.Equal(t, []string{"Jonathan Stout"}, k.SearchText(out))
	_, err = k.ValidateDetails(json.RawMessage(`{"label":"x"}`))
	assert.Error(t, err)
	assert.Equal(t, []string{"CD", "Vinyl", "Cassette", "Digital", "Other"}, k.Formats())
}

func TestMusicByline(t *testing.T) {
	assert.Equal(t, "Jonathan Stout", music.New().Byline(json.RawMessage(`{"artist":"Jonathan Stout"}`)))
	assert.Equal(t, "", music.New().Byline(json.RawMessage(`{}`)))
}

func TestCopyDetails(t *testing.T) {
	out, err := music.New().CopyDetails(0, true)
	assert.NoError(t, err)
	assert.Equal(t, `{"ripped":true}`, string(out))
}
