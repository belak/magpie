package catalog_test

import (
	"encoding/json"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
)

func TestSortTitle(t *testing.T) {
	cases := map[string]string{
		"The Firm":         "Firm",
		"A Bug's Life":     "Bug's Life",
		"An American Tail": "American Tail",
		"Theodore Rex":     "Theodore Rex",
		"  The  ":          "The",
		"007: Skyfall":     "007: Skyfall",
		"the matrix":       "matrix",
	}
	for in, want := range cases {
		assert.Equal(t, want, catalog.SortTitle(in), in)
	}
}

func TestDecodeStrictRejectsUnknownFields(t *testing.T) {
	var v struct {
		Artist string `json:"artist"`
	}
	assert.NoError(t, catalog.DecodeStrict(json.RawMessage(`{"artist":"x"}`), &v))
	assert.Error(t, catalog.DecodeStrict(json.RawMessage(`{"nope":1}`), &v))
	assert.NoError(t, catalog.DecodeStrict(nil, &v))
	assert.NoError(t, catalog.DecodeStrict(json.RawMessage(`null`), &v))
}

type fakeKind struct{ name string }

func (k fakeKind) Name() string      { return k.name }
func (k fakeKind) Label() string     { return k.name }
func (k fakeKind) Formats() []string { return nil }
func (k fakeKind) ValidateDetails(raw json.RawMessage) (json.RawMessage, error) {
	return raw, nil
}
func (k fakeKind) ValidateCopy(raw json.RawMessage) (json.RawMessage, error) { return raw, nil }
func (k fakeKind) ValidateWant(raw json.RawMessage) (json.RawMessage, error) { return raw, nil }
func (k fakeKind) CopyDetails(int, bool) (json.RawMessage, error)            { return nil, nil }
func (k fakeKind) WantDetails(int) (json.RawMessage, error)                  { return nil, nil }
func (k fakeKind) SearchText(json.RawMessage) []string                       { return nil }
func (k fakeKind) WorthUpgrading(string) bool                                { return false }
func (k fakeKind) Summary(catalog.Item, []catalog.Copy, []catalog.Want) []catalog.SummaryPart {
	return nil
}
func (k fakeKind) Fulfills(catalog.Item, catalog.Want, catalog.Copy, []catalog.Copy) bool {
	return false
}
func (k fakeKind) Seasonal() bool { return false }
func (k fakeKind) Groups(catalog.Item, []catalog.Copy, []catalog.Want) []catalog.Group {
	return nil
}
func (k fakeKind) Ripped(json.RawMessage) (bool, bool) { return false, false }
func (k fakeKind) SetRipped(raw json.RawMessage, _ bool) (json.RawMessage, error) {
	return raw, nil
}
func (k fakeKind) Byline(json.RawMessage) string { return "" }

func TestRegistry(t *testing.T) {
	r := catalog.NewRegistry(fakeKind{"movie"}, fakeKind{"tv"})
	k, ok := r.Get("tv")
	assert.True(t, ok)
	assert.Equal(t, "tv", k.Name())
	_, ok = r.Get("book")
	assert.False(t, ok)
	assert.Equal(t, 2, len(r.All()))
	assert.Equal(t, "movie", r.All()[0].Name())
}

func TestSeasonRanges(t *testing.T) {
	assert.Equal(t, "", catalog.SeasonRanges(nil))
	assert.Equal(t, "S4", catalog.SeasonRanges([]int{4}))
	assert.Equal(t, "S1-3, S5-6", catalog.SeasonRanges([]int{5, 1, 2, 6, 3}))
}
