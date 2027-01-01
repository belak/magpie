-- Collections replace households. Each holds one kind of item, and copies and
-- wishes belong to their item. Stops if more than one household has anything,
-- since that would mean splitting shared titles. AUTOINCREMENT keeps a deleted
-- row's ID from being used again, since Undo and open pages refer to rows by ID.
CREATE TABLE migration_check (
  ok INTEGER NOT NULL CONSTRAINT more_than_one_household_has_items CHECK (ok)
);
INSERT INTO migration_check
SELECT count(DISTINCT household_id) <= 1 FROM (
  SELECT household_id FROM copies UNION ALL
  SELECT household_id FROM wants UNION ALL
  SELECT household_id FROM dismissed_upgrades);
DROP TABLE migration_check;

CREATE TABLE collections (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL COLLATE NOCASE UNIQUE,
  kind TEXT NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE (id, kind)
);
INSERT INTO collections (name, kind)
SELECT CASE kind WHEN 'movie' THEN 'Movies' WHEN 'tv' THEN 'TV'
  WHEN 'music' THEN 'Music' WHEN 'other' THEN 'Other' ELSE kind END, kind
FROM (SELECT DISTINCT kind FROM items) ORDER BY kind;

CREATE TABLE users_new (
  id INTEGER PRIMARY KEY,
  subject TEXT NOT NULL UNIQUE,
  email TEXT NOT NULL DEFAULT '',
  name TEXT NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
INSERT INTO users_new SELECT id, subject, email, name, created_at FROM users;
CREATE TABLE collection_members (
  collection_id INTEGER NOT NULL REFERENCES collections (id) ON DELETE CASCADE,
  user_id INTEGER NOT NULL REFERENCES users_new (id) ON DELETE CASCADE,
  PRIMARY KEY (collection_id, user_id)
);
INSERT INTO collection_members
SELECT c.id, u.id FROM collections c, users u
WHERE u.household_id IN (SELECT household_id FROM copies UNION SELECT household_id FROM wants);

CREATE TABLE items_new (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  collection_id INTEGER NOT NULL,
  kind TEXT NOT NULL,
  title TEXT NOT NULL,
  sort_title TEXT NOT NULL,
  year INTEGER,
  notes TEXT NOT NULL DEFAULT '',
  details TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(details)),
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE (id, collection_id),
  FOREIGN KEY (collection_id, kind) REFERENCES collections (id, kind)
);
INSERT INTO items_new
SELECT i.id, c.id, i.kind, i.title, i.sort_title, i.year, i.notes, i.details, i.created_at, i.updated_at
FROM items i JOIN collections c ON c.kind = i.kind;
CREATE TABLE copies_new (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  item_id INTEGER NOT NULL REFERENCES items_new (id) ON DELETE CASCADE,
  format TEXT,
  notes TEXT NOT NULL DEFAULT '',
  details TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(details)),
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
INSERT INTO copies_new SELECT id, item_id, format, notes, details, created_at, updated_at FROM copies;
CREATE TABLE wants_new (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  item_id INTEGER NOT NULL REFERENCES items_new (id) ON DELETE CASCADE,
  format TEXT NOT NULL DEFAULT '',
  note TEXT NOT NULL DEFAULT '',
  details TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(details)),
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
INSERT INTO wants_new SELECT id, item_id, format, note, details, created_at FROM wants;
CREATE TABLE item_external_ids_new (
  item_id INTEGER NOT NULL,
  collection_id INTEGER NOT NULL,
  provider TEXT NOT NULL,
  external_id TEXT NOT NULL,
  PRIMARY KEY (collection_id, provider, external_id),
  FOREIGN KEY (item_id, collection_id) REFERENCES items_new (id, collection_id)
    ON DELETE CASCADE ON UPDATE CASCADE
);
INSERT INTO item_external_ids_new
SELECT e.item_id, i.collection_id, e.provider, e.external_id
FROM item_external_ids e JOIN items_new i ON i.id = e.item_id;
CREATE TABLE dismissed_upgrades_new (
  item_id INTEGER NOT NULL REFERENCES items_new (id) ON DELETE CASCADE,
  season INTEGER NOT NULL,
  PRIMARY KEY (item_id, season)
);
INSERT INTO dismissed_upgrades_new SELECT item_id, season FROM dismissed_upgrades;

-- Dropping a table deletes the rows that refer to it, so items goes after
-- everything that does.
DROP TABLE dismissed_upgrades;
DROP TABLE item_external_ids;
DROP TABLE wants;
DROP TABLE copies;
DROP TABLE items;
DROP TABLE users;
DROP TABLE households;
ALTER TABLE users_new RENAME TO users;
ALTER TABLE items_new RENAME TO items;
ALTER TABLE copies_new RENAME TO copies;
ALTER TABLE wants_new RENAME TO wants;
ALTER TABLE item_external_ids_new RENAME TO item_external_ids;
ALTER TABLE dismissed_upgrades_new RENAME TO dismissed_upgrades;

CREATE INDEX items_kind_sort_title ON items (kind, sort_title COLLATE NOCASE);
CREATE INDEX items_collection ON items (collection_id);
CREATE INDEX copies_item ON copies (item_id);
CREATE INDEX wants_item ON wants (item_id);
CREATE INDEX item_external_ids_item ON item_external_ids (item_id);
CREATE INDEX collection_members_user ON collection_members (user_id);
