-- The search index gains spelling variants and an exact-title column. It's
-- built in Go, so this leaves it empty and the server refills it at startup.
DROP TABLE items_fts;

-- rowid is items.id; maintained from Go in the same transaction as items.
CREATE VIRTUAL TABLE items_fts USING fts5 (
  text,
  exact,
  tokenize = 'unicode61 remove_diacritics 2'
);
