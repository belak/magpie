# TV Seasons Implementation Plan

Or: The One With All the Seasons

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add TV shows from the same setup page as everything else, with a
grid of seasons that stays open while a mixed-format set goes in.

**Architecture:** The setup page from milestone 3 gains a list of season
tiles, built from `Kind.Groups` for the viewer's household. Seasons are
checkboxes named `season` in the existing form, and each save turns the
selection into one copy or wish per season through the existing
`KindForm.ParseCopy` and `ParseWants`. A TV save redirects back to the
setup page rather than home. Scripts only add shortcuts.

**Tech Stack:** Go, templ, SQLite through sqlc, plain CSS and JavaScript.
No new dependencies, tables, or queries.

**Spec:** [everyday flow design](../specs/2026-12-28-everyday-flow-design.md),
milestone 4 and the "TV seasons" section. The mockup's "TV, a few seasons"
and "TV, lots of seasons" boards show the layout; the spec wins where they
disagree.

## Global Constraints

- Only milestone 4. The Wishlist page, "Got it", item page, tools, and
  removal of the old add form belong to later milestones.
- Import lines keep the old add form: `/items/new?import=...` must not
  change.
- Everything works without JavaScript. Seasons are checkboxes.
- The buttons always read "I own this" and "Wishlist it".
- The grid is long **above 12 seasons**: numbers with ✓ for owned and ♡
  for wanted, seven to a row, plus Range.
- New copies aren't ripped. Other households' wishes are never touched.
- `just generate` after editing `.templ`, and commit the generated files.
- Personal repo: subjects are `<scope>: <description>`, with no
  Co-Authored-By trailer. Read `belak-commit` before each commit. Work on
  the branch `belak/tv-seasons`. Don't push or deploy.

## Decisions to review

The spec leaves these open. Each is cheap to change now.

1. **Setting a missing season count on an existing show saves it to the
   show right away,** before any copy is added. Undo reverses copies and
   wishes, not the count. For a new show, the count is saved with the
   title.
2. **A whole-show wish marks every unowned season as wanted,** so Missing
   has nothing to select. The Missing seasons tool already works this way.
3. **Selecting every season one by one counts as All,** since the form
   can't tell them apart. A one-season show is therefore always wished for
   as a whole show.
4. **"I own this" on a season you already own adds a second copy.** The
   tile then says "2 copies".
5. **After a save, Format stays on what was just used** instead of being
   worked out again. Otherwise a Blu-ray wish on season 5 would change the
   format halfway through adding DVDs.
6. **Done goes to the empty search box on the home page,** as the spec's
   "After saving" does. The mockup goes to the match list.
7. **Owned marks use the normal text color.** The mockup uses green, but
   `docs/style.md` reserves green for "ripped".
8. **The old add form's code stays, though only import lines can open
   it.** Milestone 7 removes it. Its tests move or go in Task 4.

## Review Focus

1. A page left open or reached with Back, saved after the show changed:
   no second title, and a season that's no longer listed is an error, not
   silently skipped. (Tasks 2 and 4)
2. Undoing the first pass after a second one: the show survives, and the
   page returned to adds to it rather than offering a new title. (Task 3)
3. A show in the catalog with copies but no season count: it asks for the
   count, and doesn't treat the owned seasons as the whole show. (Task 4)
4. TMDB failing after a match is picked, or not knowing the season count:
   the title is kept and the page asks for the count. (Task 4)
5. Seasons only another household owns: they look unowned to you, and
   Missing includes them. (Task 2)

## Files

| File | Change |
| --- | --- |
| `internal/catalog/service.go` | `StartFormat` uses the show's newest copy |
| `internal/web/seasons.go` (new) | Tiles, reading the selection, turning it into copies and wishes |
| `internal/web/seasons.templ` (new) | Grid, season count question, pinned save bar |
| `internal/web/seasons_test.go` (new) | Every web test in this plan |
| `internal/web/setup.go`, `setup.templ` | Use the above for seasonal kinds |
| `internal/web/add.go` | TV goes to the match list |
| `internal/web/static/app.js`, `style.css` | Shortcuts and layout |
| `README.md`, `docs/style.md` | New behavior and rules |

---

### Task 1: Start on the show's own format

**Files:** Modify `internal/catalog/service.go` (`FormatSource`,
`StartFormat`) and `internal/web/setup.templ` (`sourceText`). Test in
`internal/catalog/save_test.go`.

