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
