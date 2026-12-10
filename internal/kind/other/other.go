// Package other is the catch-all kind for anything that isn't a movie,
// show, or album.
package other

import (
	"encoding/json"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/disc"
)

var formats = append(append([]string{}, disc.VideoFormats...), "CD", "Vinyl", "Cassette")

type Kind struct {
	disc.Copies
}

var _ catalog.Kind = (*Kind)(nil)

func New() *Kind { return &Kind{} }

func (*Kind) Name() string      { return "other" }
func (*Kind) Label() string     { return "Other" }
func (*Kind) Formats() []string { return formats }

func (*Kind) ValidateDetails(raw json.RawMessage) (json.RawMessage, error) {
	return disc.ValidateEmpty(raw)
}

func (*Kind) SearchText(json.RawMessage) []string { return nil }
