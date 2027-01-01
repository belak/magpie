# Magpie Style

Or: Mostly Harmless, Mostly Rectangles

How Magpie looks and reads. These are rules, not inspiration: when a new
screen needs a decision this page doesn't cover, make it, then add the rule
here. The CSS lives in `internal/web/static/style.css`.

## Layout

- One centered column, `max-width: 48rem`, designed at phone width first.
  Wider screens get the same column, not a second layout.
- The header links the app name to the catalog, with Wishlist, Add item,
  and Tools on the right. Give links a full-height hit area. Underline
  the active one, but not the app name. The footer shows the signed-in
  person's name and the version. It sticks to the bottom on short pages.
- Pages are a stack of panels with consistent vertical spacing. Page titles
  are `h1`; a dim line under the title carries kind, year, and actions like
  "Edit". An item's ends with its collection, linked to the filtered home
  page. Item Notes sit above Copies, below the title and metadata.
- Item Notes render as Markdown, keeping single line breaks and leaving out
  raw HTML. Headings in them are body size, so they stay below the page
  title. Links and images must be http, https, or relative; any other kind
  shows only its text. A copy's or wish's note is plain text.

## Panels

The panel is the one container. It is a bordered box with a dim header
strip and `overflow: clip`.

- Panels have a 6px radius. Inputs, selects, buttons, and the outside of
  the segmented control use 4px. Checkboxes, tags, and internal dividers
  stay square.
- Tables, lists, and forms sit flush inside a panel. Panels never nest.
- The header strip holds the panel's name on the left and at most one plain
  link on the right ("Add").
- Focus outlines are inset (`outline-offset: -2px`) so clipping never hides
  them. Nothing inside a panel positions itself outside it; native selects
  and dialogs are fine because they draw above the page. A show's pinned
  save bar isn't in a panel.

Two variations, each with one meaning:

- **Dashed** (`.panel.dashed`): things you don't have yet. Border, header
  rule, and row dividers are all dashed; text stays normal. Used for the
  wishlist.
- **Danger** (`.panel.danger`): what a destructive action removes. Border
  and header text in red. Used on delete pages.

## Color

Modus Operandi in light mode, Modus Vivendi in dark, chosen by
`prefers-color-scheme`. CSS defines the palette under Modus names
(`--modus-*`) and everything else uses semantic names (`--color-*`) that
point at it.

Color always means something:

- Blue: links, the primary button, a selected season, focus.
- Red: errors and destructive actions.
- Green: "ripped" in the item page's copies table.
- Magenta: on your wishlist.
- The remaining Modus accents are unassigned. Claim one here before using
  it.

Text on a blue or red button uses the page background color, so it's white
in light mode and black in dark mode.

## Type

The system font at the browser's default size, no webfonts. Hierarchy comes
from size and weight, not from typefaces or color. Secondary text (labels,
meta lines, column headers) uses the dim foreground. Panel headers are small
uppercase with a little letter spacing.

## Tables

- Column headers are small, dim, and left aligned. Rows are separated by
  light 1px rules; no zebra striping.
- Row actions sit in the last column, right aligned. Keep visible labels
  short ("Edit", "Add"), name the copy or season for screen readers, and
  give the link a padded hit area.
- Copies and wishes have no owner column, since an item's are all its
  collection's. A viewer sees the same tables without the actions column or
  any Add, Edit, or Delete.
- A missing row (a TV season without a copy) shows "—" in place of its values.
  On the item page, two or more in a row fold into one, labeled "3-9", whose
  Add opens the season grid.
- A form opens where it was asked for: in place of the row, or under the
  header for a header's Add. Nothing above it moves. Its fields follow the
  table's column order, with the note last.
- Save and Cancel sit side by side, with Delete on the right when
  available. Opening the form moves focus to it. Closing it returns focus
  to the action that opened it.
- The item page has one form open at a time. Opening another asks before
  discarding unsaved changes. Cancel doesn't ask.
