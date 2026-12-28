# Magpie Bulk Add

## Why

Entering a collection by hand meant two pages per thing: add the item,
then add each copy on its page. This note brings copies back onto the add
page and lets the add page loop, replacing "Add page is item only" in
`2026-12-10-add-flow-design.md`.

## The change

The table is replaced by `2026-12-28-add-page-wishlist-design.md`: the add
page now shares the item page's tables and forms.

- **Your copies on the add page.** Below the item fields, a "Your copies"
  table that works like the item page's. It starts empty: "Not owned yet."
  with an Add in the header, or for TV a gap row per season with its own
  Add. Copies are editable in place, with Remove where the item page has
  Edit. A TV season that has a copy loses its Add, as on the item page, so
  a second copy of one season is added on the item page. Copies go to the
  viewer's household; other owners and copy notes are set on the item
  page.
- **A new copy starts like the last one**, in its format and ripped flag,
  or like the last add's when adding another.
- **The table reloads with htmx** to add or remove a copy, and when the
  item's details change, such as a TV show's number of seasons. Without
  JavaScript it stays empty, a note says to add copies on the item page,
  and the item is saved alone.
- **Save and add another.** The buttons are "Save" and "Save and add
  another". The second returns to the add page for the same kind, with an
  "Added <title>" note linking to what was saved.

## Calls made in this note

- Copies are named `copy.<n>.<field>`, numbered in the order they were
  added, with a hidden `shown` field marking each one. A TV copy's season
  is a hidden field set from the gap row it was added from. Each copy goes
  through the kind's `ParseCopy`.
- `catalog.Kind` gains `Seasonal()`, so the table knows to show a season
  column, and no header Add, before a TV show has a season count.
