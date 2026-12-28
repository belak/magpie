# Magpie Everyday Flow

Or: One Does Not Simply Save and Add Another

## Why

Magpie exists to answer a question on a phone in a thrift store: do we
already have this, in what format, and have we ripped it? If not, it
should be quick to add it or put it on the wishlist.

Two separate design reviews on 2026-12-28 ran the app at phone size and
found the same weak spot, the path from searching to saving:

- Search misses titles that are in the catalog, then offers to add them.
  "spiderman" and "oceans eleven" find nothing.
- A result doesn't say whose copy it is, which seasons are owned, or
  whether it's ripped.
- Picking a lookup match can save the wrong title, or make a second item
  for something already in the catalog.
- Wishlisting a new movie takes five or six taps after typing its title,
  most of them on a long form of optional details.
- The wishlist sits behind a filter, and buying something doesn't take it
  off.

The clickable mockup is at
<https://claude.ai/artifact/GYGWCy7HwcY3e8rBALkWpH> (private to Kaleb).
Where it and this document disagree, this document wins.

## Goals

- Search is the starting point for checking, adding, and wishlisting.
- A new title goes from search to saved in three taps when the format is
  already right.
- Magpie never creates a second item for a match it already has.
- Adding a copy clears the wish it fulfills.

## Non-goals

- Barcode scanning, cover art, and offline use.
- Correcting misspelled searches.
- Merging duplicate titles that already exist.
- Changing the data model. Items, copies, and wishlist entries stay as
  they are, and each TV copy is still one season.

## The flow

### Search

Each result says what your household has, what other households have, and
what you want:

```
Gladiator
2000 · Movie
Yours: DVD, not ripped
Cedar: Blu-ray
You want: Blu-ray
```

For TV, formats come with seasons: "Yours: DVD S1-2". `Kind.Summary`
already builds text like this and nothing uses it. An item nobody owns
says "Not owned".

"Add <search text>" is always the last row, not only when nothing matches,
because owning *Gladiator* shouldn't get in the way of adding the sequel.

When filters hide a title that matches the search, it's listed below the
results with the reason, such as "Cedar owns this; you don't". Otherwise
Magpie looks like it's missing a title that it has. With a household
selected, "Everything" includes that household's wishes; today it only
shows what they own.

### Pick a match

Add opens with the search text filled in and the lookup already running.
Tapping a match opens the setup page. Matches already in Magpie are marked,
with what you own, and open the same page for the existing item. The last
row is "None of these, enter by hand".

### Set it up, then save

Everything is set on one page, then one of two buttons saves it:

```
Gladiator II
2024 · Movie · TMDB

[ Format  DVD       last used  v ]
[ > Notes and details            ]

[          I own this            ]
[          Wishlist it           ]
```

- **Format is exactly what gets saved,** for a copy or a wish. It's a
  collapsed row that opens in place into a full-width list. Picking one
  closes it.
- **The buttons never change their text.** They're disabled only when
  there's nothing to save yet, as with no season selected.
- **Notes and details** holds the note, title, year, sort title, and
  artist. It's collapsed after a lookup, and open when entering by hand.
- **"Any or not sure"** is the last format. It saves a copy with no format,
  or a wish for any format.
- **New copies aren't ripped.** That fits something you just bought. The
  item page can change it.

Format starts on the first of these that applies:

1. The format you wished for, if the wish names one.
2. For TV, the format of your newest copy of that show.
3. The format of the last copy or wish your household added for that kind.
   This comes from the saved records, so there's nothing new to store.
4. "Any or not sure".

The cost of starting on the last one used is that switching from adding
DVDs to wishlisting can save a DVD-only wish. The format is on the page
and in the confirmation, with Undo beside it, so we're accepting that. If
it's a problem in practice, start on "Any or not sure" instead, which
costs two more taps for each copy.

### After saving

The confirmation says what was saved and in what format, with View and
Undo, above an empty search box for the next title. Undo reverses the
whole save, including a title it created and any wishes it cleared, and
goes back to the setup page as it was.

### Clearing wishes

Adding a copy removes your household's wish for the same item when the
wish is for that format or any format. For TV the season has to match too.
A wish for a whole show stays until you own every season in a format that
fulfills it. Other households' wishes are never touched.

There's no checkbox for this. The confirmation says "Took Blu-ray off your
wishlist" and offers "Keep on wishlist". A wish that doesn't match stays,
since a DVD doesn't fulfill a wish for the Blu-ray.

### TV seasons

The setup page gains a grid of season buttons under Format:

- Each season shows the format you own, or that you want it. Tapping
  selects it, and both buttons act on the selection. Nothing is selected
  to start.
- **All** selects every season, and **Missing** the ones you don't own or
  want.
- Saving stays on the page and updates the grid, so a set in mixed formats
  takes one pass per format. **Done** goes to the next title.
- All, then "Wishlist it", saves one wish for the whole show.
- A line above the buttons shows the selection, such as "S3-4 selected",
  and then the confirmation.
- A show without a season count asks for it before showing the grid.

Above about 12 seasons, buttons are numbers with a check for owned and a
heart for wanted, seven to a row, and a **Range** shortcut selects from
one season to another. The save buttons stay pinned to the bottom of the
screen. *The Amazing Race* has close to 40 seasons, so this case is real.

### Wishlist

The header gains a Wishlist link to a page of your household's wishes,
with formats, notes, and a kind filter. "Got it" on a row opens the setup
page with the format, and the season for TV, already filled in.

