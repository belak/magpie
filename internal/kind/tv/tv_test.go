package tv_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/movie"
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

func TestGroupsTV(t *testing.T) {
	item := catalog.Item{Details: json.RawMessage(`{"seasons":[1,2,3]}`)}
	cp := func(season int, id int64) catalog.Copy {
		return catalog.Copy{ID: id, Details: json.RawMessage(fmt.Sprintf(`{"season":%d}`, season))}
	}
	copies := []catalog.Copy{cp(1, 1), cp(1, 2), cp(3, 3)}
	wants := []catalog.Want{
		{ID: 1, Details: json.RawMessage(`{"season":4}`)},
		{ID: 2, Details: json.RawMessage(`{}`)},
	}
	groups := tv.New().Groups(item, copies, wants)

	var labels []string
	for _, g := range groups {
		labels = append(labels, g.Label)
	}
	assert.Equal(t, []string{"1", "2", "3", "4", "All"}, labels)
	assert.Equal(t, []catalog.Copy{cp(1, 1), cp(1, 2)}, groups[0].Copies)
	assert.Equal(t, 1, groups[0].Season)
	assert.Equal(t, 0, len(groups[1].Copies))
	assert.Equal(t, 2, groups[1].Season)
	assert.Equal(t, 0, len(groups[3].Copies))
	assert.Equal(t, 1, len(groups[3].Wants))
	assert.Equal(t, int64(2), groups[4].Wants[0].ID)
	assert.Equal(t, 0, groups[4].Season)
}

func TestTVRipped(t *testing.T) {
	ripped, applies := tv.New().Ripped(json.RawMessage(`{"season":1,"ripped":true}`))
	assert.True(t, ripped)
	assert.True(t, applies)
}

func TestSetRipped(t *testing.T) {
	k := tv.New()
	out, err := k.SetRipped(json.RawMessage(`{"season":4,"ripped":false}`), true)
	assert.NoError(t, err)
	assert.Equal(t, `{"season":4,"ripped":true}`, string(out))
	out, err = k.SetRipped(out, false)
	assert.NoError(t, err)
	assert.Equal(t, `{"season":4,"ripped":false}`, string(out))
}

// texts joins a summary's phrases for comparing.
func texts(parts []catalog.SummaryPart) string {
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = p.Text
	}
	return strings.Join(out, " · ")
}

func TestSummary(t *testing.T) {
	item, copies, wants := downton()
	assert.Equal(t, "Blu-ray S1-3, S5-6 · DVD S4 · Any format S4",
		texts(tv.New().Summary(item, copies, wants)))
	assert.Zero(t, tv.New().Summary(item, nil, nil))
}

func TestSummaryRipped(t *testing.T) {
	cp := func(format string, season int, ripped bool) catalog.Copy {
		return catalog.Copy{Format: format, Details: json.RawMessage(fmt.Sprintf(`{"season":%d,"ripped":%t}`, season, ripped))}
	}
	k, item := tv.New(), catalog.Item{Kind: "tv"}
	assert.Equal(t, []catalog.SummaryPart{{Text: "Blu-ray S1-2", Format: true}},
		k.Summary(item, []catalog.Copy{cp("Blu-ray", 1, true), cp("Blu-ray", 2, true)}, nil))
	// Ripping is per format: the DVDs are all unripped, one Blu-ray is.
	assert.Equal(t, []catalog.SummaryPart{
		{Text: "DVD S1-2", Format: true, Upgrade: true, NotRipped: "not ripped"},
		{Text: "Blu-ray S3-4", Format: true, NotRipped: "not ripped: S4"},
	}, k.Summary(item, []catalog.Copy{cp("DVD", 1, false), cp("DVD", 2, false), cp("Blu-ray", 3, true), cp("Blu-ray", 4, false)}, nil))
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
	assert.Equal(t, "Blu-ray S1-3, S5-6 · DVD S4 · Any format S4-5",
		texts(tv.New().Summary(item, copies, wants)))
	wants = []catalog.Want{
		{Format: "Blu-ray", Details: json.RawMessage(`{"season":2}`)},
		{Details: json.RawMessage(`{}`)},
		{Format: "Blu-ray", Details: json.RawMessage(`{"season":1}`)},
		{Format: "4K", Details: json.RawMessage(`{}`)},
	}
	assert.Equal(t, "Blu-ray S1-2 · Any format, all seasons · 4K, all seasons", texts(tv.New().Summary(item, nil, wants)))
	assert.Equal(t, "S1", texts(tv.New().Summary(item, []catalog.Copy{{Details: json.RawMessage(`{"season":1}`)}}, nil)))
	assert.Equal(t, "Any format, all seasons", texts(tv.New().Summary(item, nil, []catalog.Want{{Details: json.RawMessage(`{}`)}})))
}

func TestCopyDetails(t *testing.T) {
	out, err := tv.New().CopyDetails(2, true)
	assert.NoError(t, err)
	assert.Equal(t, `{"season":2,"ripped":true}`, string(out))
	for _, bad := range []int{-1, 0, 501} {
		_, err = tv.New().CopyDetails(bad, false)
		var verr *catalog.ValidationError
		assert.True(t, errors.As(err, &verr), "season %d", bad)
		assert.Equal(t, "details", verr.Field)
	}
}

func TestWantDetails(t *testing.T) {
	for season, want := range map[int]string{0: `{}`, 3: `{"season":3}`} {
		out, err := tv.New().WantDetails(season)
		assert.NoError(t, err)
		assert.Equal(t, want, string(out))
	}
	for _, bad := range []int{-1, 501} {
		_, err := tv.New().WantDetails(bad)
		assert.Error(t, err, "season %d", bad)
	}
}

func TestSeasons(t *testing.T) {
	item := catalog.Item{Details: json.RawMessage(`{"seasons":[1,2,3]}`)}
	assert.Equal(t, []int{1, 2, 3}, catalog.Seasons(tv.New(), item))
	assert.Equal(t, nil, catalog.Seasons(tv.New(), catalog.Item{}))
	assert.Equal(t, nil, catalog.Seasons(movie.New(), catalog.Item{}))
}
