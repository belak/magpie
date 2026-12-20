// Package disc holds what movie, music, and other kinds share: a copy is
// ripped or not, and wants carry no extra data.
package disc

import (
	"encoding/json"
	"strings"

	"github.com/belak/magpie/internal/catalog"
)

var (
	VideoFormats = []string{"Blu-ray", "4K", "DVD", "VHS", "Digital", "Other"}
	AudioFormats = []string{"CD", "Vinyl", "Cassette", "Digital", "Other"}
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

// Summary describes copies and wishlist entries, like "DVD · ripped ·
// wishlist: Blu-ray".
func Summary(copies []catalog.Copy, wants []catalog.Want) string {
	var parts []string

	if len(copies) > 0 {
		formats := make([]string, 0, len(copies))
		ripped := false
		for _, c := range copies {
			format := c.Format
			if format == "" {
				format = "owned"
			}
			formats = append(formats, format)

			var d CopyDetails
			if json.Unmarshal(c.Details, &d) == nil && d.Ripped {
				ripped = true
			}
		}
		parts = append(parts, strings.Join(formats, ", "))
		if ripped {
			parts = append(parts, "ripped")
		}
	}

	for _, w := range wants {
		if w.Note == "" {
			parts = append(parts, "wishlist")
		} else {
			parts = append(parts, "wishlist: "+w.Note)
		}
	}

	return strings.Join(parts, " · ")
}

// Copies implements the copy, want, and summary parts of catalog.Kind for
// disc kinds. Embed it in a kind.
type Copies struct{}

func (Copies) ValidateCopy(raw json.RawMessage) (json.RawMessage, error) {
	return ValidateCopy(raw)
}

func (Copies) ValidateWant(raw json.RawMessage) (json.RawMessage, error) {
	return ValidateEmpty(raw)
}

func (Copies) Summary(_ catalog.Item, copies []catalog.Copy, wants []catalog.Want) string {
	return Summary(copies, wants)
}

// Groups puts everything in one unlabeled group.
func (Copies) Seasonal() bool { return false }

func (Copies) Groups(_ catalog.Item, copies []catalog.Copy, wants []catalog.Want) []catalog.Group {
	return []catalog.Group{{Copies: copies, Wants: wants}}
}

func (Copies) Ripped(raw json.RawMessage) (bool, bool) {
	var d CopyDetails
	_ = json.Unmarshal(raw, &d)
	return d.Ripped, true
}
