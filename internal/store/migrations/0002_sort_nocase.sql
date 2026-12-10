DROP INDEX items_kind_sort_title;
CREATE INDEX items_kind_sort_title ON items (kind, sort_title COLLATE NOCASE);
