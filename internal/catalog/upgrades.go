package catalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/belak/magpie/internal/store/db"
)

// Upgrade is an item, or one season of a show, to find a better copy of.
type Upgrade struct {
	ItemID int64
	Season int // 0 when not seasonal
}

// UpgradeSuggestion is an item, or one season, with copies only in formats
// worth upgrading.
type UpgradeSuggestion struct {
	Item      Item
	Season    int      // 0 when not seasonal
	Owned     []string // formats
	Suggested string   // the format to look for
	Wanted    bool
	Dismissed bool
}

// Open reports whether the upgrade is neither wanted nor dismissed.
func (u UpgradeSuggestion) Open() bool { return !u.Wanted && !u.Dismissed }

// ErrNotSuggested is returned for an upgrade that there's no reason to
// suggest, or not any more.
var ErrNotSuggested = errors.New("upgrade is no longer suggested")

// Upgrades lists upgrades for the user's copies. It includes the wanted and
// dismissed ones.
func (s *Service) Upgrades(ctx context.Context) ([]UpgradeSuggestion, error) {
	dismissed, err := s.DismissedUpgrades(ctx)
	if err != nil {
		return nil, err
	}
	var out []UpgradeSuggestion
	err = s.eachMine(ctx, 0, ShowUpgrade, func(view ItemView, kind Kind) {
		out = append(out, suggestUpgrades(view, kind, dismissed)...)
	})
	return out, err
}

// UpgradeSuggestion returns one upgrade as Upgrades would, or
// ErrNotSuggested.
func (s *Service) UpgradeSuggestion(ctx context.Context, u Upgrade) (UpgradeSuggestion, error) {
	view, err := s.GetItem(ctx, u.ItemID)
	if err != nil {
		return UpgradeSuggestion{}, err
	}
	kind, err := s.kind(view.Item.Kind)
	if err != nil {
		return UpgradeSuggestion{}, err
	}
	dismissed, err := s.DismissedUpgrades(ctx)
	if err != nil {
		return UpgradeSuggestion{}, err
	}
	for _, suggestion := range suggestUpgrades(view, kind, dismissed) {
		if suggestion.Season == u.Season {
			return suggestion, nil
		}
	}
	return UpgradeSuggestion{}, ErrNotSuggested
}

// WishForUpgrade puts an upgrade on the wishlist. It returns ErrNotSuggested
// if it's wanted or dismissed already.
func (s *Service) WishForUpgrade(ctx context.Context, u Upgrade, format, note string) (Want, error) {
	var want Want
	err := s.tx(ctx, func(tx *sql.Tx, q *db.Queries) error {
		item, err := s.editableItem(ctx, q, u.ItemID)
		if err != nil {
			return err
		}
		suggestion, err := s.WithTx(tx).UpgradeSuggestion(ctx, u)
		if err != nil {
			return err
		}
		if !suggestion.Open() {
			return ErrNotSuggested
		}
		kind, err := s.kind(item.Kind)
		if err != nil {
			return err
		}
		details, err := kind.WantDetails(u.Season)
		if err != nil {
			return err
		}
		want, _, err = s.addWant(ctx, q, kind, item.ID, WantInput{Format: format, Note: note, Details: details})
		return err
	})
	if err != nil {
		return Want{}, err
	}
	return want, nil
}

// suggestUpgrades finds what view has only in formats worth upgrading.
func suggestUpgrades(view ItemView, kind Kind, dismissed map[Upgrade]bool) []UpgradeSuggestion {
	formats := kind.Formats()
	index := slices.IndexFunc(formats, func(f string) bool { return betterFormat(kind, f) })
	if index < 0 {
		return nil
	}
	groups := kind.Groups(view.Item, view.Copies, view.Wants)
	all := WishesForAll(groups)
	var out []UpgradeSuggestion
	for _, g := range groups {
		if slices.ContainsFunc(g.Copies, func(c Copy) bool { return betterFormat(kind, c.Format) }) {
			continue
		}
		var owned []string
		for _, c := range g.Copies {
			if kind.WorthUpgrading(c.Format) && !slices.Contains(owned, c.Format) {
				owned = append(owned, c.Format)
			}
		}
		if len(owned) > 0 {
			out = append(out, UpgradeSuggestion{
				Item: view.Item, Season: g.Season, Owned: owned, Suggested: formats[index],
				Wanted:    all || len(g.Wants) > 0,
				Dismissed: dismissed[Upgrade{ItemID: view.Item.ID, Season: g.Season}],
			})
		}
	}
	return out
}

// betterFormat reports whether a copy in format leaves nothing to upgrade.
func betterFormat(kind Kind, format string) bool {
	switch format {
	case "", "Other", "Digital":
		return false
	}
	return !kind.WorthUpgrading(format)
}

// DismissedUpgrades is the upgrades that shouldn't be suggested.
func (s *Service) DismissedUpgrades(ctx context.Context) (map[Upgrade]bool, error) {
	q := db.New(s.db)
	visible, err := s.visibleByID(ctx, q)
	if err != nil {
		return nil, err
	}
	rows, err := q.ListDismissedUpgrades(ctx)
	if err != nil {
		return nil, fmt.Errorf("list dismissed upgrades: %w", err)
	}
	out := make(map[Upgrade]bool, len(rows))
	for _, r := range rows {
		if _, ok := visible[r.CollectionID]; ok {
			out[Upgrade{ItemID: r.ItemID, Season: int(r.Season)}] = true
		}
	}
	return out, nil
}

// DismissUpgrade stops suggesting an upgrade.
func (s *Service) DismissUpgrade(ctx context.Context, itemID int64, season int) error {
	return s.tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if _, err := s.editableItem(ctx, q, itemID); err != nil {
			return err
		}
		if err := q.DismissUpgrade(ctx, db.DismissUpgradeParams{ItemID: itemID, Season: int64(season)}); err != nil {
			return fmt.Errorf("dismiss upgrade: %w", err)
		}
		return nil
	})
}

// RestoreUpgrade reverses DismissUpgrade.
func (s *Service) RestoreUpgrade(ctx context.Context, itemID int64, season int) error {
	return s.tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if _, err := s.editableItem(ctx, q, itemID); err != nil {
			return err
		}
		if err := q.RestoreUpgrade(ctx, db.RestoreUpgradeParams{ItemID: itemID, Season: int64(season)}); err != nil {
			return fmt.Errorf("restore upgrade: %w", err)
		}
		return nil
	})
}
