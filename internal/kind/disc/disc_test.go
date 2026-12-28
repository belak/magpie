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

func want(format string) catalog.Want {
	return catalog.Want{Format: format, Details: json.RawMessage(`{}`)}
}

func TestDiscSummary(t *testing.T) {
	upgrade := func(f string) bool { return f == "DVD" }
	assert.Equal(t, []catalog.SummaryPart{{Text: "Blu-ray", Format: true}},
		disc.Summary([]catalog.Copy{cp("Blu-ray", true)}, nil, upgrade))
	// Copies in the same format count as ripped when one of them is.
	assert.Equal(t, []catalog.SummaryPart{{Text: "DVD", Format: true, Upgrade: true}},
		disc.Summary([]catalog.Copy{cp("DVD", false), cp("DVD", true)}, nil, upgrade))
	assert.Equal(t, []catalog.SummaryPart{{Text: "4K"}},
		disc.Summary(nil, []catalog.Want{want("4K"), want("4K")}, upgrade))
	// Each format says whether it's ripped and worth upgrading.
	assert.Equal(t, []catalog.SummaryPart{
		{Text: "DVD", Format: true, Upgrade: true, NotRipped: "not ripped"},
		{Text: "Blu-ray", Format: true},
	}, disc.Summary([]catalog.Copy{cp("DVD", false), cp("Blu-ray", true)}, nil, upgrade))
	assert.Equal(t, []catalog.SummaryPart{{Text: "DVD", Format: true, Upgrade: true}, {Text: "Blu-ray"}},
		disc.Summary([]catalog.Copy{cp("DVD", true)}, []catalog.Want{want("Blu-ray")}, upgrade))
	assert.Equal(t, []catalog.SummaryPart{{Text: "Any format"}}, disc.Summary(nil, []catalog.Want{want("")}, upgrade))
	assert.Equal(t, []catalog.SummaryPart{{Text: "No format", Format: true, NotRipped: "not ripped"}},
		disc.Summary([]catalog.Copy{cp("", false)}, nil, upgrade))
	assert.Zero(t, disc.Summary(nil, nil, upgrade))
}

func TestWorthUpgrading(t *testing.T) {
	c := disc.Copies{Upgrades: disc.VideoUpgrades}
	for format, want := range map[string]bool{"DVD": true, "VHS": true, "Blu-ray": false, "4K": false, "Digital": false} {
		assert.Equal(t, want, c.WorthUpgrading(format), format)
	}
	audio := disc.Copies{Upgrades: disc.AudioUpgrades}
	for format, want := range map[string]bool{"Cassette": true, "Digital": true, "CD": false, "Vinyl": false} {
		assert.Equal(t, want, audio.WorthUpgrading(format), format)
	}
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

func TestSetRipped(t *testing.T) {
	out, err := disc.Copies{}.SetRipped(json.RawMessage(`{}`), true)
	assert.NoError(t, err)
	assert.Equal(t, `{"ripped":true}`, string(out))
}
