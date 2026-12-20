// Package tv is the TV kind. Items list the seasons that exist, and each
// copy and wishlist entry is one season.
package tv

import (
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

func (*Kind) Name() string      { return "tv" }
func (*Kind) Seasonal() bool    { return true }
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

// Summary groups owned seasons by format, then lists unripped and
// wishlisted seasons: "Blu-ray S1-3, S5-6 · DVD S4 · not ripped: S6 ·
// wishlist: S4".
func (*Kind) Summary(_ catalog.Item, copies []catalog.Copy, wants []catalog.Want) string {
	var (
		parts    []string
		formats  []string
		byFormat = map[string][]int{}
		ripped   = map[int]bool{}
		owned    = map[int]bool{}
	)
	for _, c := range copies {
		format := c.Format
		if format == "" {
			format = "owned"
		}
		if _, ok := byFormat[format]; !ok {
			formats = append(formats, format)
		}
		d := decodeCopy(c.Details)
		byFormat[format] = append(byFormat[format], d.Season)
		owned[d.Season] = true
		ripped[d.Season] = ripped[d.Season] || d.Ripped
	}
	for _, f := range formats {
		parts = append(parts, f+" "+Ranges(byFormat[f]))
	}

	var unripped []int
	for n := range owned {
		if !ripped[n] {
			unripped = append(unripped, n)
		}
	}
	if len(unripped) > 0 {
		parts = append(parts, "not ripped: "+Ranges(unripped))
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
			parts = append(parts, "wishlist")
		} else {
			parts = append(parts, "wishlist: "+Ranges(wished))
		}
	}

	return strings.Join(parts, " · ")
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
