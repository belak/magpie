package tv_test

import (
	"encoding/json"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/tv"
)

func downton() (catalog.Item, []catalog.Copy, []catalog.Want) {
	item := catalog.Item{Kind: "tv", Details: json.RawMessage(`{"seasons":[1,2,3,4,5,6]}`)}
	copies := []catalog.Copy{
		{Format: "Blu-ray", Details: json.RawMessage(`{"seasons":[
			{"number":1,"ripped":true},{"number":2,"ripped":true},
			{"number":3,"ripped":true},{"number":5,"ripped":true},
			{"number":6,"ripped":false}]}`)},
		{Format: "DVD", Details: json.RawMessage(`{"seasons":[{"number":4,"ripped":true}]}`)},
	}
	wants := []catalog.Want{{Details: json.RawMessage(`{"seasons":[4]}`)}}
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
	copies := []catalog.Copy{{Format: "DVD", Details: json.RawMessage(
		`{"seasons":[{"number":1,"ripped":true},{"number":2,"ripped":true},{"number":3,"ripped":true}]}`)}}
	rows := tv.SeasonRows(item, copies, nil)
	assert.Equal(t, 5, len(rows))
	assert.Equal(t, tv.SeasonRow{Number: 5}, rows[4])
}

func TestSeasonRowsUnionWithUnknownSeason(t *testing.T) {
	item := catalog.Item{Details: json.RawMessage(`{"seasons":[1]}`)}
	wants := []catalog.Want{{Details: json.RawMessage(`{"seasons":[2]}`)}}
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
	assert.Equal(t, "Blu-ray S1-3, S5-6 · DVD S4 · not ripped: S6 · wanted: S4",
		tv.New().Summary(item, copies, wants))
	assert.Equal(t, "", tv.New().Summary(item, nil, nil))
}

func TestValidateCopy(t *testing.T) {
	k := tv.New()
	out, err := k.ValidateCopy(json.RawMessage(`{"seasons":[{"number":2},{"number":1,"ripped":true}]}`))
	assert.NoError(t, err)
	assert.Equal(t, `{"seasons":[{"number":1,"ripped":true},{"number":2,"ripped":false}]}`, string(out))
	_, err = k.ValidateCopy(json.RawMessage(`{"seasons":[{"number":1},{"number":1}]}`))
	assert.Error(t, err)
	_, err = k.ValidateCopy(json.RawMessage(`{"seasons":[{"number":0}]}`))
	assert.Error(t, err)
	_, err = k.ValidateCopy(json.RawMessage(`{"seasons":[]}`))
	assert.Error(t, err)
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
	out, err = k.ValidateWant(json.RawMessage(`{"seasons":[4]}`))
	assert.NoError(t, err)
	assert.Equal(t, `{"seasons":[4]}`, string(out))
}
