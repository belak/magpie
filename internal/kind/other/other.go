// Package other is the catch-all kind for anything that isn't a movie,
// show, or album. Its copies and wishes have only a note.
package other

import (
	"encoding/json"
	"net/url"
	"strconv"

	"github.com/a-h/templ"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/disc"
	"github.com/belak/magpie/internal/ui"
)

// Kind replaces the parts of disc.Copies about formats and ripping.
type Kind struct {
	disc.Copies
	disc.NoDetails
}

var _ catalog.Kind = (*Kind)(nil)

func New() *Kind { return &Kind{} }

func (*Kind) Name() string      { return "other" }
func (*Kind) Label() string     { return "Other" }
func (*Kind) Formats() []string { return nil }

func (*Kind) ValidateCopy(raw json.RawMessage) (json.RawMessage, error) {
	return disc.ValidateEmpty(raw)
}

// CopyDetails are empty: a copy has no season and isn't ripped.
func (*Kind) CopyDetails(int, bool) (json.RawMessage, error) {
	return json.RawMessage(`{}`), nil
}

// Summary counts the copies, then the wishes.
func (*Kind) Summary(_ catalog.Item, copies []catalog.Copy, wants []catalog.Want) []catalog.SummaryPart {
	var parts []catalog.SummaryPart
	for _, n := range []int{len(copies), len(wants)} {
		switch {
		case n == 1:
			parts = append(parts, catalog.SummaryPart{Text: "1 copy"})
		case n > 1:
			parts = append(parts, catalog.SummaryPart{Text: strconv.Itoa(n) + " copies"})
		}
	}
	return parts
}

func (*Kind) Ripped(json.RawMessage) (ripped, applies bool) { return false, false }

func (*Kind) SetRipped(raw json.RawMessage, _ bool) (json.RawMessage, error) { return raw, nil }

func (*Kind) CopyFields(_ catalog.Item, _ json.RawMessage, _ url.Values, errMsg string) templ.Component {
	return ui.FieldError(errMsg)
}

func (k *Kind) ParseCopy(catalog.Item, url.Values) (json.RawMessage, error) {
	return k.CopyDetails(0, false)
}
