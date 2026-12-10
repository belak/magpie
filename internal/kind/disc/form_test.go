package disc_test

import (
	"net/url"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/kind/disc"
)

func TestDiscParseCopy(t *testing.T) {
	out, err := disc.ParseCopy(url.Values{"ripped": {"on"}})
	assert.NoError(t, err)
	assert.Equal(t, `{"ripped":true}`, string(out))
	out, err = disc.ParseCopy(url.Values{})
	assert.NoError(t, err)
	assert.Equal(t, `{"ripped":false}`, string(out))
}
