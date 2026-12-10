package tv_test

import (
	"net/url"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/tv"
)

func TestParseRanges(t *testing.T) {
	cases := map[string][]int{
		"":          {},
		"4":         {4},
		"1-3, 5-6":  {1, 2, 3, 5, 6},
		"S1-3,s5":   {1, 2, 3, 5},
		" 3, 1 ,2 ": {1, 2, 3},
		"1-2, 2-3":  {1, 2, 3},
	}
	for in, want := range cases {
		got, err := tv.ParseRanges(in)
		assert.NoError(t, err, in)
		assert.Equal(t, want, got, in)
	}
	for _, bad := range []string{"x", "3-1", "0", "1-", "-2", "1-100000", "1--2"} {
		_, err := tv.ParseRanges(bad)
		assert.Error(t, err, bad)
	}
}

func TestFormRangesRoundTrip(t *testing.T) {
	assert.Equal(t, "1-3, 5-6", tv.FormRanges([]int{1, 2, 3, 5, 6}))
}

func TestTVParseCopy(t *testing.T) {
	out, err := tv.New().ParseCopy(catalog.Item{}, url.Values{
		"seasons": {"1-2"}, "ripped_seasons": {"2-3"},
	})
	assert.NoError(t, err)
	// a ripped season that isn't owned is ignored
	assert.Equal(t, `{"seasons":[{"number":1,"ripped":false},{"number":2,"ripped":true}]}`, string(out))
	_, err = tv.New().ParseCopy(catalog.Item{}, url.Values{"seasons": {"x"}})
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

func TestTVParseWant(t *testing.T) {
	out, err := tv.New().ParseWant(catalog.Item{}, url.Values{"want_seasons": {"4"}})
	assert.NoError(t, err)
	assert.Equal(t, `{"seasons":[4]}`, string(out))
}
