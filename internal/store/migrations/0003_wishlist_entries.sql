-- Wishlist entries become one per TV season and stop being unique per
-- item and household. SQLite can't drop a constraint, so rebuild the table.
CREATE TABLE wants_new (
  id INTEGER PRIMARY KEY,
  item_id INTEGER NOT NULL REFERENCES items (id) ON DELETE CASCADE,
  household_id INTEGER NOT NULL REFERENCES households (id),
  note TEXT NOT NULL DEFAULT '',
  details TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(details)),
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

INSERT INTO wants_new (item_id, household_id, note, details, created_at)
SELECT w.item_id, w.household_id, w.note, json_object('season', s.value), w.created_at
FROM wants w
JOIN items i ON i.id = w.item_id, json_each(w.details, '$.seasons') s
WHERE i.kind = 'tv'
ORDER BY w.id, s.value;

INSERT INTO wants_new (item_id, household_id, note, details, created_at)
SELECT w.item_id, w.household_id, w.note, '{}', w.created_at
FROM wants w
JOIN items i ON i.id = w.item_id
WHERE i.kind = 'tv' AND coalesce(json_array_length(w.details, '$.seasons'), 0) = 0
ORDER BY w.id;

INSERT INTO wants_new (item_id, household_id, note, details, created_at)
SELECT w.item_id, w.household_id, w.note, w.details, w.created_at
FROM wants w
JOIN items i ON i.id = w.item_id
WHERE i.kind != 'tv'
ORDER BY w.id;

DROP TABLE wants;
ALTER TABLE wants_new RENAME TO wants;
CREATE INDEX wants_item ON wants (item_id);
