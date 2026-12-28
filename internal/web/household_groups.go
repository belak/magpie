package web

import (
	"slices"

	"github.com/belak/magpie/internal/catalog"
)

// householdHoldings picks out one household's copies and wishlist entries.
func householdHoldings(view catalog.ItemView, householdID int64) (copies []catalog.Copy, wants []catalog.Want) {
	for _, c := range view.Copies {
		if c.HouseholdID == householdID {
			copies = append(copies, c)
		}
	}
	for _, w := range view.Wants {
		if w.HouseholdID == householdID {
			wants = append(wants, w)
		}
	}
	return copies, wants
}

// householdGroups groups only one household's copies and wishlist entries.
func householdGroups(view catalog.ItemView, kind catalog.Kind, householdID int64) []catalog.Group {
	copies, wants := householdHoldings(view, householdID)
	return kind.Groups(view.Item, copies, wants)
}

// wishesForAll reports whether a wishlist entry covers the whole item,
// and so every season.
func wishesForAll(groups []catalog.Group) bool {
	return slices.ContainsFunc(groups, func(g catalog.Group) bool {
		return g.Season == 0 && len(g.Wants) > 0
	})
}
