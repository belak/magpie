-- Find upgrades suggestions a household doesn't want to see again. season is
-- 0 for items without seasons.
CREATE TABLE dismissed_upgrades (
  household_id INTEGER NOT NULL REFERENCES households (id),
  item_id INTEGER NOT NULL REFERENCES items (id) ON DELETE CASCADE,
  season INTEGER NOT NULL,
  PRIMARY KEY (household_id, item_id, season)
);
CREATE INDEX dismissed_upgrades_item ON dismissed_upgrades (item_id);
