// Package tv is the TV kind. Items list the seasons that exist, and each
// copy and wishlist entry is one season.
package tv

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/disc"
)

// Details is the kind JSON of a TV item: the seasons that exist.
type Details struct {
	Seasons []int `json:"seasons"`
}

// CopyDetails is the kind JSON of a TV copy: one season.
type CopyDetails struct {
	Season int  `json:"season"`
	Ripped bool `json:"ripped"`
}

// WantDetails is the kind JSON of a TV wishlist entry: one season, or the
// whole show when Season is 0.
type WantDetails struct {
	Season int `json:"season,omitempty"`
}

type Kind struct{}

var _ catalog.Kind = (*Kind)(nil)

func New() *Kind { return &Kind{} }

func (*Kind) Name() string   { return "tv" }
func (*Kind) Seasonal() bool { return true }

// WorthUpgrading reports whether format is a video format worth
// replacing, like DVD.
func (*Kind) WorthUpgrading(format string) bool {
	return slices.Contains(disc.VideoUpgrades, format)
}
func (*Kind) Label() string     { return "TV" }
func (*Kind) Formats() []string { return disc.VideoFormats }

func (*Kind) ValidateDetails(raw json.RawMessage) (json.RawMessage, error) {
	var d Details
	if err := catalog.DecodeStrict(raw, &d); err != nil {
		return nil, err
	}
	seasons, err := validSeasons(d.Seasons)
	if err != nil {
		return nil, err
	}
	return json.Marshal(Details{Seasons: seasons})
}

func (*Kind) ValidateCopy(raw json.RawMessage) (json.RawMessage, error) {
	var d CopyDetails
	if err := catalog.DecodeStrict(raw, &d); err != nil {
		return nil, err
	}
	if d.Season < 1 || d.Season > maxSeason {
		return nil, &catalog.ValidationError{Field: "details", Message: "pick a season"}
	}
	return json.Marshal(d)
}

func (*Kind) ValidateWant(raw json.RawMessage) (json.RawMessage, error) {
	var d WantDetails
	if err := catalog.DecodeStrict(raw, &d); err != nil {
		return nil, err
	}
	if d.Season < 0 || d.Season > maxSeason {
		return nil, &catalog.ValidationError{Field: "details", Message: fmt.Sprintf("season %d is not valid", d.Season)}
	}
	return json.Marshal(d)
}

func (*Kind) SearchText(json.RawMessage) []string { return nil }

// Summary has a part per format owned, with its seasons and which of
// them aren't ripped ("DVD S1-3", "not ripped: S3"), then the wishlisted
// seasons: "wishlist: S4".
func (k *Kind) Summary(_ catalog.Item, copies []catalog.Copy, wants []catalog.Want) []catalog.SummaryPart {
	var (
		parts    []catalog.SummaryPart
		formats  []string
		seasons  = map[string][]int{}
		unripped = map[string][]int{}
	)
	for _, c := range copies {
		if _, ok := seasons[c.Format]; !ok {
			formats = append(formats, c.Format)
		}
		d := decodeCopy(c.Details)
		seasons[c.Format] = append(seasons[c.Format], d.Season)
		if !d.Ripped {
			unripped[c.Format] = append(unripped[c.Format], d.Season)
		}
	}
	for _, f := range formats {
		name := f
		if name == "" {
			name = "Owned"
		}
		part := catalog.SummaryPart{Text: name + " " + Ranges(seasons[f]), Format: true, Upgrade: k.WorthUpgrading(f)}
		switch n := len(unripped[f]); {
		case n == 0:
		case n == len(seasons[f]):
			part.NotRipped = "not ripped"
		default:
			part.NotRipped = "not ripped: " + Ranges(unripped[f])
		}
		parts = append(parts, part)
	}

	if len(wants) > 0 {
		var wished []int
		wholeShow := false
		for _, w := range wants {
			if n := decodeWant(w.Details).Season; n > 0 {
				wished = append(wished, n)
			} else {
				wholeShow = true
			}
		}
		if wholeShow || len(wished) == 0 {
			parts = append(parts, catalog.SummaryPart{Text: "wishlist"})
		} else {
			parts = append(parts, catalog.SummaryPart{Text: "wishlist: " + Ranges(wished)})
		}
	}
	return parts
}

// validSeasons checks season numbers are positive and unique, and returns
// them sorted. A nil input becomes an empty list.
func validSeasons(seasons []int) ([]int, error) {
	out := slices.Clone(seasons)
	if out == nil {
		out = []int{}
	}
	slices.Sort(out)
	for i, n := range out {
		if n < 1 || n > maxSeason {
			return nil, &catalog.ValidationError{Field: "details", Message: fmt.Sprintf("season %d is not valid", n)}
		}
		if i > 0 && out[i-1] == n {
			return nil, &catalog.ValidationError{Field: "details", Message: fmt.Sprintf("season %d is listed twice", n)}
		}
	}
	return out, nil
}

func decodeDetails(raw json.RawMessage) Details {
	var d Details
	_ = json.Unmarshal(raw, &d)
	return d
}

func decodeCopy(raw json.RawMessage) CopyDetails {
	var d CopyDetails
	_ = json.Unmarshal(raw, &d)
	return d
}

func decodeWant(raw json.RawMessage) WantDetails {
	var d WantDetails
	_ = json.Unmarshal(raw, &d)
	return d
}
