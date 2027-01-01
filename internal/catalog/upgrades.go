package catalog

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/belak/magpie/internal/store/db"
)

// Upgrade is an item, or one season of a show, to find a better copy of.
type Upgrade struct {
	ItemID int64
	Season int // 0 when not seasonal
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
