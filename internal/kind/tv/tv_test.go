package tv_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/tv"
)

func downton() (catalog.Item, []catalog.Copy, []catalog.Want) {
	item := catalog.Item{Kind: "tv", Details: json.RawMessage(`{"seasons":[1,2,3,4,5,6]}`)}
	season := func(format string, n int, ripped bool) catalog.Copy {
		raw, _ := json.Marshal(tv.CopyDetails{Season: n, Ripped: ripped})
		return catalog.Copy{Format: format, Details: raw}
	}
	copies := []catalog.Copy{
		season("Blu-ray", 1, true), season("Blu-ray", 2, true), season("Blu-ray", 3, true),
		season("DVD", 4, true), season("Blu-ray", 5, true), season("Blu-ray", 6, false),
	}
	wants := []catalog.Want{{Details: json.RawMessage(`{"season":4}`)}}
	return item, copies, wants
}

func TestSeasonRowsDownton(t *testing.T) {
	rows := tv.SeasonRows(downton())
	assert.Equal(t, 6, len(rows))
	assert.Equal(t, tv.SeasonRow{Number: 4, Owned: true,
		Formats: []string{"DVD"}, Ripped: true, Wanted: true}, rows[3])
	assert.Equal(t, tv.SeasonRow{Number: 6, Owned: true,
		Formats: []string{"Blu-ray"}}, rows[5])
}

func TestSeasonRowsGap(t *testing.T) {
	item := catalog.Item{Details: json.RawMessage(`{"seasons":[1,2,3,4,5]}`)}
	var copies []catalog.Copy
	for _, n := range []int{1, 2, 3} {
		copies = append(copies, catalog.Copy{Format: "DVD", Details: json.RawMessage(fmt.Sprintf(`{"season":%d,"ripped":true}`, n))})
	}
	rows := tv.SeasonRows(item, copies, nil)
	assert.Equal(t, 5, len(rows))
	assert.Equal(t, tv.SeasonRow{Number: 5}, rows[4])
}

func TestSeasonRowsUnionWithUnknownSeason(t *testing.T) {
	item := catalog.Item{Details: json.RawMessage(`{"seasons":[1]}`)}
	wants := []catalog.Want{{Details: json.RawMessage(`{"season":2}`)}}
	rows := tv.SeasonRows(item, nil, wants)
	assert.Equal(t, 2, len(rows))
	assert.True(t, rows[1].Wanted)
}

func TestRanges(t *testing.T) {
	assert.Equal(t, "", tv.Ranges(nil))
	assert.Equal(t, "S4", tv.Ranges([]int{4}))
	assert.Equal(t, "S1-3, S5-6", tv.Ranges([]int{5, 1, 2, 6, 3}))
}

func TestSummary(t *testing.T) {
	item, copies, wants := downton()
	assert.Equal(t, "Blu-ray S1-3, S5-6 · DVD S4 · not ripped: S6 · wishlist: S4",
		tv.New().Summary(item, copies, wants))
	assert.Equal(t, "", tv.New().Summary(item, nil, nil))
}

func TestValidateCopy(t *testing.T) {
	k := tv.New()
	out, err := k.ValidateCopy(json.RawMessage(`{"season":4}`))
	assert.NoError(t, err)
	assert.Equal(t, `{"season":4,"ripped":false}`, string(out))
	for _, bad := range []string{`{}`, `{"season":0}`, `{"season":501}`, `{"seasons":[{"number":1}]}`} {
		_, err = k.ValidateCopy(json.RawMessage(bad))
		assert.Error(t, err, bad)
	}
}

func TestValidateDetailsAndWant(t *testing.T) {
	k := tv.New()
	out, err := k.ValidateDetails(json.RawMessage(`{"seasons":[3,1,2]}`))
	assert.NoError(t, err)
	assert.Equal(t, `{"seasons":[1,2,3]}`, string(out))
	out, err = k.ValidateDetails(nil)
	assert.NoError(t, err)
	assert.Equal(t, `{"seasons":[]}`, string(out))
	_, err = k.ValidateDetails(json.RawMessage(`{"seasons":[1,1]}`))
	assert.Error(t, err)

}

func TestValidateWant(t *testing.T) {
	k := tv.New()
	cases := map[string]string{`{"season":4}`: `{"season":4}`, `{}`: `{}`, `{"season":0}`: `{}`, ``: `{}`}
	for in, want := range cases {
		out, err := k.ValidateWant(json.RawMessage(in))
		assert.NoError(t, err, in)
		assert.Equal(t, want, string(out), in)
	}
	for _, bad := range []string{`{"season":-1}`, `{"season":501}`, `{"seasons":[4]}`} {
		_, err := k.ValidateWant(json.RawMessage(bad))
		assert.Error(t, err, bad)
	}
}

func TestSummaryWishlist(t *testing.T) {
	item, copies, _ := downton()
	wants := []catalog.Want{{Details: json.RawMessage(`{"season":5}`)}, {Details: json.RawMessage(`{"season":4}`)}}
	assert.Equal(t, "Blu-ray S1-3, S5-6 · DVD S4 · not ripped: S6 · wishlist: S4-5",
		tv.New().Summary(item, copies, wants))
	assert.Equal(t, "wishlist", tv.New().Summary(item, nil, []catalog.Want{{Details: json.RawMessage(`{}`)}}))
}
