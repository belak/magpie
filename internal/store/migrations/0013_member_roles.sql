-- Viewers can see a collection without changing it. Everyone who was already
-- a member stays able to.
ALTER TABLE collection_members ADD COLUMN role TEXT NOT NULL DEFAULT 'editor'
  CHECK (role IN ('editor', 'viewer'));
