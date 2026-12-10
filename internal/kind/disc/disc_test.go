package disc_test

import (
	"encoding/json"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/disc"
)

func cp(format string, ripped bool) catalog.Copy {
	raw, _ := json.Marshal(disc.CopyDetails{Ripped: ripped})
	return catalog.Copy{Format: format, Details: raw}
}

func want(note string) catalog.Want {
	return catalog.Want{Note: note, Details: json.RawMessage(`{}`)}
}

func TestDiscSummary(t *testing.T) {
	assert.Equal(t, "Blu-ray · ripped",
		disc.Summary([]catalog.Copy{cp("Blu-ray", true)}, nil))
	assert.Equal(t, "CD, Vinyl · ripped",
		disc.Summary([]catalog.Copy{cp("CD", false), cp("Vinyl", true)}, nil))
	assert.Equal(t, "DVD · ripped · wishlist: Blu-ray",
		disc.Summary([]catalog.Copy{cp("DVD", true)}, []catalog.Want{want("Blu-ray")}))
	assert.Equal(t, "wishlist", disc.Summary(nil, []catalog.Want{want("")}))
	assert.Equal(t, "owned", disc.Summary([]catalog.Copy{cp("", false)}, nil))
	assert.Equal(t, "", disc.Summary(nil, nil))
}

func TestDiscValidateCopy(t *testing.T) {
	out, err := disc.ValidateCopy(nil)
	assert.NoError(t, err)
	assert.Equal(t, `{"ripped":false}`, string(out))
	_, err = disc.ValidateCopy(json.RawMessage(`{"ripped":"yes"}`))
	assert.Error(t, err)
	_, err = disc.ValidateCopy(json.RawMessage(`{"seasons":[]}`))
	assert.Error(t, err)
}

func TestGroupsDisc(t *testing.T) {
	copies := []catalog.Copy{cp("DVD", false), cp("Blu-ray", true)}
	wants := []catalog.Want{want("4K")}
	groups := disc.Copies{}.Groups(catalog.Item{}, copies, wants)
	assert.Equal(t, []catalog.Group{{Copies: copies, Wants: wants}}, groups)
}

func TestDiscRipped(t *testing.T) {
	ripped, applies := disc.Copies{}.Ripped(json.RawMessage(`{"ripped":true}`))
	assert.True(t, ripped)
	assert.True(t, applies)
	ripped, _ = disc.Copies{}.Ripped(json.RawMessage(`{}`))
	assert.False(t, ripped)
}
