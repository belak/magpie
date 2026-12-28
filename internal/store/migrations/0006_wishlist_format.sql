-- Store an optional wishlist format separately from the existing note.
ALTER TABLE wants ADD COLUMN format TEXT NOT NULL DEFAULT '';
