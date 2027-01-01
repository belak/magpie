package catalog

import (
	"context"
	"slices"
)

// OwnedCopy is a copy with its item. Season is 0 when not seasonal.
type OwnedCopy struct {
	Item   Item
	Season int
	Copy   Copy
	Ripped bool
}

// MissingSeasons is a show with a copy of some seasons, and the others that
// have neither a copy nor a wish.
type MissingSeasons struct {
	Item    Item
	Seasons []int
}

// Duplicate is an item, or one season, with more than one copy.
type Duplicate struct {
	Item       Item
	Season     int // 0 when not seasonal
	Copies     []Copy
	SameFormat bool // at least two of Copies share a format
}

// eachMine calls fn with every item that has show in the collections the user
// can change, and its kind. An operator gets every collection's.
func (s *Service) eachMine(ctx context.Context, collectionID int64, show string, fn func(ItemView, Kind)) error {
	views, err := s.Search(ctx, SearchQuery{CollectionID: collectionID, Mine: true, Show: show})
	if err != nil {
		return err
	}
	for _, view := range views {
		if kind, ok := s.kinds.Get(view.Item.Kind); ok {
			fn(view, kind)
		}
	}
	return nil
}

// CopiesToRip lists the user's copies that aren't ripped, leaving out kinds
// that don't track it. keep is a copy to list even if it's ripped, or 0.
// collectionID 0 is all of the user's.
func (s *Service) CopiesToRip(ctx context.Context, collectionID, keep int64) ([]OwnedCopy, error) {
	var out []OwnedCopy
	err := s.eachMine(ctx, collectionID, ShowOwned, func(view ItemView, kind Kind) {
		if _, applies := kind.Ripped(nil); !applies {
			return
		}
		for _, c := range ownedCopies(view, kind) {
			if !c.Ripped || c.Copy.ID == keep {
				out = append(out, c)
			}
		}
	})
	return out, err
}

// OwnedCopy returns one copy as CopiesToRip would, ripped or not. It returns
// ErrNotFound if the kind doesn't track ripping.
func (s *Service) OwnedCopy(ctx context.Context, copyID int64) (OwnedCopy, error) {
	c, err := s.GetCopy(ctx, copyID)
	if err != nil {
		return OwnedCopy{}, err
	}
	view, err := s.GetItem(ctx, c.ItemID)
	if err != nil {
		return OwnedCopy{}, err
	}
	kind, err := s.kind(view.Item.Kind)
	if err != nil {
		return OwnedCopy{}, err
	}
	_, applies := kind.Ripped(nil)
	for _, o := range ownedCopies(view, kind) {
		if applies && o.Copy.ID == copyID {
			return o, nil
		}
	}
	return OwnedCopy{}, ErrNotFound
}

func ownedCopies(view ItemView, kind Kind) []OwnedCopy {
	var out []OwnedCopy
	for _, g := range kind.Groups(view.Item, view.Copies, view.Wants) {
		for _, c := range g.Copies {
			ripped, _ := kind.Ripped(c.Details)
			out = append(out, OwnedCopy{Item: view.Item, Season: g.Season, Copy: c, Ripped: ripped})
		}
	}
	return out
}

// MissingSeasons lists the shows the user has part of, unless there's a wish
// for the whole show.
func (s *Service) MissingSeasons(ctx context.Context) ([]MissingSeasons, error) {
	var out []MissingSeasons
	err := s.eachMine(ctx, 0, ShowOwned, func(view ItemView, kind Kind) {
		groups := kind.Groups(view.Item, view.Copies, view.Wants)
		if !kind.Seasonal() || WishesForAll(groups) {
			return
		}
		var seasons []int
		for _, g := range groups {
			if g.Season > 0 && len(g.Copies) == 0 && len(g.Wants) == 0 {
				seasons = append(seasons, g.Season)
			}
		}
		if len(seasons) > 0 {
			out = append(out, MissingSeasons{Item: view.Item, Seasons: seasons})
		}
	})
	return out, err
}

// Duplicates lists what the user has more than one copy of.
func (s *Service) Duplicates(ctx context.Context) ([]Duplicate, error) {
	var out []Duplicate
	err := s.eachMine(ctx, 0, ShowOwned, func(view ItemView, kind Kind) {
		for _, g := range kind.Groups(view.Item, view.Copies, view.Wants) {
			if len(g.Copies) < 2 {
				continue
			}
			formats := map[string]bool{}
			for _, c := range g.Copies {
				formats[c.Format] = true
			}
			out = append(out, Duplicate{
				Item: view.Item, Season: g.Season, Copies: g.Copies, SameFormat: len(formats) < len(g.Copies),
			})
		}
	})
	return out, err
}

// WishesForAll reports whether a wishlist entry covers the whole item, and so
// every season.
func WishesForAll(groups []Group) bool {
	return slices.ContainsFunc(groups, func(g Group) bool {
		return g.Season == 0 && len(g.Wants) > 0
	})
}
