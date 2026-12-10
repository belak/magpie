// Package other is the catch-all kind for anything that isn't a movie,
// show, or album.
package other

import (
	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/disc"
)

var formats = []string{"Blu-ray", "4K", "DVD", "VHS", "Digital", "CD", "Vinyl", "Cassette", "Other"}

type Kind struct {
	disc.Copies
	disc.NoDetails
}

var _ catalog.Kind = (*Kind)(nil)

func New() *Kind { return &Kind{} }

func (*Kind) Name() string      { return "other" }
func (*Kind) Label() string     { return "Other" }
func (*Kind) Formats() []string { return formats }