- Copies shows only what's owned, and the wishlist only what's been added
  to it. Neither shows the other's state, and the wishlist doesn't list
  every season.
- With no rows to list, copies and the wishlist are only their headers,
  with "Not owned yet." or "Nothing wishlisted yet." centered. There's
  nothing to expand, so there's no toggle. A show's unowned seasons are
  rows, so they keep the copies table open.
- Without JavaScript, every in-place editor is a link to a full page with
  the same fields.

## Results

The item list on the home page is a panel of rows. Each row is one link:

- Under the title, a dim line has the artist and year for music, or the
  year and kind for other items.
- Then the copies, in the text color: "Yours: DVD S1-2, not ripped: S2".
  In a collection you can only view they're dim and start with its name:
  "Dan's Movies: Blu-ray". Only yours say what isn't ripped. Show "Not
  owned" when there are none.
- Last, the wishes, in magenta: "You want: Blu-ray". In a collection you can
  only view they're dim: "Dan's Movies wants: 4K". Leave notes to the item
  page.
- These lines don't change with the filters, which only pick the rows.

Without search text, the list starts with 50 items under "50 of 699 items".
Show more, the last row, adds 50 at a time and moves focus to the first new
one. A text search lists only the 50 best matches and says to narrow it.

Screen readers hear the count, or that nothing matched, whenever a search
updates the list. The match list on the add page does the same.

The filters above the list are Collection and Show. Collection starts on
All collections, then has each one by name. They're grouped as Yours and
View only if there are any of the second. Owned matches items with at least
one copy. When filters leave no results, Clear
filters is the main action and keeps the search text.

Matches the filters left out go in a second panel, "Hidden by your filters",
each with the reason: "In TV", "Not on the wishlist". It lists at most 10,
and then links to the rest.

With search text, the last row is always Add “<search text>” to, with a
link for each of your collections. When there's only one it can go to,
because that one is selected or is your only one, the whole row is the
link: Add “<search text>” to Movies. Someone in no collections doesn't get
the row.

The Wishlist page is a dashed panel with a row for each of your wishes: the
title and its meta line, then the season and format, then the note. Got it
is a plain button on the right. The collection filter above it is a
segmented control of links, starting with All. It wraps when there are many,
and isn't there when you have only one collection. Below yours, each
collection you can only view has its own dashed panel, named for it and
without Got it. Those with no wishes are left out, and so are all of them when
the filter is on.

Rip Needed and Find upgrades, under Tools, list copies or suggestions with
their actions:

- Actions are plain buttons on the right, or below the text on phones. The
  one-tap action comes with Undo in its place, beside a dim word for what
  happened: "✓ Ripped", "Dismissed".
- Acting on a row changes only that row, which stays the same height, so
  nothing moves under the next tap. It's gone the next time the page loads.
- A form opens in place of its row, or on a full page without scripts.
  Several can be open at once.
- Rip Needed has the same collection filter as the wishlist, without the
  ones that don't track ripping. Its Edit opens the
  copy form. Review, on Find upgrades, opens a wishlist form with the
  suggested format selected, and only confirming it adds the entry.

Missing seasons and Duplicate copies, under Tools, only link. Missing
seasons has a row per show, "Missing S2, S4-6", which opens the season grid.
Duplicate copies has a panel for copies in the same format and one for
different formats, and each row links to the item page.

Collections, under Tools, has a row for each of yours, with its kind and an
Edit button, and New in the panel header. Those you can only view are in a
second panel, View only, with a Members button. The form has a name and a kind.
Once a collection has items, its form leaves out the kind and the "Delete
this collection" link, since neither would work.

When two of your collections have the same name, they say who can edit them
everywhere they're listed: "Movies (you)", "Movies (Dan)". If that's the same
too, the ID follows: "Movies (you, Dan) #4".

