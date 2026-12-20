// Package movie is the movie kind. Movies carry no extra details in v1.
package movie

import (
	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/disc"
)

type Kind struct {
	disc.Copies
	disc.NoDetails
}

var _ catalog.Kind = (*Kind)(nil)

func New() *Kind { return &Kind{Copies: disc.Copies{Upgrades: disc.VideoUpgrades}} }

func (*Kind) Name() string      { return "movie" }
func (*Kind) Label() string     { return "Movie" }
func (*Kind) Formats() []string { return disc.VideoFormats }