**Interfaces:** Produces `catalog.FormatSameShow FormatSource`, with the
hint "same as your copies". `StartFormat`'s signature doesn't change.

- [ ] **Step 1: Write the failing test**

```go
func TestStartFormatSameShow(t *testing.T) {
	svc, h := newService(t)
	other, err := svc.CreateHousehold(t.Context(), "Cedar")
	assert.NoError(t, err)
	show, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "tv", Title: "Columbo"},
		[]catalog.CopyInput{
			{HouseholdID: h.ID, Format: "VHS", Details: season("1")},
			{HouseholdID: h.ID, Format: "DVD", Details: season("2")},
			{HouseholdID: h.ID, Details: season("3")}, // names no format
			{HouseholdID: other.ID, Format: "4K", Details: season("4")},
		}, nil)
	assert.NoError(t, err)
	_, err = svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "tv", Title: "House"},
		[]catalog.CopyInput{{HouseholdID: h.ID, Format: "Digital", Details: season("1")}}, nil)
	assert.NoError(t, err)

	check := func(want string, from catalog.FormatSource) {
		t.Helper()
		format, source, err := svc.StartFormat(t.Context(), h.ID, "tv", show.ID)
		assert.NoError(t, err)
		assert.Equal(t, want, format)
		assert.Equal(t, from, source)
	}
	check("DVD", catalog.FormatSameShow)
	_, err = svc.AddWant(t.Context(), show.ID, catalog.WantInput{HouseholdID: h.ID, Format: "Blu-ray", Details: season("5")})
	assert.NoError(t, err)
	check("Blu-ray", catalog.FormatWished)
}
```

- [ ] **Step 2: Run `just test`.** Expected: `FormatSameShow` is undefined.
- [ ] **Step 3: Implement.** After the wish check, and only when the kind
  is `Seasonal()`, use the household's newest copy of the item that names a
  format (`ListCopiesForItem` is ordered by ID). Movies still go from wish
  to last used. Update `StartFormat`'s comment.
- [ ] **Step 4: Run `just generate` and `just test`.** Expected: pass.
- [ ] **Step 5: Commit** as `catalog: start seasons on the show's format`.

### Task 2: Save seasons of a show in the catalog

**Files:** Create `internal/web/seasons.go`, `seasons.templ`, and
`seasons_test.go`. Modify `setup.go`, `setup.templ`, and the `setupValues`
helper in `setup_test.go`.

**Interfaces:**

- Consumes: `householdHoldings` and `wishesForAll`.
- Produces, in `seasons.go`:

```go
// longShow is the most seasons whose tiles have room for a format.
const longShow = 12

// seasonTile is one season on the setup page, as the viewer's household
// has it.
type seasonTile struct {
	Number   int
	Copies   int
	Formats  []string // of the copies, without repeats or blanks
	Wanted   bool     // by its own wish or one for the whole show
	Selected bool
}

func (t seasonTile) mark(long bool) string // under the number; "" for none
func (t seasonTile) label() string         // for screen readers

// seasonTiles is nil when the show doesn't list its seasons.
func seasonTiles(view catalog.ItemView, kind catalog.Kind, householdID int64, selected []int) []seasonTile

// readSeasons reads the "season" values, sorted without repeats.
func readSeasons(form url.Values) []int
```

- `setupData` gains `Seasons []seasonTile`, `func (setupData) selected()
  []int`, and `func (setupData) long() bool`.
- Errors about the selection use the form field name `seasons`.

- [ ] **Step 1: Teach `setupValues` about checkboxes.** Skip unchecked
  ones as it does radios, and use `values.Add` so repeated names survive.
- [ ] **Step 2: Write the failing tests**

```go
func tvSeason(n int) json.RawMessage { return json.RawMessage(fmt.Sprintf(`{"season":%d}`, n)) }

// addShow adds a show listing seasons 1 to n.
func addShow(t *testing.T, svc *catalog.Service, n int, copies []catalog.CopyInput, wants []catalog.WantInput) catalog.Item {
	t.Helper()
	seasons := []int{}
	for i := range n {
		seasons = append(seasons, i+1)
	}
	details, err := json.Marshal(map[string][]int{"seasons": seasons})
	assert.NoError(t, err)
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "tv", Title: "The Expanse", Details: details}, copies, wants)
	assert.NoError(t, err)
	return item
}

// tile is one season's checkbox and label.
func tile(t *testing.T, body string, n int) string {
	t.Helper()
	found := regexp.MustCompile(`<label class="season[^"]*"><input[^>]* value="` + strconv.Itoa(n) + `"[^>]*>.*?</label>`).FindString(body)
	assert.NotEqual(t, "", found, "no season %d", n)
	return found
}

