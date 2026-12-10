// Package movie is the movie kind. Movies carry no extra details in v1.
package movie

import (
	"encoding/json"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/disc"
)

type Kind struct {
	disc.Copies
}

var _ catalog.Kind = (*Kind)(nil)

func New() *Kind { return &Kind{} }

func (*Kind) Name() string      { return "movie" }
func (*Kind) Label() string     { return "Movie" }
func (*Kind) Formats() []string { return disc.VideoFormats }

func (*Kind) ValidateDetails(raw json.RawMessage) (json.RawMessage, error) {
	return disc.ValidateEmpty(raw)
}

func (*Kind) SearchText(json.RawMessage) []string { return nil }
