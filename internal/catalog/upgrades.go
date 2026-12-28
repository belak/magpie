package catalog

import (
	"context"
	"fmt"

	"github.com/belak/magpie/internal/store/db"
)

// Upgrade is an item, or one season of a show, to find a better copy of.
type Upgrade struct {
	ItemID int64
	Season int // 0 when not seasonal
}

// DismissedUpgrades is the upgrades a household doesn't want suggested.
func (s *Service) DismissedUpgrades(ctx context.Context, householdID int64) (map[Upgrade]bool, error) {
	rows, err := db.New(s.db).ListDismissedUpgrades(ctx, householdID)
	if err != nil {
		return nil, fmt.Errorf("list dismissed upgrades: %w", err)
	}
	out := make(map[Upgrade]bool, len(rows))
	for _, r := range rows {
		out[Upgrade{ItemID: r.ItemID, Season: int(r.Season)}] = true
	}
	return out, nil
}

// DismissUpgrade stops suggesting an upgrade to a household.
func (s *Service) DismissUpgrade(ctx context.Context, householdID, itemID int64, season int) error {
	if err := db.New(s.db).DismissUpgrade(ctx, db.DismissUpgradeParams{
		HouseholdID: householdID, ItemID: itemID, Season: int64(season),
	}); err != nil {
		return fmt.Errorf("dismiss upgrade: %w", err)
	}
	return nil
}

// RestoreUpgrade reverses DismissUpgrade.
func (s *Service) RestoreUpgrade(ctx context.Context, householdID, itemID int64, season int) error {
	if err := db.New(s.db).RestoreUpgrade(ctx, db.RestoreUpgradeParams{
		HouseholdID: householdID, ItemID: itemID, Season: int64(season),
	}); err != nil {
		return fmt.Errorf("restore upgrade: %w", err)
	}
	return nil
}
