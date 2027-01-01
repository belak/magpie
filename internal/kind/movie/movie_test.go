package movie_test

import (
	"encoding/json"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/kind/movie"
)

func TestMovieDetailsAreEmpty(t *testing.T) {
	k := movie.New()
	out, err := k.ValidateDetails(nil)
	assert.NoError(t, err)
	assert.Equal(t, `{}`, string(out))
	_, err = k.ValidateDetails(json.RawMessage(`{"director":"x"}`))
	assert.Error(t, err)
	out, err = k.ValidateWant(nil)
	assert.NoError(t, err)
	assert.Equal(t, `{}`, string(out))
}

func TestCopyDetails(t *testing.T) {
	out, err := movie.New().CopyDetails(0, true)
	assert.NoError(t, err)
	assert.Equal(t, `{"ripped":true}`, string(out))
}

func TestWantDetails(t *testing.T) {
	out, err := movie.New().WantDetails(0)
	assert.NoError(t, err)
	assert.Equal(t, `{}`, string(out))
}
