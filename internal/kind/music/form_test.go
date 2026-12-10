package music_test

import (
	"net/url"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/kind/music"
)

func TestMusicParseDetails(t *testing.T) {
	out, err := music.New().ParseDetails(url.Values{"artist": {"Jonathan Stout"}})
	assert.NoError(t, err)
	assert.Equal(t, `{"artist":"Jonathan Stout"}`, string(out))
}
