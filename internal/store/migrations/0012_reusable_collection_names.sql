-- Lets collections share a name, now that people only see their own. SQLite
-- can't drop a UNIQUE constraint, so this rebuilds the table. Dropping it
-- deletes every membership, so those are put back after. Items refer to it
-- too, so foreign keys are checked at the end, once its rows are back. IDs
-- still aren't used again after a deletion.
PRAGMA defer_foreign_keys = ON;

CREATE TABLE collections_old AS SELECT id, name, kind, created_at FROM collections;
CREATE TABLE members_old AS SELECT collection_id, user_id FROM collection_members;
CREATE TABLE sequence_old AS SELECT seq FROM sqlite_sequence WHERE name = 'collections';

DROP TABLE collections;
CREATE TABLE collections (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL COLLATE NOCASE,
  kind TEXT NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE (id, kind)
);
INSERT INTO collections (id, name, kind, created_at)
SELECT id, name, kind, created_at FROM collections_old;
INSERT INTO collection_members (collection_id, user_id)
SELECT collection_id, user_id FROM members_old;
DELETE FROM sqlite_sequence WHERE name = 'collections';
INSERT INTO sqlite_sequence (name, seq) SELECT 'collections', seq FROM sequence_old;

DROP TABLE collections_old;
DROP TABLE members_old;
DROP TABLE sequence_old;
