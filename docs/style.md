# Magpie Style

Or: Mostly Harmless, Mostly Rectangles

How Magpie looks and reads. These are rules, not inspiration: when a new
screen needs a decision this page doesn't cover, make it, then add the rule
here. The CSS lives in `internal/web/static/style.css`.

## Layout

- One centered column, `max-width: 48rem`, designed at phone width first.
  Wider screens get the same column, not a second layout.
- A header with the app name (links home) and "Add" (the add-to-collection
  form). A footer with the household name (links to the household page) and
  the version. The footer sticks to the bottom on short pages.
- Pages are a stack of panels with consistent vertical spacing. Page titles
  are `h1`; a dim line under the title carries kind, year, and actions like
  "Edit".

## Panels

The panel is the one container. It is a bordered box with square corners,
a dim header strip, and `overflow: clip`.

- Corners are square everywhere: panels, inputs, selects, buttons,
  checkboxes, and the segmented control. Nothing sets a radius, and
  checkboxes are drawn in CSS so the browser's rounded ones don't show.
- Tables, lists, and forms sit flush inside a panel. Panels never nest.
- The header strip holds the panel's name on the left and at most one plain
  link on the right ("Add").
- Focus outlines are inset (`outline-offset: -2px`) so clipping never hides
  them. Nothing inside a panel positions itself outside it; native selects
  and dialogs are fine because they draw above the page.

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

- Blue: links, the primary button, focus.
- Red: errors, destructive actions, and copies not yet ripped.
- Yellow: formats worth upgrading (DVD and VHS for video, cassette and
  digital for music).
- Green: "ripped" in the item page's copies table.
- The remaining Modus accents are unassigned. Claim one here before using
  it.

On the results list, color marks only what needs doing: a row with no
color needs nothing.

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
- A row's actions are plain links in the last column, right aligned ("Edit",
  "Add").
- A missing row (a TV season nobody owns) shows "—" in place of its values.
- Editing a row in place replaces it with a form spanning the row: Save
  (primary) and Cancel side by side, the delete link pushed to the right.
- Adding a row in place works the same way. A panel header's "Add"
  appends the form as the last row; a gap row's "Add" replaces that gap.
  Cancel puts the panel back as it was, and saving redraws the whole panel.
- Without JavaScript, every in-place editor is a link to a full page with
  the same fields.

## Results

The item list on the home page is a panel of rows, each two lines and
each a link as a whole:

- The title, with the viewer's household's copies on the right as format
  tags: a bordered tag per format, yellow when the format is worth
  upgrading, after "not ripped" in red when it isn't. Wishlist notes come
  first, dim, so every row ends with its tags, flush right. A copy that's
  ripped and good shows just its plain tag. Each tag's tooltip, and text
  for screen readers, says it all in words.
- A dim meta line: the artist then the year for music ("Andrea Bocelli ·
  1997"), else the year and kind ("1997 · Movie"). Other households'
  copies sit on its right the same way, after their name.
- An item nobody owns says "Not owned" where the copies would be.
- Titles and meta lines stay on one line, cut off with an ellipsis; the
  copies wrap if they must.

The filters above the list are Kind, Household, and Show. Show narrows to
what needs doing for the household chosen (or any): its wishlist, copies
not yet ripped, copies worth upgrading with no better copy (for TV, per
season; digital doesn't count as better), or items it doesn't own.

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

## Lookup

Provider lookup is a panel above the form it fills: a search row and a one
line hint, then matches as link rows (title in the link color, a dim meta
line). Once picked, the panel is headed "From <provider>" with "Change" on
the right and shows the match the same way. Provider trouble is one dim
sentence in the panel; the form below always still works.

## Forms

- Labels sit above their input. Short related fields share a row (Year and
  Sort title).
- Selects are full width with the arrow at the right edge. Checkboxes get
  their own row with the label to the right.
- Errors appear in red directly under the field they belong to, and the
  field's border turns red. Errors for fields the form doesn't show go at
  the top.
- A form ends with full-width buttons stacked below its last panel: the main
  action on top, then Cancel as a plain button. Inline row editors are the
  exception: Save and Cancel side by side, delete as a link on the right.
- Forms work without JavaScript. htmx improves a form; it never replaces one.

## Copy

- Plain and direct. No jokes, mascots, exclamation marks, or reassurance.
- Buttons say what they do: "Add to collection", "Add to wishlist",
  "Delete Rocky IV", never just "Submit" or "OK".
- The wanted list is the **wishlist** everywhere a person can see it.
- The viewer's household goes unnamed where its place is fixed, like the
  right of a result's title, and is "Yours" elsewhere; other households
  go by name.
- Empty states are one short sentence in the dim color: "Nothing matches."