// holdings lists a household's copies as "DVD 1" and wishes as "want DVD 1",
// with season 0 for the whole show.
func holdings(t *testing.T, svc *catalog.Service, itemID, householdID int64) []string
```

`TestSeasonGrid`: household 1 has seasons 1 (DVD), 2 (DVD and Blu-ray), and
3 (no format), and wants 1 and 4. Household 2 owns 5. There are 6 seasons.

| Season | Tile contains | `data-missing` |
| --- | --- | --- |
| 1 | `>DVD<`, `aria-label="Season 1, DVD, wishlisted"` | no |
| 2 | `>2 copies<`, `aria-label="Season 2, 2 copies, DVD and Blu-ray"` | no |
| 3 | `>Owned<`, `aria-label="Season 3, owned"` | no |
| 4 | `>Want<`, `aria-label="Season 4, wishlisted"` | no |
| 5, 6 | `aria-label="Season 5"`, `"Season 6"` | yes |

Also assert that nothing is checked, that the page has no `data-select="range"`,
and that with a whole-show wish added no tile has `data-missing`.

`TestSeasonGridLong`: at 12 seasons, an owned tile says `DVD`. At 13 it
says `✓` and not `DVD`, a wanted one says `♡`, and the page has
`data-select="range"`.

`TestSaveSeasons`:

```go
srv, svc := lookupServer(t, fakeTMDB{})
item := addShow(t, svc, 6, nil, []catalog.WantInput{{HouseholdID: 1, Format: "DVD", Details: tvSeason(2)}})
next, _ := save(t, srv, itemSetup(item.ID), "copy", url.Values{"season": {"1", "2"}, "format": {"DVD"}})
assert.True(t, strings.HasPrefix(next, "/items/new/setup?format=DVD&item=1&saved="), next)
next, _ = save(t, srv, next, "copy", url.Values{"season": {"3"}, "format": {"Blu-ray"}})
save(t, srv, next, "wish", url.Values{"season": {"4", "5"}, "note": {"box set"}})
assert.Equal(t, []string{"DVD 1", "DVD 2", "Blu-ray 3", "want Blu-ray 4", "want Blu-ray 5"}, holdings(t, svc, item.ID, 1))
```

The last save doesn't set a format, which proves it carries over. Also
assert that every copy has `"ripped":false`.

`TestWishForAllSeasons`: wishing for seasons 1-3 of 3 saves only
`want DVD 0`. Owning 1-3 of 3 saves three copies and clears that wish.

`TestSaveSeasonsRejects`: with no season, expect a 422 with "Pick a season
first." and the chosen format and note still on the page. With seasons 2
and 9 of 6, expect a 422 with "Season 9 isn't one of this show's
seasons.", nothing saved, and season 2 still checked.

`TestSetupPreselectsSeasons`: `?item=1&season=2&season=9` checks only
season 2.

- [ ] **Step 3: Run `just test`.** Expected: the new tests fail, since a
  show redirects to its item page.
- [ ] **Step 4: Build the tiles.** `Kind.Groups(view.Item, nil, nil)` says
  whether seasons are listed. `Groups` with the household's holdings gives
  the tiles, leaving out group 0. Drop the seasonal redirect in
  `setupExisting` for shows that list their seasons; the rest keep it until
  Task 4. Drop the 400 in `readSetup`. Preselect from the `season` query.
- [ ] **Step 5: Render the grid** as `seasonPicker(d setupData)`, under
  Format. A tile is a `<label class="season">` with `owned` or `wanted`
  added (`wanted` only when not owned), holding the checkbox, then the
  number and mark in spans. All, Missing, and Range are
  `<button type="button" class="link" data-select="all|missing|range">` in
  a `needs-script` group. Missing is disabled when there's nothing missing.
  Show `d.Errors["seasons"]` with `ui.FieldError` below the grid.
- [ ] **Step 6: Save the selection.** For each season, call
  `ParseCopy(catalog.Item{}, url.Values{"season": {n}})` or
  `ParseWants(catalog.Item{}, url.Values{"want_seasons": {n}})`. When the
  selection covers every tile, make a single `ParseWants` call with a blank
  `want_seasons`, which means the whole show. Every copy or wish gets the
  page's format and note.
- [ ] **Step 7: Redirect with `func (s *server) savedURL(rec receipt)
  string`:** `/?saved=ID` as today, or
  `/items/new/setup?format=F&item=N&saved=ID` when `rec.Kind` is seasonal.
  Read the receipt back with `receipts.find`, so a repeated submit goes to
  the same place.
- [ ] **Step 8: Run `just generate`, `just test`, and `just lint`.**
  Expected: pass.
- [ ] **Step 9: Commit** as `web: pick seasons on the setup page`.

### Task 3: Confirm and undo on the page

**Files:** Modify `setup.go`, `seasons.go`, and `seasons.templ`. Test in
`seasons_test.go`.

**Interfaces:**

- Consumes: `savedURL` and `seasonTile` from Task 2.
- Produces: `setupData.Saved *receipt`, and the template
  `seasonSaveBar(d setupData)`, which holds the status line and both save
  buttons. Task 5 relies on its `.save-bar`, `[data-confirmation]`, and
  `[data-selection]` elements.

- [ ] **Step 1: Write the failing tests.** `TestSeasonConfirmation` checks
  the page each save redirects to:

| Save | Page says |
| --- | --- |
| Copy S3-4 on DVD | "Added to your copies: DVD S3-4." |
| Wish S5 for Blu-ray | "Added to your wishlist: Blu-ray S5." |
| Wish for all, any format | "Added to your wishlist: Any format, all seasons." |
| The same wish again | "Already on your wishlist.", with no Undo |
| Copy S5 on Blu-ray, clearing its wish | "Took off your wishlist: Blu-ray S5." and "Keep on wishlist" |

After Keep on wishlist, the wish is back with its note, the copy stays, and
the redirect goes to the setup page with "Kept your wishlist as it was."

`TestSeasonUndo`: save S1-2, press Undo, and expect no copies and
`setupValues(...)["season"]` equal to `{"1", "2"}` on the page it returns
to. Another household gets `/?expired=1` and changes nothing.

`TestUndoEarlierPass`: on a show that the first save creates, save S1, then
S2, then undo the first. The show and S2 remain, and the page it returns to
has `name="item"` and no `name="title"`. Write this one with a movie too
(copy, then wish, then undo the copy), since the fix covers both.

- [ ] **Step 2: Run `just test`.** Expected: fail on the missing text.
  `TestUndoEarlierPass` for a new show has to wait for Task 4, so start
  with the movie version.
- [ ] **Step 3: Render the save bar.** Use `summaryText(kind.Summary(item,
  copies, wants), false)` for the text. The bar is inside `#setup`, so Undo
  and Keep on wishlist use `form="saved-actions"`, a small form after
  `#setup` with the hidden `saved` field. Keep on wishlist sets
  `formaction="/items/new/keep"`. Existing shows get a Done link to `/`
  beside the `h1`, in place of the bottom Cancel link. New ones keep
  Cancel.