## How it fits the code

- **Reuse is decided when saving,** in `catalog.Service`, inside the
  transaction. If the external ID belongs to an item, the copies and
  wishes go there and its shared metadata isn't changed. A page can be
  stale, so a check when it's drawn isn't enough. The importer already
  behaves this way when it confirms a match.
- **Clearing wishes also belongs in the service,** so every way of adding
  a copy follows the same rule. It returns what it cleared, for the
  confirmation and Undo. `magpie admin import` gets the same rule.
- **Search text** gains forms that ignore punctuation and spacing: no
  apostrophes, "&" as "and", neighboring words joined ("spiderman"), and
  the year. The index is maintained in Go, not SQL, so existing items need
  a one-time reindex.
- **Everything works without JavaScript,** as `docs/style.md` requires.
  Format is radio buttons in a `<details>`, and seasons are checkboxes.
  Scripts close the list, update its summary, and add All, Missing, and
  Range.
- **Undo checks the household** on everything it removes or restores, like
  any other write. It deletes a title only if that save created it and
  nothing has been added to it since.
- **The import pages keep the current add form** until they're removed in
  milestone 7. Don't move them to the new page.

`docs/style.md` changes with the screens. Magenta is claimed for "on your
wishlist", including the existing Wishlisted chip.

## Milestones

Do these in order, one session each. Every milestone leaves the app
working and can be deployed alone, so it's fine to stop and use it for a
while between any two.

Give each session this file and its milestone number, and ask for only
that milestone. Milestones 3 and 4 are large enough to want a written
implementation plan first. Each one ends with `just test` and `just lint`
passing, a check in a browser at phone width, and the README and
`docs/style.md` updated.

### 1. Stop saving bad data

Bugs on the current pages, with no redesign.

- Picking a match replaces details that came from the search text or an
  earlier pick, but keeps ones the person typed. The cause is that
  `applyItemMatch` only fills blank fields.
- Saving a match that's already in the catalog adds to that item. Copies
  and wishes already entered on the page are kept.
- Adding a wish identical to one you have returns the existing one.

Done when searching "gladiator ii" and picking *Gladiator II* saves that
title, changing the pick changes every filled-in detail, and saving *The
Matrix* twice leaves one item.

### 2. Make search trustworthy

- The search text, year, and exact-title-first changes.
- Results that say who owns what, which seasons, and what isn't ripped.
- "Add" as the last row, filtered-out matches with a reason, and wishes
  under "Everything".

Done when "spiderman", "walle", "xmen", "oceans eleven", and "Arrival 2016"
find their titles, and a movie only another household owns doesn't look
like yours.

### 3. The new add page

The match list, setup page, confirmation, Undo, and wish clearing, for
movies, music, and other. TV keeps the current form until milestone 4.

Done when a new movie goes from search to wishlisted in three taps, adding
a Blu-ray clears a Blu-ray wish but a DVD doesn't, and the page works with
JavaScript off.

### 4. TV seasons

The season grid, for short and long shows.

Done when a mixed-format show can be added without leaving the page, and
a show with 38 seasons is comfortable to use on a phone.

### 5. Wishlist and item page

- The Wishlist link, its page, and "Got it".
- On a season only another household owns, a way to add your own copy.
- Runs of unowned seasons fold into one row that opens the season grid.
- Opening another editor no longer drops unsaved changes.
- A title with no copies or wishes from anyone can be deleted.

### 6. Tools

- Rip Needed: "Mark ripped" in one tap with Undo, a kind filter, and rows
  that stay where they are.
- Find upgrades: a way to dismiss a suggestion for good. This needs a
  small table.
- Missing seasons: one row per show, opening the season grid.
- Duplicates is renamed "Duplicate copies", since it doesn't find
  duplicate titles.
- The list, inline form, and notice code that three of these repeat is
  shared where that makes it smaller.

### 7. Clean up

**Wait until the collection import is finished.** Removing this earlier
would take away the way to finish it.

- Remove web bulk import, its table, and the old add form. Keep
  `magpie admin import`, after checking what it shares with the web code.
- The home page shows a limited list with "Show more". It currently
  renders the whole catalog.
- Announce result counts to screen readers.
- Remove unused code, including `itemPageData.WantErrors` and the
  `.choice` and `tr.empty` styles.

## Approaches considered

- **Choosing "own" or "want" first, then a form** is what one review
  suggested. The title has to be found first anyway, since it may already
  exist, and the choice makes a natural save button.
- **A row of format buttons** doesn't fit every format on a phone, so some
  were hidden behind "More".
- **Asking for the format after tapping "I own this"** saved a tap when
  changing formats, but moved a detail off the page where everything else
  is set.
- **Buttons that name what they'll save,** like "I own this on DVD", or a
  wish that ignored Format until it was changed. Both made it unclear
  which control was in charge.
- **A "remove from wishlist" checkbox** asked about something that adding
  the copy already answers.
- **Typing seasons as "1-5"** needs a dash, which the iPhone number pad
  doesn't have.

## Calls made in this note

These weren't discussed in detail, so change them if they're wrong:

- A title can't be saved with neither a copy nor a wish.
- The setup page saves one format at a time and has no ripped checkbox.
- Entering a title by hand that matches an existing title and year
  suggests the existing item, but doesn't force it.
- The mockup was checked in code but not seen rendered while it was made,
  so spacing and button sizes are settled during the build.
