package tv_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/tv"
)

func TestTVParseCopy(t *testing.T) {
	out, err := tv.New().ParseCopy(catalog.Item{}, url.Values{"season": {"4"}, "ripped": {"on"}})
	assert.NoError(t, err)
	assert.Equal(t, `{"season":4,"ripped":true}`, string(out))
	_, err = tv.New().ParseCopy(catalog.Item{}, url.Values{"season": {"x"}})
	assert.Error(t, err)
	_, err = tv.New().ParseCopy(catalog.Item{}, url.Values{})
	assert.Error(t, err)
}

func TestTVParseDetails(t *testing.T) {
	out, err := tv.New().ParseDetails(url.Values{"season_count": {"3"}})
	assert.NoError(t, err)
	assert.Equal(t, `{"seasons":[1,2,3]}`, string(out))
	out, err = tv.New().ParseDetails(url.Values{})
	assert.NoError(t, err)
	assert.Equal(t, `{"seasons":[]}`, string(out))
	for _, bad := range []string{"-1", "x", "1000"} {
		_, err = tv.New().ParseDetails(url.Values{"season_count": {bad}})
		assert.Error(t, err, bad)
	}
}

func TestTVParseWants(t *testing.T) {
	str := func(raws []json.RawMessage) []string {
		out := []string{}
		for _, r := range raws {
			out = append(out, string(r))
		}
		return out
	}
	out, err := tv.New().ParseWants(catalog.Item{}, url.Values{})
	assert.NoError(t, err)
	assert.Equal(t, []string{`{}`}, str(out))
	out, err = tv.New().ParseWants(catalog.Item{}, url.Values{"want_seasons": {"4"}})
	assert.NoError(t, err)
	assert.Equal(t, []string{`{"season":4}`}, str(out))
	for _, bad := range []string{"4-5", "4, 5", "x"} {
		_, err = tv.New().ParseWants(catalog.Item{}, url.Values{"want_seasons": {bad}})
		assert.Error(t, err, bad)
	}
	_, err = tv.New().ParseWants(catalog.Item{}, url.Values{"want_seasons": {"4-5"}})
	assert.Contains(t, err.Error(), "one season per entry")
}