- [ ] **Step 4: Fix the redirects.** `keepWishes` uses `savedURL`. In
  `setupPage`'s `undone` branch, when the save created the item and it
  still exists, set `item` on a clone of the saved form before `readSetup`.
- [ ] **Step 5: Run `just generate`, `just test`, and `just lint`.**
  Expected: pass.
- [ ] **Step 6: Commit** as `web: confirm and undo season saves in place`.

### Task 4: Add new shows this way

**Files:** Modify `add.go` (`newItemPage`), `setup.go`, `setup.templ`,
`seasons.go`, and `seasons.templ`. Test in `seasons_test.go`, and update
`setup_test.go`, `lookup_test.go`, and `add_test.go`.

**Interfaces:**

- Consumes: everything from Tasks 2 and 3.
- Produces: `const showSeasons = "seasons"`, a third value of the `save`
  field that shows the grid without saving a copy or wish, and
  `func (setupData) asksSeasons() bool`.

- [ ] **Step 1: Write the failing tests.** Add
  `amazingRace = tmdb.TV{ID: 38, Name: "The Amazing Race", FirstAirDate: "2001-09-05", NumberOfSeasons: 38}`
  to `fakeTMDB.TV`.

`TestNewShowFromMatch`:

```go
srv, svc := lookupServer(t, fakeTMDB{})
list := get(srv, "/items/new?kind=tv&lookup=rockford", kaleb).Body.String()
assert.Contains(t, list, "pick=tmdb%3Atv%2F2390")
const pick = "/items/new/setup?kind=tv&pick=tmdb:tv/2390"
next, form := save(t, srv, pick, "copy", url.Values{"season": {"1", "2"}, "format": {"DVD"}})
save(t, srv, next, "copy", url.Values{"season": {"3"}, "format": {"Blu-ray"}})
view := onlyItem(t, svc)
assert.Equal(t, "The Rockford Files", view.Item.Title)
assert.Equal(t, []string{"DVD 1", "DVD 2", "Blu-ray 3"}, holdings(t, svc, view.Item.ID, 1))

// Going back and saving again adds to the same show.
form["season"] = []string{"4"}
assert.Equal(t, http.StatusSeeOther, postForm(srv, "/items/new/setup", kaleb, form).Code)
assert.Equal(t, 4, len(onlyItem(t, svc).Copies))
```

