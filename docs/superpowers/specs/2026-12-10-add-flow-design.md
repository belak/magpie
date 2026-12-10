# Magpie Add Flow

Or: Don't Panic, Decide Later

## Why

The add form asks "collection or wishlist?" before you've identified what
you're adding. With provider lookup coming, the natural order is the
reverse: find the thing, then say whether you have it or want it. This
note changes the add flow to match, replacing the destination forms from
`2026-12-10-design-pass-design.md`.

It also moves the item's delete link, which was too prominent on the item
page, and stops wishlist forms from taking season ranges.

## The change

- **Add page is item only.** `/items/new` shows the kind links, the item
  panel (and the lookup panel once that lands), and one button: "Add
  item". It saves the item with no copies or wishlist entries and goes to
  the item page. The `to` parameter, the destination switch line, the
  "Your copy" and "Looking for" panels on this page, and the
  `want_*`/copy fields it accepted are removed.
- **Search with nothing found** offers one button, "Add “<search text>”",
  opening the add page with the title filled in.
- **Adding on the item page is inline.** With JavaScript on, the Copies
  header "Add", a gap row's "Add", and the Wishlist header "Add" each insert
  a new row into their table holding the same fields as the inline copy
  editor (or the wish fields), with Save and Cancel. A gap row's Add
  replaces that gap row and pre-fills its season; the header Adds append a
  row at the end. Saving swaps the whole panel, as inline copy edits do
  now; errors stay in the row. Cancel puts the panel back. Without
  JavaScript, the same links open the existing add-copy and add-wish pages.
- **Wishlist seasons are single.** TV wish forms take one season or blank
  (the whole show). Ranges are rejected with "one season per entry".
  `ParseWants` keeps its signature but returns at most one entry.
- **Delete moves to the edit page.** The item page loses its "Delete
  <title>" link. The edit-item page ends with a small red "Delete this
  item" link under its buttons, leading to the existing delete page.

## Approaches considered

One add page with repeatable copy and wishlist rows was considered. It
needs every kind's fields to take per-row name prefixes so several rows can
share one form, and it brings back a "which section am I filling in"
choice. Adding the item first and then adding rows inline on the item page
reuses the inline editing that already exists and needs no prefixes. Kaleb
picked the second.

## Effect on provider lookup

`2026-12-10-provider-lookup-design.md` puts the lookup panel on the add
form "for both destinations". With this change there is one add page, so
the panel appears once. The duplicate notice links to the existing item
page ("Already in the catalog. Go to it") instead of an add-copy page.

## Testing

Web tests: the add page has no destination fields and redirects to the
item page; nothing-found search offers one button carrying the title;
inline add returns a row form (HTMX) and saving returns the panel; gap-row
Add pre-fills the season; a wish range is rejected; the item page has no
delete link and the edit page does. Existing tests that post `to`,
`want_*`, or copy fields to `/items` are rewritten against the new flow.

## Calls made in this note

- The add button says "Add item".
- Header Adds append at the bottom of the table; gap Adds replace the gap.
- The edit page's delete is a link, not a button, to keep it quiet.