Below an existing collection's form, a Members panel has a row for each
person, with their role and email under their name. On the right are Make
viewer or Make editor, and Remove. Your own row has only Leave, which the last
editor doesn't get. Remove and Leave ask first. The last row picks someone who
has signed in and their role, viewer unless it's changed, with Add beside
them, or says there's nobody else to add. Viewers have the panel on a page of
its own, with nothing but Leave.

## Hover

Anything that responds to a click responds to hover: links underline,
link rows (results, lookup matches) and rows with an action get
the alternate background, buttons move their fill a little toward the
text color, and unselected segments of the segmented control get the
alternate background. No motion.

## Adding

Adding is two pages: a list of matches, then one page to set up the copy
or wish. Without a collection to add to, a page before them asks for one.

- That page is an "Add to" panel with a row for each of your collections.
  It never guesses, unless you have only one. Someone with none gets a
  button to create one instead.
- A segmented control above the matches, or the form when entering by hand,
  switches between your collections. It keeps only the title.
- Under a new title, a dim line says where it's going: "Adding to Movies".
- Each match is one link row, with the provider's page linked on the right.
  One already in the collection says so, with the same lines as the results
  list. The last row is always for entering the title by hand.
- Format is a panel showing the choice, which opens in place into a list of
  radio buttons and closes on a tap. A dim hint says why it was chosen
  ("last used"). "Any or not sure" is last.
- Notes and details is a closed panel after a lookup, and an open one above
  Format when entering by hand. An existing item shows only the note.
- "I own this" and "Wishlist it" are both primary, since neither is the
  usual choice, and their text never changes. Enter doesn't press either.
- The confirmation is a panel above the empty search box on the home page,
  with View and Undo. It names what was saved, its format, and any wish it
  cleared, with Keep on wishlist beside that.
- Without scripts the Format row doesn't show the choice, since it can't
  follow it.

A show's setup page adds a grid of seasons under Format:

- Each season is a checkbox drawn as a tile, six to a row, with the format
  you own under its number, "2 copies" for more than one, or "Want" in
  magenta. Owned tiles have the alternate background, wanted ones a dashed
  border, and selected ones a blue fill.
- Above 12 seasons, tiles are seven to a row and marked ✓ for owned and ♡
  for wanted.
- All, Missing, and Range are plain links on the right of the grid's label.
  Range is only for long shows. All three need scripts.
- The save buttons are pinned to the bottom, under a line with the
  selection, or what was just saved with Undo. They're disabled while
  nothing is selected.
- Saving stays on the page. Done, beside the title, goes to the home page.
  It's Cancel until the show is saved.
- A show without a season count asks for it, with Show seasons as the only
  main button.

## Forms

- Labels sit above their input. Short related fields share a row (Year and
  Sort title).
- Selects are full width with the arrow at the right edge. Checkboxes get
  their own row with the label to the right.
- Wishlist entries have a format and a separate optional note. Use Any
  format when there's no preference.
- Other has no formats or ripping, only a note. Its forms leave those fields
  out, its tables have a Note column instead, and its results say "Yours:
  2 copies" and "On your wishlist".
- A kind with a lookup has a "TMDB link" or "MusicBrainz link" field at the
  end of its edit page, empty when there's no match.
- The edit page of a title without copies or wishes ends with a red "Delete this
  title" link, which opens the delete page.
- Errors appear in red directly under the field they belong to, and the
  field's border turns red. Errors for fields the form doesn't show go at
  the top.
- A form ends with full-width buttons stacked below its last panel, with
  the main action on top. On Add, Cancel is a plain link below the save
  actions. Inline editors put Save and Cancel side by side.
- Forms work without JavaScript. htmx improves a form; it never replaces one.

## Copy

- Plain and direct. No jokes, mascots, exclamation marks, or reassurance.
- Buttons say what they do: "Add to collection", "Add to wishlist",
  "Delete Rocky IV", never just "Submit" or "OK".
- The wanted list is the **wishlist** everywhere a person can see it.
- What's in collections a person can edit is "yours" and "you". Anything
  else goes by the collection's name, not a person's.
- Empty states are one short sentence in the dim color: "Nothing matches."