`TestNewShowLong`: The Amazing Race has 38 tiles. Wishing for all 38 saves
one wish.

`TestShowAsksForSeasons`, as subtests. Each first page has a
`name="season_count"` field and a "Show seasons" button, but no `name="season"`
and no "I own this".

- *Match without a count* (Columbo, `tv/1955`): posting `save=seasons` and
  `season_count=10` returns 200 with 10 tiles, keeps `external_id`, and
  saves nothing. Saving S1 from there creates the show with 10 seasons.
- *By hand:* `?kind=tv&title=Taskmaster` works the same way. A blank count
  is a 422 with "Enter the number of seasons.", and a blank title is a 422
  with "a title is required".
- *TMDB down:* `pick=tmdb:tv/2390&title=The+Rockford+Files` keeps the title
  and asks.
- *Existing show without a count,* where you own S1: posting a count of 4
  redirects to `?item=1`. The show then lists 4 seasons, S1 shows as owned,
  and its title, year, and notes haven't changed.
- *Existing show that got a count of 6 meanwhile:* posting 4 leaves it at
  6 and redirects to the grid.

`TestNewShowFixesCount`: on the Rockford page, posting `save=seasons` with
`season_count=7`, `season=2`, a format, and a note shows 7 tiles with 2
still checked and the format and note kept.

`TestShowByHandNamesake`: with an existing "Columbo", saving S2 of a
hand-entered "Columbo" offers "Use it" with a link that includes `season=2`.

Finish `TestUndoEarlierPass` for a new show.

- [ ] **Step 2: Run `just test`.** Expected: the new tests fail, since TV
  opens the old form.
- [ ] **Step 3: Route TV to the new pages.** `newItemPage` calls
  `matchPage` whenever there's no `import`. Remove the seasonal redirects
  left in `setupPage` and `setupExisting`.
- [ ] **Step 4: Ask for the count.** While `asksSeasons()` is true, "Show
  seasons" is the only main button and Enter presses it. A new title shows
  its details open; an existing one shows only the count field. Once the
  grid is up, a new title's details close, and hold a second, plain "Update
  seasons" button that also sends `save=seasons`. After the grid appears
  for a hand-entered title, use the title as the `h1`, drop the kind
  switch, and put details below the grid.
- [ ] **Step 5: Handle `save=seasons` in `saveSetup`,** before the receipt
  and namesake code. For a new title, check the title and count and render
  the page again. For an existing show that still lists no seasons, call
  `Catalog.UpdateItem` with the item's current fields and the new details,
  then redirect to it with the chosen format and note.
- [ ] **Step 6: Carry seasons in `namesakeURL`** as repeated `season`
  values.
- [ ] **Step 7: Update tests that opened the old form for TV.** The form
  itself doesn't change.

| Test | Change |
| --- | --- |
| `TestLookupPanelSearch`, `TestLookupHTMXReturnsResults`, `TestLookupPastedLinkHTMXShowsCandidate`, `TestLookupClearedSearchStaysCleared` | Use `importServer` and a queued movie line, which still has the panel |
| `TestLookupPastedLink`, `TestLookupWrongProviderLink`, `TestLookupProviderError` | Expect the match list; the messages are the same |
| `TestLookupDuplicateNotice`, `TestPickReplacesFilledDetails`, `TestPickKeepsTypedDetails` | Start from `POST /items/new` with `pick`, not a GET |
| `TestAddKindSwitchKeepsTitle`, `TestAddAnother`, `TestAddAnotherKeepsWishFormat` | Keep the POST half, drop the page checks |
| `TestAddPageTitleFromSearch` | Expect the title in the match list's search field |
| `TestSetupRejects` | Drop the final TV redirect check |
| `TestLookupPickPrefills`, `TestPickReplacesSearchTextAfterKindSwitch`, `TestNoLookupPanelWithoutProvider`, `TestAddPage`, `TestAddPageIgnoresTo` | Delete: they describe a page nobody can open now |

