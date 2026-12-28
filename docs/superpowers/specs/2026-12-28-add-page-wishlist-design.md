# Magpie Shared Copies and Wishlist

## Why

Adding something to the wishlist took two steps: save the item, then add
the entry on its page. The add page's copies table also worked differently
from the item page's: inputs in the cells instead of a form, and no notes.
On the item page, opening a form above a table pushed down the row you had
just tapped.

This replaces the editable table in `2026-12-20-bulk-add-design.md`.

## The change

- **Both pages use the same tables and forms** for copies and the wishlist.
  On the add page entries stay unsaved until the item is saved, in one
  transaction.
- **A form opens where you tapped.** Add or Edit on a row turns that row
  into the form. A header's Add opens it under the header. Nothing above
  it moves, even when another form was open higher up.
- **Fields follow the table's columns**: season, format, ripped, note.
- **Copy notes show in the table**, under the format, as wishlist notes do.
- **The tables stay separate.** Copies shows only what's owned, and the
  wishlist only what's been added to it, not every season.
- **An empty table is one line** with "Not owned yet." or "Nothing
  wishlisted yet." and Add. Copies keeps its table when a show lists
  seasons, since each has its own Add.
- **Buttons don't name the household**, here and in the tools.
- Wishlist entries are edited in place, like copies.

On the add page:

- A new entry starts with the last one's format, and ripped for copies.
  "Save and add another" carries those to the next add.
- An open form counts as added when you save the item or open another
  form. If it isn't valid it stays open with its error.
- Picking a lookup match keeps the entries. Changing kind clears them.
- Import lines have no wishlist, since they're things you own.
- Without JavaScript, copies and wishlist entries are added on the item
  page.

## Approaches considered

- **Inputs in the table cells on both pages** was used on the item page
  before and replaced. There's no room for labels or a note on a phone.
- **A form above each table on both pages** was simplest, but the page
  jumps when it opens.
- **A dialog** never moves the page, but covers the table, is awkward with
  a phone keyboard, and still needs a full page without JavaScript.
- **A form in place of the row** keeps the labels and the position. Kaleb
  picked this one.
- **Listing every season in the wishlist** would show each season twice,
  which the design pass set out to remove.
- **A Wishlist action and "On wishlist" in an unowned season's row** was
  built and removed. It made the copies table answer two questions.
- **One table for both** keeps a season's copies and wishes together, but
  a wanted format looks too much like an owned one.

## Calls made in this note

- The add page turns its unsaved entries into the item page's view data,
  so the templates are shared. They're carried in hidden fields named
  `copy.<n>.<field>` and `wish.<n>.<field>`.
- `POST /items/new/collection` takes one step: open, save, cancel, or
  remove.
- The tools keep their forms where they are.
