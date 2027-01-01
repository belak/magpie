// Package tv is the TV kind. Items list the seasons that exist, and each
// copy and wishlist entry is one season.
package tv

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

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

func (k *Kind) ValidateCopy(raw json.RawMessage) (json.RawMessage, error) {
	var d CopyDetails
	if err := catalog.DecodeStrict(raw, &d); err != nil {
		return nil, err
	}
	return k.CopyDetails(d.Season, d.Ripped)
}

func (*Kind) CopyDetails(season int, ripped bool) (json.RawMessage, error) {
	if season < 1 || season > maxSeason {
		return nil, &catalog.ValidationError{Field: "details", Message: "pick a season"}
	}
	return json.Marshal(CopyDetails{Season: season, Ripped: ripped})
}

func (k *Kind) ValidateWant(raw json.RawMessage) (json.RawMessage, error) {
	var d WantDetails
	if err := catalog.DecodeStrict(raw, &d); err != nil {
		return nil, err
	}
	return k.WantDetails(d.Season)
}

// WantDetails is a wish for one season, or the whole show for season 0.
func (*Kind) WantDetails(season int) (json.RawMessage, error) {
	if season < 0 || season > maxSeason {
		return nil, &catalog.ValidationError{Field: "details", Message: fmt.Sprintf("season %d is not valid", season)}
	}
	return json.Marshal(WantDetails{Season: season})
}

func (*Kind) SearchText(json.RawMessage) []string { return nil }

// Summary has a part per format owned, with its seasons and which of
// them aren't ripped ("DVD S1-3", "not ripped: S3"), then a part per format
// wanted: "Blu-ray S4", "Any format, all seasons". A season is ripped when
// any copy of it in that format is.
func (k *Kind) Summary(_ catalog.Item, copies []catalog.Copy, wants []catalog.Want) []catalog.SummaryPart {
	var (
		parts   []catalog.SummaryPart
		formats []string
		owned   = map[string]map[int]bool{} // format to season to ripped
	)
	for _, c := range copies {
		if owned[c.Format] == nil {
			formats = append(formats, c.Format)
			owned[c.Format] = map[int]bool{}
		}
		d := decodeCopy(c.Details)
		owned[c.Format][d.Season] = owned[c.Format][d.Season] || d.Ripped
	}
	for _, f := range formats {
		var seasons, unripped []int
		for season, ripped := range owned[f] {
			seasons = append(seasons, season)
			if !ripped {
				unripped = append(unripped, season)
			}
		}
		part := catalog.SummaryPart{
			Text: strings.TrimSpace(f + " " + catalog.SeasonRanges(seasons)), Format: true, Upgrade: k.WorthUpgrading(f),
		}
		switch len(unripped) {
		case 0:
		case len(seasons):
			part.NotRipped = "not ripped"
		default:
			part.NotRipped = "not ripped: " + catalog.SeasonRanges(unripped)
		}
		parts = append(parts, part)
	}

	var wanted []string
	seasons := map[string][]int{} // format to seasons, 0 for the whole show
	for _, w := range wants {
		if !slices.Contains(wanted, w.Format) {
			wanted = append(wanted, w.Format)
		}
		seasons[w.Format] = append(seasons[w.Format], decodeWant(w.Details).Season)
	}
	for _, f := range wanted {
		name := cmp.Or(f, "Any format")
		single := slices.DeleteFunc(slices.Clone(seasons[f]), func(n int) bool { return n == 0 })
		if len(single) > 0 {
			parts = append(parts, catalog.SummaryPart{Text: name + " " + catalog.SeasonRanges(single)})
		}
		if len(single) < len(seasons[f]) {
			parts = append(parts, catalog.SummaryPart{Text: name + ", all seasons"})
		}
	}
	return parts
}

// Fulfills needs the season to match too. A wish for the whole show is
// fulfilled once every listed season is owned in a format it asks for.
func (*Kind) Fulfills(item catalog.Item, want catalog.Want, added catalog.Copy, owned []catalog.Copy) bool {
	if !catalog.FormatFulfills(want, added) {
		return false
	}
	if n := decodeWant(want.Details).Season; n > 0 {
		return n == decodeCopy(added.Details).Season
	}
	seasons := decodeDetails(item.Details).Seasons
	for _, n := range seasons {
		if !slices.ContainsFunc(owned, func(c catalog.Copy) bool {
			return catalog.FormatFulfills(want, c) && decodeCopy(c.Details).Season == n
		}) {
			return false
		}
	}
	return len(seasons) > 0
}

// firstSeasons lists seasons 1 to count. It's never nil, so it's stored as
// a list even when empty.
func firstSeasons(count int) []int {
	seasons := make([]int, count)
	for i := range seasons {
		seasons[i] = i + 1
	}
	return seasons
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
