# Magpie Design Pass

Or: The Restaurant at the End of the Unstyled Form

## Why

Magpie v1 works but looks like what it is: semantic HTML with about 100
lines of element CSS and no visual decisions. Nothing separates one part of
a page from the next, and the forms and tables look like browser defaults
rather than something designed. This pass gives it an intentional look,
mostly for a phone in a thrift store, in both light and dark mode.

Working through mockups also turned up places where the pages themselves
were awkward, not just unstyled: the TV item page showed the same seasons
twice, "want" read badly, and the add form asked a confusing have/want
question. Those flow changes are part of this pass.

## Goals

- Every screen looks designed at phone width, in light and dark mode.
- CSS small enough to read in one sitting, with no per-element fixes for
  corners or edges.
- The rules are written down (`docs/style.md`) so later features match.
- The flow changes listed below.

## Non-goals

- A "voice" or whimsy in copy. Magpie is a utility.
- Webfonts, icons, illustrations, animations.
- A separate desktop layout.
- JavaScript beyond the htmx already in use.

## Anti-goals

- btools-scale CSS (3,500 lines across a component library).
- Rounded corners set on individual cells to fake a rounded container.
- Decoration that doesn't carry meaning: gradients, shadows, color for its
  own sake.

## Approaches considered

Hand-written CSS in the one embedded stylesheet was picked. It grows the
existing file in four layers (palette and semantic colors, element styles, a
handful of classes, page layout), needs no build step, and maps one to one
onto the rules in `docs/style.md`. The estimate is 250 to 350 lines.

A classless library such as Pico or Simple.css with Modus overrides would
start with less CSS, but those libraries bring their own spacing, radii, and
form styling. Overriding them is how the btools corner hacks happened.

Tailwind or another utility-class framework needs a build step and moves
styling into class attributes in every template, which gives up the plain
semantic markup Magpie has now.

## Visual design

`docs/style.md` is the source for how things look: panels and their two
variations, color meanings, type, tables, forms, and copy. This doc covers
which screens change and how they behave. The mockups from the brainstorm
are in `.superpowers/brainstorm/` (not committed); `everything-dark.html`
is the overall reference and `wishlist-s1-dark.html` (normal text variant)
has the final wishlist panel.

## Screens

### Search (home)

A search box, then the kind and owner selects side by side, then one panel
of results whose header shows the count ("6 items"). Each result is the
title as a link, a dim meta line (year, kind, and the artist for music), and
the household summary lines ("Yours: Blu-ray · ripped", "Dan: DVD").
Summaries say "wishlist" where they said "wanted" ("wishlist: S4").

When there is search text and nothing matches, the panel says "Nothing
matches." followed by two stacked full-width buttons: "Add to collection"
(primary) and "Add to wishlist". Each opens the matching add form with the
search text as the title. When only filters are set and nothing matches,
the panel just says "Nothing here."

### Item page

The title, then a dim line with kind, year, and an "Edit" link.

**Copies panel**, header "Copies · Add". A table with Format, Ripped, and
Owner columns and an Edit link per row. Ripped shows a green check.

For TV the table gets a leading season column and lists every season: the
union of the seasons the item says exist and the seasons any copy covers,
in order. A season with several copies gets a row per copy. A season with
no copies is a gap row: "—" across the value columns and a single "Add"
link that opens the add-copy form with that season filled in.

