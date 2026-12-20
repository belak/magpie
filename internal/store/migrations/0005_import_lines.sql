-- Lines pasted on the import page, matched against a provider in the
-- background and confirmed by a person. Only needed for the initial
-- import; drop it once that's done. due_at is Unix seconds. The proposed
-- match is match_provider and match_id, with the values it fills in
-- (title, year, artist) URL-encoded in match_values.
CREATE TABLE import_lines (
  id INTEGER PRIMARY KEY,
  household_id INTEGER NOT NULL REFERENCES households (id),
  kind TEXT NOT NULL,
  year INTEGER,
  artist TEXT NOT NULL DEFAULT '',
  title TEXT NOT NULL,
  dedup_key TEXT NOT NULL,
  format TEXT NOT NULL DEFAULT '',
  ripped BOOLEAN NOT NULL DEFAULT FALSE,
  state TEXT NOT NULL DEFAULT 'pending',
  reason TEXT NOT NULL DEFAULT '',
  match_provider TEXT NOT NULL DEFAULT '',
  match_id TEXT NOT NULL DEFAULT '',
  match_values TEXT NOT NULL DEFAULT '',
  attempts INTEGER NOT NULL DEFAULT 0,
  due_at INTEGER NOT NULL DEFAULT 0,
  item_id INTEGER REFERENCES items (id) ON DELETE SET NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE (household_id, kind, dedup_key)
);
CREATE INDEX import_lines_due ON import_lines (kind, state, due_at);
