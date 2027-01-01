// Package disc holds what movie, music, and other kinds share: a copy is
// ripped or not, and wants carry no extra data.
package disc

import (
	"cmp"
	"encoding/json"
	"slices"

	"github.com/belak/magpie/internal/catalog"
)

var (
	VideoFormats = []string{"Blu-ray", "4K", "DVD", "VHS", "Digital", "Other"}
	AudioFormats = []string{"CD", "Vinyl", "Cassette", "Digital", "Other"}

	// VideoUpgrades are the video formats worth replacing with Blu-ray.
	// Digital isn't one: it's often the only option, and a wishlist entry
	// says when it's worth replacing.
	VideoUpgrades = []string{"DVD", "VHS"}
	// AudioUpgrades are the audio formats worth replacing with a CD.
	AudioUpgrades = []string{"Cassette", "Digital"}
)

// CopyDetails is the kind JSON of a disc copy.
type CopyDetails struct {
	Ripped bool `json:"ripped"`
}

// ValidateCopy normalizes disc copy JSON.
func ValidateCopy(raw json.RawMessage) (json.RawMessage, error) {
	var d CopyDetails
	if err := catalog.DecodeStrict(raw, &d); err != nil {
		return nil, err
	}
	return json.Marshal(d)
}

// ValidateEmpty accepts only an empty object, for kinds with no extra
// fields.
func ValidateEmpty(raw json.RawMessage) (json.RawMessage, error) {
	var d struct{}
	if err := catalog.DecodeStrict(raw, &d); err != nil {
		return nil, err
	}
	return json.RawMessage(`{}`), nil
}

// Summary describes copies and wishlist entries: a part per format owned,
// then a part per format wanted. upgrade says which formats are worth
// upgrading. A format is ripped when any copy in it is.
func Summary(copies []catalog.Copy, wants []catalog.Want, upgrade func(string) bool) []catalog.SummaryPart {
	var parts []catalog.SummaryPart
	owned := map[string]int{} // format to its index in parts
	for _, c := range copies {
		i, ok := owned[c.Format]
		if !ok {
			i = len(parts)
			owned[c.Format] = i
			parts = append(parts, catalog.SummaryPart{
				Text: cmp.Or(c.Format, "No format"), Format: true,
				Upgrade: upgrade(c.Format), NotRipped: "not ripped",
			})
		}
		var d CopyDetails
		if json.Unmarshal(c.Details, &d) == nil && d.Ripped {
			parts[i].NotRipped = ""
		}
	}
	var wanted []string
	for _, w := range wants {
		if !slices.Contains(wanted, w.Format) {
			wanted = append(wanted, w.Format)
			parts = append(parts, catalog.SummaryPart{Text: cmp.Or(w.Format, "Any format")})
		}
	}
	return parts
}

// Copies implements the copy, want, and summary parts of catalog.Kind for
// disc kinds. Embed it in a kind.
type Copies struct {
	// Upgrades are the kind's formats worth upgrading.
	Upgrades []string
}

// WorthUpgrading reports whether format is one of c.Upgrades.
func (c Copies) WorthUpgrading(format string) bool {
	return slices.Contains(c.Upgrades, format)
}

func (Copies) ValidateCopy(raw json.RawMessage) (json.RawMessage, error) {
	return ValidateCopy(raw)
}

func (Copies) ValidateWant(raw json.RawMessage) (json.RawMessage, error) {
	return ValidateEmpty(raw)
}

// CopyDetails ignores season, since a disc copy is the whole item.
func (Copies) CopyDetails(_ int, ripped bool) (json.RawMessage, error) {
	return json.Marshal(CopyDetails{Ripped: ripped})
}

func (Copies) WantDetails(int) (json.RawMessage, error) {
	return json.RawMessage(`{}`), nil
}

func (c Copies) Summary(_ catalog.Item, copies []catalog.Copy, wants []catalog.Want) []catalog.SummaryPart {
	return Summary(copies, wants, c.WorthUpgrading)
}

// Fulfills goes by format alone.
func (Copies) Fulfills(_ catalog.Item, want catalog.Want, added catalog.Copy, _ []catalog.Copy) bool {
	return catalog.FormatFulfills(want, added)
}

func (Copies) Seasonal() bool { return false }

// Groups puts everything in one unlabeled group.
func (Copies) Groups(_ catalog.Item, copies []catalog.Copy, wants []catalog.Want) []catalog.Group {
	return []catalog.Group{{Copies: copies, Wants: wants}}
}

func (Copies) Ripped(raw json.RawMessage) (bool, bool) {
	var d CopyDetails
	_ = json.Unmarshal(raw, &d)
	return d.Ripped, true
}

func (Copies) SetRipped(_ json.RawMessage, ripped bool) (json.RawMessage, error) {
	return json.Marshal(CopyDetails{Ripped: ripped})
}