- [ ] **Step 8: Run `just generate`, `just test`, and `just lint`.**
  Expected: pass, with `import_test.go` untouched.
- [ ] **Step 9: Commit** as `web: add shows from a match and a season grid`.

### Task 5: Layout and shortcuts

**Files:** Modify `internal/web/static/style.css` and `app.js`. The repo
has no JavaScript tests, so this task is checked in a browser.

**Interfaces:** Consumes the class names and `data-` attributes from Tasks
2 and 3. Produces nothing later tasks use.

- [ ] **Step 1: Style the grid.** Six columns, or seven for long shows,
  with 5px gaps. Tiles are at least 54px tall, or 44px for long shows.
  Hide the checkbox visually but keep it focusable, with the outline on the
  label. Owned tiles get the alternate background, wanted ones a dashed
  border and a magenta mark, and selected ones a blue fill with page
  background text.
- [ ] **Step 2: Pin `.save-bar`** with `position: sticky; bottom: 0`, a top
  rule, the page background, and `env(safe-area-inset-bottom)` padding. Add
  `scroll-padding-bottom` to pages that have it, so keyboard focus isn't
  hidden behind the bar. Style `button:disabled`, which has no style yet.
- [ ] **Step 3: Add the scripts.** One function updates the page from the
  checkboxes, on `change` and on `pageshow` (Back can restore a selection):
  - Disable both save buttons when nothing is selected.
  - Show "S3-4 selected", or "9 seasons selected" when there are more than
    three separate runs. With nothing selected, show the confirmation if
    there is one, else "Select seasons".
  - All and Missing replace the selection. Pressing one again when it's
    already exactly what's selected clears it.
  - Range clears the selection and says "Tap the first season", then "Tap
    the last season", then selects everything between, in either order.
    Pressing Range again, All, or Missing cancels it. Set `aria-pressed`
    while it's active.
- [ ] **Step 4: Check in a browser** with `just run`, at 390px wide in
  light and dark. Enter shows by hand if there's no TMDB token.
  - 6 seasons: add S1-2 on DVD and S3 on Blu-ray, wish for the rest with
    Missing, undo, and Done. The page never leaves the show.
  - 38 seasons: pick S5-20 with Range, forwards and backwards. The buttons
    stay visible throughout, numbers aren't clipped, and nothing scrolls
    sideways.
  - The Format list still opens, closes on a tap, and scrolls clear of the
    save bar.
  - Tab and Space work through the grid, including during Range.
  - With JavaScript off, one save of two seasons works, All, Missing, and
    Range are hidden, and both buttons are enabled.
- [ ] **Step 5: Commit** as `web: lay out seasons for phones`.

### Task 6: Documentation and final check

**Files:** Modify `README.md` and `docs/style.md`.

- [ ] **Step 1: README.** Replace "TV has a longer form..." with how
  seasons work: pick a format and seasons, save, and repeat for another
  format; All then **Wishlist it** wishes for the whole show; a show
  without a season count asks for it. Drop "anything else but TV", and in
  "Looking things up" change "On the TV and import forms" to "On the import
  form".
- [ ] **Step 2: `docs/style.md`.** In "Adding", drop "For every kind but
  TV" and add rules for the tiles, the 12-season cutoff, the pinned bar,
  and Done. Under "Color", let blue also mean a selected season. "Lookup"
  now covers only the import form. In "Panels", note that the save bar sits
  outside any panel.
- [ ] **Step 3: Run `just fmt`, `just test`, `just lint`, and
  `just build`.** Expected: all pass, with no unrelated formatting changes.
- [ ] **Step 4: Check the spec's "done when".** A mixed-format show can be
  added without leaving the page, and a 38-season show is comfortable at
  phone width. Report anything that isn't.
- [ ] **Step 5: Commit** as `docs: describe adding seasons`.
