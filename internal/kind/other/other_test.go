package other_test

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/other"
)

func TestOtherHasOnlyNotes(t *testing.T) {
	k := other.New()
	assert.Zero(t, k.Formats())
	_, applies := k.Ripped(json.RawMessage(`{}`))
	assert.False(t, applies)

	details, err := k.ParseCopy(catalog.Item{}, url.Values{"ripped": {"on"}})
	assert.NoError(t, err)
	assert.Equal(t, `{}`, string(details))
	_, err = k.ValidateCopy(json.RawMessage(`{"ripped":true}`))
	assert.Error(t, err)
}

func TestOtherSummary(t *testing.T) {
	k := other.New()
	assert.Zero(t, k.Summary(catalog.Item{}, nil, nil))
	assert.Equal(t, []catalog.SummaryPart{{Text: "1 copy"}}, k.Summary(catalog.Item{}, make([]catalog.Copy, 1), nil))
	assert.Equal(t, []catalog.SummaryPart{{Text: "2 copies"}, {Text: "1 copy"}},
		k.Summary(catalog.Item{}, make([]catalog.Copy, 2), make([]catalog.Want, 1)))
}

func TestCopyDetails(t *testing.T) {
	out, err := other.New().CopyDetails(0, true)
	assert.NoError(t, err)
	assert.Equal(t, `{}`, string(out))
}
