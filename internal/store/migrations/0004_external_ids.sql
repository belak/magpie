-- Which provider match an item came from (TMDB, MusicBrainz), used to spot
-- duplicates. An ID can belong to at most one item.
CREATE TABLE item_external_ids (
  item_id INTEGER NOT NULL REFERENCES items (id) ON DELETE CASCADE,
  provider TEXT NOT NULL,
  external_id TEXT NOT NULL,
  PRIMARY KEY (provider, external_id)
);
CREATE INDEX item_external_ids_item ON item_external_ids (item_id);
