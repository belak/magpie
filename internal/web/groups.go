package web

import (
	"slices"

	"github.com/belak/magpie/internal/catalog"
)

// wishesForAll reports whether a wishlist entry covers the whole item,
// and so every season.
func wishesForAll(groups []catalog.Group) bool {
	return slices.ContainsFunc(groups, func(g catalog.Group) bool {
		return g.Season == 0 && len(g.Wants) > 0
	})
}