**Wishlist panel**, dashed, header "Wishlist · Add". A table with Looking
for (the entry's note, or "Any" when blank) and For (the household) columns
and an Edit link per row. TV adds a leading season column. When nothing is
wished for, the panel says "Nothing on the wishlist."

**Notes panel** when the item has notes. Then a red "Delete <title>" link
that opens the delete page.

Editing a copy inline replaces its row with a form inside the row: Owner and
Format side by side, Notes, the kind's fields, then Save and Cancel with
"Delete copy" on the right. Saving swaps the row back and refreshes the
table, as today.

### Add forms

Replaced by `2026-12-10-add-flow-design.md`: the add page is item only,
and copies and wishlist entries are added inline on the item page.

One form, two destinations, at `/items/new?to=collection` (the default)
and `?to=wishlist`. It also accepts `kind` and `title`, so search and the
header link can pre-fill it.

- The heading names the destination: "Add to collection" or "Add to
  wishlist". Under it, a dim line links to the other destination ("Don't
  have it? Add to the wishlist instead"), keeping the title and kind.
- A row of kind links (Movie, TV, Music, Other) styled as one segmented
  control. They are plain links that reload the form for that kind,
  keeping the title. Movie is the default.
- An item panel named for the kind: Title; Year and Sort title on one row;
  Notes; the kind's own fields.
- For the collection: a "Your copy" panel with Format, Ripped, and the
  kind's copy fields (Season for TV). The copy belongs to the viewer's
  household.
- For the wishlist: a dashed "Looking for" panel with a Note and, for TV,
  Seasons ("1-3, 5", blank for the whole show).
- Stacked buttons: "Add to collection" or "Add to wishlist", then Cancel.

Adding to an item that already exists uses the same panels without the
item panel: "Add a copy of Downton Abbey" (with an Owner select, defaulting
to the viewer's household) and "Add Downton Abbey to the wishlist". The
Copies and Wishlist panel headers and gap rows link to these.

### Edit item

The item panel alone, headed "Edit <title>", ending with "Save changes" and
Cancel.

### Household

"Which household are you in?", then a "Join" panel listing households as
links and an "Or start one" panel with a name field and "Create household".

### Delete

"Delete Rocky IV?", then a danger panel headed "This deletes" listing the
item (kind and year), its copies (format and owner), and any wishlist
entries. Stacked buttons below: "Delete Rocky IV" in red, then Cancel.
Deleting a copy uses the same page listing just that copy.

## Model change: one wishlist entry per TV season

The wishlist table shows "Looking for" per season (season 4 on Blu-ray,
season 5 in any format), so each TV wishlist entry becomes one season, the
same way each TV copy is one season. Wishlist entries also stop being
limited to one per item per household; a household can wish for several
seasons, each with its own note.

- A migration drops the unique `(item_id, household_id)` constraint on
  `wants`.
- TV want details become `{"season": 4}`, or `{}` for the whole show
  (shown as "All" in the season column). Existing multi-season wants are
  split into one row per season by the migration.
- Adding several seasons at once from the TV wishlist form ("1-3, 5")
  creates one entry per season with the same note.
- The service gains update and delete by want ID; `SetWant` and delete by
  household go away.

The code keeps calling them `wants`; only what people see says
"wishlist".

## CSS structure

`internal/web/static/style.css`, in this order:

1. Palette (`--modus-*`, Operandi then a Vivendi media block) and semantic
   colors (`--color-*`).
2. Element styles: body, headings, links, inputs, selects (custom arrow at
   the right edge via `appearance: none` and a background image), checkboxes,
   buttons, tables, labels, focus.
3. Classes: `.panel`, `.panel.dashed`, `.panel.danger`, `.button-stack`,
   `.segmented`, `.meta`, `.field-error`, `.table-scroll`. Button variants
   use attributes or a class (`.primary`, `.danger`).
4. Layout: the page column, header, footer, sticky footer.

## Testing

Web tests stay small and single-purpose, per the v1 review:

- search with no matches offers both buttons carrying the search text
- TV item page shows a gap row with an Add link carrying the season
- wishlist entries render in the dashed panel, one row per season
- the add form honors `to`, `kind`, and `title`
- the delete page lists what will be deleted

Unit tests cover the new TV want validation and the season list that now
merges copies and gaps. The migration that splits multi-season wants gets
a store test. No tests assert on CSS.

## Calls made in this doc, open to change

- "Nothing here." for filter-only searches with no results.
- The music meta line includes the artist.
- The add-copy form keeps an Owner select; the add-to-collection form
  doesn't, since new items are almost always yours.
- Wishlist entries are no longer unique per household.
- `wants` stays the code name.

## Left to the builder

Exact spacing values, the select arrow's drawing, how the kind links show
the current kind, and URL names for the add-copy and add-to-wishlist pages.
