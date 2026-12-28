-- Copies and wishes of the "other" kind have only a note. Keep their old
-- formats there.
UPDATE copies SET
  notes = CASE
    WHEN coalesce(format, '') IN ('', 'Other') THEN notes
    WHEN notes = '' THEN format
    ELSE format || ', ' || notes
  END,
  format = NULL,
  details = '{}'
WHERE item_id IN (SELECT id FROM items WHERE kind = 'other');

UPDATE wants SET
  note = CASE
    WHEN format IN ('', 'Other') THEN note
    WHEN note = '' THEN format
    ELSE format || ', ' || note
  END,
  format = ''
WHERE item_id IN (SELECT id FROM items WHERE kind = 'other');
