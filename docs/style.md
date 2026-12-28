# Magpie Style

Or: Mostly Harmless, Mostly Rectangles

How Magpie looks and reads. These are rules, not inspiration: when a new
screen needs a decision this page doesn't cover, make it, then add the rule
here. The CSS lives in `internal/web/static/style.css`.

## Layout

- One centered column, `max-width: 48rem`, designed at phone width first.
  Wider screens get the same column, not a second layout.
- The header links the app name to the catalog, with Wishlist, Add item,
  and Tools on the right. Bulk import lives under Tools when available. Give
  links a full-height hit area. Underline the active one, but not the app
  name. The footer links the household name and shows the version.
  It sticks to the bottom on short pages.
- Pages are a stack of panels with consistent vertical spacing. Page titles
  are `h1`; a dim line under the title carries kind, year, and actions like
  "Edit". Item Notes sit above Copies, below the title and metadata.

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
- Yellow: import notes that need review.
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
- A missing row (a TV season nobody owns) shows "—" in place of its values.
  On the item page, two or more in a row fold into one, labeled "3-9", whose
  Add opens the season grid.
- A season only other households own has Add on its last row, for your own
  copy. The form opens under that row.
- The copies and wishlist tables are the same on the item page and the
  add page. On the add page nothing is saved until the item is, Remove
  replaces Delete, and there's no owner column.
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
- Then a line for each household with a copy, yours first: "Yours: DVD
  S1-2, not ripped: S2", "Cedar: Blu-ray". Yours is in the text color and
  the rest are dim, so another household's copy doesn't look like yours.
  Only yours says what isn't ripped. Show Not owned when nobody has one.
- Last, what you want, in magenta: "You want: Blu-ray". Another
  household's wishes show only when it's selected, or when Show is
  Wishlisted for Everyone. Leave notes to the item page.
- These lines don't change with the filters, which only pick the rows.

The filters above the list are Kind, Household, and Show. Owned matches
items with at least one copy in the selected household, or in any when
it's Everyone. Everything includes the selected household's wishes. When
filters leave no results, Clear filters is the main action and keeps the
search text.

Matches the filters left out go in a second panel, "Hidden by your
filters", with the reason in place of the household lines: "Cedar owns
this; you don't". It lists at most 10. With search text, the last row is
always Add “<search text>”, which keeps the selected kind.

The Wishlist page is a dashed panel with a row for each of your household's
wishes: the title and its meta line, then the season and format, then the
note. Got it is a plain button on the right. The kind filter above it is a
segmented control of links, starting with All.

Rip Needed and Find upgrades, under Tools, list copies or suggestions with
their actions:

- Actions are plain buttons on the right, or below the text on phones. The
  one-tap action comes with Undo in its place, beside a dim word for what
  happened: "✓ Ripped", "Dismissed".
- Acting on a row changes only that row, which stays the same height, so
  nothing moves under the next tap. It's gone the next time the page loads.
- A form opens in place of its row, or on a full page without scripts.
  Several can be open at once.
- Rip Needed has the same kind filter as the wishlist. Its Edit opens the
  copy form. Review, on Find upgrades, opens a wishlist form with the
  suggested format selected, and only confirming it adds the entry.

Missing seasons and Duplicate copies, under Tools, only link. Missing
seasons has a row per show, "Missing S2, S4-6", which opens the season grid.
Duplicate copies has a panel for copies in the same format and one for
different formats, and each row links to the item page.

## Hover

Anything that responds to a click responds to hover: links underline,
link rows (results, lookup matches, choices) and rows with an action get
the alternate background, buttons move their fill a little toward the
text color, and unselected segments of the segmented control get the
alternate background. No motion.

## Lists of choices

A set of one-tap choices (households to join) is a panel whose rows are
full-width, link-colored buttons separated by the usual light rule. Use
this when choosing posts a form; use plain links when it only navigates.

## Adding

Adding is two pages: a list of matches, then one page to set up the copy
or wish.

- Each match is one link row, with the provider's page linked on the right.
  One already in the catalog says so, with the same household lines as the
  results list. The last row is always for entering the title by hand.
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
  It's Cancel until the show is in the catalog.
- A show without a season count asks for it, with Show seasons as the only
  main button.

## Lookup

This is the import form's lookup panel. Provider lookup is marked
optional and sits above the manual fields. Give the search field a "Title
or link" prompt and explain that details can be entered below. A picked
match is headed "From <provider>". It replaces details that were filled in,
never ones that were typed. If it's already in the catalog, the panel links
to that item and says saving adds to it. Provider trouble is one dim
sentence in the panel; the form below still works.

## Forms

- Labels sit above their input. Short related fields share a row (Year and
  Sort title).
- Selects are full width with the arrow at the right edge. Checkboxes get
  their own row with the label to the right.
- Wishlist entries have a format and a separate optional note. Use Any
  format when the household doesn't have a preference.
- The edit page of a title nobody has or wants ends with a red "Delete this
  title" link, which opens the delete page.
- Errors appear in red directly under the field they belong to, and the
  field's border turns red. Errors for fields the form doesn't show go at
  the top.
- A form ends with full-width buttons stacked below its last panel, with
  the main action on top. On Add, Cancel is a plain link below the save
  actions. Inline editors put Save and Cancel side by side.
- Saving on Add includes a copy or wishlist form that's still open, and so
  does opening another one. Import lines have no wishlist table.
- Changing kind on Add keeps only the title. Import
  keeps pasted lines and flags the new column order. Warn before a kind
  change resets incompatible draft fields.
- Forms work without JavaScript. htmx improves a form; it never replaces one.

## Copy

- Plain and direct. No jokes, mascots, exclamation marks, or reassurance.
- Buttons say what they do: "Add to collection", "Add to wishlist",
  "Delete Rocky IV", never just "Submit" or "OK". Don't name the viewer's
  household on them.
- The wanted list is the **wishlist** everywhere a person can see it.
- Name the viewer's household "Yours" in copies and wishlist tables;
  other households go by name.
- Empty states are one short sentence in the dim color: "Nothing matches."
