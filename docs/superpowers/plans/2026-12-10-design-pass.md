# Magpie Design Pass Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give Magpie an intentional look (rounded Modus panels, designed
forms and tables, light and dark) and the flow changes from the design pass:
one copies table, a dashed wishlist with one entry per TV season, add forms
that know their destination, and stronger empty and delete states.

**Architecture:** One hand-written stylesheet in four layers. Kinds gain a
`Groups` method that splits copies and wishlist entries into table rows
(one group per season for TV), replacing the TV-only season table. Wishlist
entries become one per TV season with their own IDs and routes.

**Tech Stack:** Go, templ, htmx, SQLite (ncruces) + sqlc, alecthomas/assert/v2.

**Spec:** `docs/superpowers/specs/2026-12-10-design-pass-design.md`; visual
rules in `docs/style.md`.

## Global Constraints

- Follow `docs/style.md` for every visual decision; if a screen needs a rule
  it doesn't have, add the rule there in the same commit.
- CSS stays in `internal/web/static/style.css`, no framework, no build step,
  no per-cell radius. Target 250 to 350 lines.
- Only outer boxes are rounded; `.panel` has `overflow: clip`; panels never
  nest.
- UI text says "wishlist", never "want"/"wanted". Code keeps `wants`.
- Buttons say what they do. Forms end with stacked full-width buttons below
  the last panel (main action, then Cancel), except inline row editors.
- Every page works without JavaScript.
- Web tests check one behavior each; logic tests go in catalog and kind
  packages. No tests assert on CSS.
- Use `just generate`, `just test`, `just lint`, `just build`.
- Commits: `<scope>: <description>`, at most 50 characters, no
  Co-Authored-By.

## Review Focus

1. Migrating existing wants: a TV want with `{"seasons":[4,5]}` must become
   two rows, `{"seasons":[]}` one whole-show row, and non-TV wants must
   survive unchanged. Pinned in Task 1 (`TestMigrationSplitsTVWants`).
2. A TV season with copies from two households must show both rows, and a
   wished-for season with no copies must still appear in the copies table
   as a gap. Pinned in Task 2 (`TestGroupsTV`).
3. Search text carried into the add form must round-trip through the kind
   links and the destination switch without being lost or double-encoded
   (`&`, quotes, `?`). Pinned in Task 6 (`TestAddFormKeepsTitleAcrossLinks`).
4. Editing a TV wishlist row with "4-5" in the season field must be rejected
   rather than silently keeping one season. Pinned in Task 6
   (`TestEditWishRejectsSeveralSeasons`).
5. Dark mode: text on blue and red buttons must use the page background so
   it stays readable in Vivendi. Checked by eye in Task 3 and Task 8.

---

## File Structure

```
internal/store/migrations/0003_wishlist_entries.sql   new
internal/store/queries/wants.sql                       per-ID queries
internal/catalog/kind.go          Group type, Kind.Groups/Ripped/Byline
internal/catalog/service.go       AddWant/GetWant/UpdateWant/DeleteWant(id)
internal/kind/disc/               single-group Groups, Ripped
internal/kind/music/              Byline
internal/kind/tv/                 per-season Groups, one-season wants,
                                  seasons.go removed (Ranges moves to tv.go)
internal/web/kindform.go          ParseWants, ItemExtra removed
internal/web/static/style.css     rewritten
internal/web/layout.templ         header/footer per style.md
internal/web/components.templ     panel-free shared bits: buttonStack,
                                  fieldError wrapper, kindLinks
internal/web/search.*             results panel, empty state
internal/web/items.*              item page: copies + wishlist panels
internal/web/add.*                add forms (item, copy, wish)
internal/web/wishlist.go          wish routes
internal/web/copies.*             inline row, copy pages
internal/web/item_edit.go         edit item
internal/web/delete.templ         delete pages
internal/web/household.templ      restyled
README.md                         wishlist wording
```

---

### Task 1: Wishlist entries, one per TV season

**Files:**
- Create: `internal/store/migrations/0003_wishlist_entries.sql`
- Modify: `internal/store/queries/wants.sql`, `internal/catalog/service.go`,
  `internal/kind/tv/tv.go`, `internal/kind/tv/form.go`,
  `internal/kind/disc/form.go`, `internal/web/kindform.go`,
  `internal/web/item_edit.go`, `internal/web/copies.go`,
  `internal/web/server.go`
- Test: `internal/store/store_test.go`, `internal/catalog/service_test.go`,
  `internal/kind/tv/tv_test.go`, `internal/kind/tv/form_test.go`

**Interfaces:**
- Produces:

```go
// catalog
func (s *Service) CreateItem(ctx context.Context, in ItemInput, first *CopyInput, wants []WantInput) (Item, error)
func (s *Service) AddWant(ctx context.Context, itemID int64, in WantInput) (Want, error)
func (s *Service) GetWant(ctx context.Context, id int64) (Want, error)
func (s *Service) UpdateWant(ctx context.Context, id int64, in WantInput) (Want, error)
func (s *Service) DeleteWant(ctx context.Context, id int64) error
// SetWant and DeleteWant(itemID, householdID) are removed.

// tv
type WantDetails struct{ Season int `json:"season,omitempty"` } // 0 = whole show

// web.KindForm
ParseWants(item catalog.Item, form url.Values) ([]json.RawMessage, error) // replaces ParseWant
```

`disc.Copies.ParseWants` returns one `{}`. TV `ParseWants` reads
`want_seasons` with `ParseRanges`: blank gives one `{}`, "1-3, 5" gives four
`{"season":N}`. Until Task 6 the existing web handlers keep working: the
new-item form passes every parsed want to `CreateItem`, and the item page's
wish form calls `AddWant` once per parsed want.

- [ ] **Step 1: Write failing tests**

```go
// store_test.go: apply migrations 0001-0002, insert households, a tv item
// with want {"seasons":[4,5]}, a tv item with {"seasons":[]}, and a movie
// with {} note "Blu-ray"; then apply 0003 (migrate.New with all layers on
// the same DB) and check:
func TestMigrationSplitsTVWants(t *testing.T)
//   tv item 1 -> two rows, details {"season":4} and {"season":5}, same note
//   tv item 2 -> one row, details {}
//   movie     -> one row, details {}, note "Blu-ray"
//   inserting a second want for the same item and household now succeeds

// service_test.go
func TestWishlistEntries(t *testing.T)
//   AddWant twice for one tv item and household (seasons 4 and 5) -> GetItem
//   has 2 wants; UpdateWant changes one note; DeleteWant(id) removes one;
//   DeleteWant(id) again -> ErrNotFound; GetWant(999) -> ErrNotFound
func TestCreateItemWithSeveralWants(t *testing.T)

// tv_test.go
func TestValidateWant(t *testing.T)
//   `{"season":4}` ok; `{}` ok and stays `{}`; `{"season":0}` normalizes
//   to `{}`; `{"season":-1}`, `{"season":501}`, `{"seasons":[4]}` error
func TestSummaryWishlist(t *testing.T)
//   downton copies + wants {"season":4},{"season":5} ->
//   "... · wishlist: S4-5"; want {} -> "... · wishlist"

// form_test.go
func TestTVParseWants(t *testing.T)
//   "" -> [`{}`]; "1-2, 4" -> [`{"season":1}`,`{"season":2}`,`{"season":4}`];
//   "x" -> error
```

`disc.Summary` also changes "wanted" to "wishlist" ("wishlist: Blu-ray");
update `TestDiscSummary` accordingly.

- [ ] **Step 2: Run to verify failure**

Run: `just test`
Expected: FAIL (undefined `AddWant`, migration test fails).

- [ ] **Step 3: Write the migration**

Rebuild `wants` without the unique constraint (SQLite can't drop one in
place): create `wants_new` with the same columns and foreign keys; copy TV
rows by joining `items` and `json_each(details, '$.seasons')` into
`json_object('season', value)`; copy TV rows whose seasons array is empty as
`'{}'`; copy non-TV rows unchanged; drop `wants`; rename; add
`CREATE INDEX wants_item ON wants (item_id)`.

- [ ] **Step 4: Update queries and regenerate**

`wants.sql`: `CreateWant`, `GetWant`, `UpdateWant` (note, details by id),
`DeleteWant` (`:execrows` by id), keep `ListWantsForItem(s)`. Drop
`UpsertWant` and the household delete. If sqlc rejects the table rebuild in
0003, report the error before working around it.

- [ ] **Step 5: Implement service, TV, disc, and the web stopgap**

Wishes validate through `kind.ValidateWant` and `Retag(err,
"want_details")` as today. TV `Summary` collects wished seasons; a whole-show
entry renders "wishlist", otherwise "wishlist: <Ranges>". Replace
`ParseWant` with `ParseWants` in `KindForm`, disc, tv, and the two web
call sites; route `POST /items/{id}/want/delete` is removed and the item
page's remove button with it (Task 5 replaces the wishlist UI).

- [ ] **Step 6: Generate and test**

Run: `just generate && just test && just lint`
Expected: PASS, 0 lint issues.

- [ ] **Step 7: Commit**

```bash
git add internal
git commit -m "catalog: one wishlist entry per tv season"
```

---

### Task 2: Kind groups for the copies and wishlist tables

**Files:**
- Modify: `internal/catalog/kind.go`, `internal/kind/disc/disc.go`,
  `internal/kind/music/music.go`, `internal/kind/tv/tv.go`
- Delete: `internal/kind/tv/seasons.go` (move `Ranges` into `tv.go`)
- Test: `internal/kind/disc/disc_test.go`, `internal/kind/tv/tv_test.go`,
  `internal/kind/music/music_test.go`

**Interfaces:**
- Produces:

```go
// catalog
// Group is one labeled slot in an item's tables: a TV season, or the whole
// item for kinds without seasons.
type Group struct {
	Label  string // "1", "2", ...; "" for the single group
	Season int    // for pre-filling add links; 0 when not seasonal
	Copies []Copy
	Wants  []Want
}

// added to Kind:
Groups(item Item, copies []Copy, wants []Want) []Group
Ripped(copyDetails json.RawMessage) (ripped, applies bool)
Byline(details json.RawMessage) string // "" when nothing to add
```

Disc kinds return one group with all copies and wants, `Ripped` from
`CopyDetails`, empty `Byline` (music returns the artist). TV returns one
group per season in the union of the item's seasons, copy seasons, and
wish seasons, sorted; copies and wants keep their input order within a
group. Whole-show TV wishes (no season) go in a final group labeled "All"
with `Season` 0.

- [ ] **Step 1: Write failing tests**

```go
func TestGroupsTV(t *testing.T)
//   item seasons [1,2,3]; copies: S1 yours, S1 Dan's, S3 yours;
//   wants: S4 yours, whole-show Dan's ->
//   labels ["1","2","3","4","All"]; group "1" has 2 copies in input order;
//   group "2" has none (a gap); group "4" has 0 copies and 1 want;
//   "All" has Dan's want and Season 0
func TestGroupsDisc(t *testing.T)   // one group, Label "", all copies and wants
func TestRipped(t *testing.T)       // disc and tv: ({"ripped":true}) -> true,true
func TestMusicByline(t *testing.T)  // {"artist":"Jonathan Stout"} -> "Jonathan Stout"
```

Delete `TestSeasonRows*`; keep `TestRanges`.

- [ ] **Step 2: Run to verify failure**

Run: `just test`
Expected: FAIL, undefined `Groups`.

- [ ] **Step 3: Implement, and keep the web compiling**

`tv.ItemExtra` and its season table template are deleted;
`KindForm.ItemExtra` is removed from the interface, and the item page
temporarily drops the `item-extra` block (Task 5 rebuilds the page).

- [ ] **Step 4: Generate, test, lint**

Run: `just generate && just test && just lint`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal
git commit -m "kind: group copies and wishes for tables"
```

---

### Task 3: Stylesheet and layout

**Files:**
- Modify: `internal/web/static/style.css` (rewrite), `internal/web/layout.templ`
- Create: `internal/web/components.templ`
- Test: `internal/web/web_test.go`

**Interfaces:**
- Produces, in `components.templ`:

```go
templ buttonStack(primary, primaryClass string, cancel templ.SafeURL) // <div class="button-stack">: submit button + Cancel link styled as a button
templ panelHeader(title string, link templ.SafeURL, linkText string)  // header strip; link optional when empty
```

Class names, all from `docs/style.md`: `.panel`, `.panel.dashed`,
`.panel.danger`, `.button-stack`, `button.primary`, `button.danger`,
`.segmented`, `.meta`, `.table-scroll`, `.field` (label + input + error
block), `.field-row` (fields side by side), `.check` (checkbox row).
Selects use `appearance: none` with an SVG data-URI arrow at the right edge,
in `--color-text-muted`. Button text on blue and red uses
`--color-bg`.

- [ ] **Step 1: Write the failing test**

```go
func TestLayoutLinks(t *testing.T)
//   GET / for a user in "Kaleb & Sereina": header has `href="/items/new"`
//   with text "Add"; footer has `<a href="/household">Kaleb &amp; Sereina</a>`
//   and the version; body loads /static/style.css
```

- [ ] **Step 2: Run to verify failure**

Run: `just test`
Expected: FAIL only if the header link changed; if it already passes,
note that in the commit body and continue (the layout already matches).

- [ ] **Step 3: Rewrite the stylesheet and layout**

Order and layers per the spec's "CSS structure". Delete the old element
rules that conflict. Keep `color-scheme: light dark`.

- [ ] **Step 4: Check by eye**

Run: `just run`, open `http://127.0.0.1:8080` at 375px wide in light and
dark (OS setting or devtools emulation). Use the claude-in-chrome skill if
available; otherwise note the check for Kaleb.
Expected: header, footer, and default form controls styled; no layout
breakage on existing pages.

- [ ] **Step 5: Commit**

```bash
git add internal/web docs/style.md
git commit -m "web: rewrite stylesheet around panels"
```

---

### Task 4: Search page

**Files:**
- Modify: `internal/web/search.go`, `internal/web/search.templ`
- Test: `internal/web/items_test.go`

**Interfaces:**
- Consumes: `Kind.Byline` (Task 2), components (Task 3).
- Produces: `addURL(to, kind, title string, itemID int64, season int) templ.SafeURL`
  in `search.go` (used by later tasks): builds `/items/new?to=…&kind=…&title=…`
  with `url.Values` encoding, or the item-scoped add URLs when `itemID` is set
  (Task 6 defines those routes; until then they 404).

Results go in one `.panel` headed "<n> items" (or "1 item"). Each row: title
link, `.meta` line of year, kind label, and byline joined with " · ",
then the summary lines.

- [ ] **Step 1: Write failing tests**

```go
func TestSearchNothingFound(t *testing.T)
//   GET /?q=the+rockford+files -> body has "Nothing matches." and two
//   links/buttons to /items/new?kind=&title=the+rockford+files&to=collection
//   and ...to=wishlist (assert on the encoded hrefs)
func TestSearchFilterNothingHere(t *testing.T)   // GET /?kind=music with none -> "Nothing here."
func TestSearchShowsByline(t *testing.T)         // music item -> "1997 · Music · Andrea Bocelli"
func TestSearchCount(t *testing.T)               // two items -> "2 items"
```

Update existing search tests that assert "wanted" text to "wishlist".

- [ ] **Step 2: Run to verify failure**, **Step 3: implement**,
  **Step 4: `just generate && just test && just lint`**, then check the
  page by eye at 375px light and dark.

- [ ] **Step 5: Commit**

```bash
git add internal/web
git commit -m "web: restyle search and empty results"
```

---

### Task 5: Item page

**Files:**
- Modify: `internal/web/items.go`, `internal/web/items.templ`,
  `internal/web/copies.go`, `internal/web/copies.templ`
- Test: `internal/web/items_test.go`, `internal/web/edit_test.go`

**Interfaces:**
- Consumes: `Kind.Groups`, `Kind.Ripped` (Task 2); `addURL` (Task 4).
- Produces: templ `CopyRow(d itemPageData, g catalog.Group, c catalog.Copy)`
  and `copyEditRow(d copyFormData)` with the same column count as the table
  (season column only when any group has a label).

Page: `h1` title; `.meta` line "kind · year · Edit". Copies panel (header
"Copies · Add" linking to the add-copy page): columns S (seasonal only),
Format, Ripped (green ✓ when ripped; column omitted when no copy `applies`),
Owner ("Yours" or household name), and Edit. For each group: a row per copy;
a group with no copies and a label is a gap row: "—" spanning the value
columns and an "Add" link carrying the season. Groups with no copies and
no label (non-seasonal kinds with nothing owned) render one row "Not owned
yet." Wishlist panel `.panel.dashed` (header "Wishlist · Add"): columns S
(seasonal only, "All" for whole-show), Looking for (note or "Any"), For, and
Edit linking to `/wishlist/{id}/edit` (Task 6). Empty: "Nothing on the
wishlist." Notes panel when notes are set. Then a `.danger` text link
"Delete <title>" to `/items/{id}/delete` (GET, Task 7). Inline copy edit
keeps its htmx swap; the saved response is just the new `CopyRow` (the OOB
season table is gone).

- [ ] **Step 1: Write failing tests**

```go
func TestItemPageGapRow(t *testing.T)
//   tv item seasons [1,2,3], copy S1 and S3 -> the S2 row contains "—" and
//   an Add link whose href includes "season=2"
func TestItemPageTwoOwnersOneSeason(t *testing.T)   // S1 yours and Dan's -> both owner names appear
func TestItemPageWishlistPanel(t *testing.T)
//   wishes S4 "Blu-ray" and S5 "" -> body has `class="panel dashed"`,
//   "Blu-ray", "Any", and two /wishlist/<id>/edit links
func TestItemPageMovieNotOwned(t *testing.T)        // movie with no copies -> "Not owned yet."
```

Replace `TestInlineCopySaveUpdatesSeasonTable` with
`TestInlineCopySaveReturnsRow` (HX save returns a `<tr` containing the new
format, and no `hx-swap-oob`).

- [ ] **Step 2–4:** fail, implement, `just generate && just test && just lint`,
  check by eye (Downton with a gap and two owners; a movie) in light and
  dark.

- [ ] **Step 5: Commit**

```bash
git add internal/web
git commit -m "web: one copies table and a dashed wishlist"
```

---

### Task 6: Add forms and wishlist pages

**Files:**
- Create: `internal/web/add.go`, `internal/web/add.templ`,
  `internal/web/wishlist.go`
- Modify: `internal/web/item_edit.go` (move create logic to add.go),
  `internal/web/copies.go`, `internal/web/server.go`,
  `internal/kind/tv/form.go`, `internal/kind/tv/form.templ`,
  `internal/kind/disc/form.templ`
- Test: `internal/web/add_test.go`

**Interfaces:**
- Consumes: `ParseWants`, `AddWant`, `UpdateWant`, `DeleteWant`,
  `GetWant` (Task 1); `addURL` (Task 4); components (Task 3).
- Produces routes:
  - `GET /items/new?to=collection|wishlist&kind=&title=`, `POST /items`
    (form field `to` decides: collection creates the item plus one copy;
    wishlist creates the item plus `ParseWants` entries)
  - `GET /items/{id}/copies/new?season=`, `POST /items/{id}/copies`
  - `GET /items/{id}/wishlist/new?season=`, `POST /items/{id}/wishlist`
  - `GET /wishlist/{id}/edit`, `POST /wishlist/{id}`,
    `POST /wishlist/{id}/delete` (confirm flow as copies, Task 7 styles it)
  - remove `POST /items/{id}/want`

Add form per spec: heading names the destination; switch line ("Don't have
it? Add to the wishlist instead" / "Already have it? Add to the collection
instead"); `.segmented` kind links (`aria-current="page"` on the current
kind); item panel named for the kind; "Your copy" panel (collection) or
dashed "Looking for" panel (wishlist: Note, then TV "Seasons"); stacked
buttons "Add to collection"/"Add to wishlist" and Cancel (to `/`).

TV wish fields: on add pages a "Seasons" text input (`want_seasons`,
placeholder "All, or e.g. 1-3"); on the edit page a single "Season" number
input (also `want_seasons`) — `WantFields` takes the existing details, so
it renders "Season" when given a `{"season":N}` and "Seasons" otherwise.
The edit handler rejects `ParseWants` results with more than one entry as
`want_details: "edit one season at a time"`.

The add-copy page shows "Add a copy of <title>" with the copy fields (Owner
select defaulting to the viewer's household, Format, the kind's fields with
`season` pre-filled from the query). The add-wish page shows "Add <title>
to the wishlist" with the Looking for panel, pre-filled season.

- [ ] **Step 1: Write failing tests**

```go
func TestAddFormDestination(t *testing.T)
//   GET /items/new -> "Add to collection" heading and "Your copy";
//   GET /items/new?to=wishlist -> "Add to wishlist" heading, dashed
//   "Looking for", no "Your copy"
func TestAddFormKeepsTitleAcrossLinks(t *testing.T)
//   GET /items/new?title=Rock+%26+Roll+%22Live%22 -> title input value is
//   `Rock &amp; Roll &#34;Live&#34;`; the TV kind link and the switch link
//   both carry title=Rock+%26+Roll+%22Live%22
func TestAddToWishlistCreatesEntries(t *testing.T)
//   POST /items to=wishlist kind=tv title=X want_seasons="1-2" note=Blu-ray
//   -> item with 0 copies and 2 wishes, both note "Blu-ray"
func TestAddCopyPagePrefillsSeason(t *testing.T)   // GET /items/1/copies/new?season=2 -> season input value="2"
func TestEditWishRejectsSeveralSeasons(t *testing.T)
//   POST /wishlist/{id} want_seasons=4-5 -> 422 and the message beside the field
func TestDeleteWish(t *testing.T)                   // confirm=yes -> wish gone, redirect to item
```

Move or delete the old add-form tests in `edit_test.go` that the new form
replaces (`TestAddWantedItem`, `TestSetAndRemoveWant`); keep the field-error
tests passing against the new markup.

- [ ] **Step 2–4:** fail, implement, `just generate && just test && just lint`,
  then walk the flows at 375px: search "the rockford files" → Add to
  wishlist → TV → seasons "1-3" → item page shows three dashed rows.

- [ ] **Step 5: Commit**

```bash
git add internal
git commit -m "web: add forms that know their destination"
```

---

### Task 7: Edit, household, and delete pages

**Files:**
- Create: `internal/web/delete.templ`
- Modify: `internal/web/item_edit.go`, `internal/web/items.templ`,
  `internal/web/household.templ`, `internal/web/copies.go`,
  `internal/web/wishlist.go`, `internal/web/server.go`
- Test: `internal/web/edit_test.go`, `internal/web/web_test.go`

**Interfaces:**
- Produces routes: `GET /items/{id}/delete`, `GET /copies/{id}/delete`,
  `GET /wishlist/{id}/delete` render the confirm page; the POST routes
  delete when `confirm=yes` and otherwise also render it.

Delete page: "Delete <title>?" `h1`; `.panel.danger` headed "This deletes"
with a list: the item line ("Rocky IV (Movie, 1985)"), copies ("2 copies:
Blu-ray (yours), DVD (Dan)"), and wishlist entries; for a copy, just that
copy; for a wish, just that wish. Stacked buttons: red "Delete <title>" /
"Delete this copy" / "Remove from wishlist", then Cancel back to the item.
Edit item: item panel only, "Edit <title>", "Save changes" and Cancel.
Household: "Which household are you in?", "Join" panel listing households
as buttons styled as rows, "Or start one" panel.

- [ ] **Step 1: Write failing tests**

```go
func TestDeletePageListsWhatGoes(t *testing.T)
//   item with copies Blu-ray (yours) and DVD (Dan) and one wish ->
//   GET /items/{id}/delete has `class="panel danger"`, "Blu-ray (yours)",
//   "DVD (Dan)", and a button "Delete Rocky IV"; nothing deleted yet
func TestEditItemButton(t *testing.T)   // edit page has a "Save changes" button
```

Update `TestDeleteItemNeedsConfirm` for the new text.

- [ ] **Step 2–4:** fail, implement, `just generate && just test && just lint`,
  check each page by eye in light and dark.

- [ ] **Step 5: Commit**

```bash
git add internal/web
git commit -m "web: restyle edit, household, and delete"
```

---

### Task 8: Wording sweep and docs

**Files:**
- Modify: any template or Go string still saying "want"/"wanted" to a
  person; `README.md`; `docs/style.md` if earlier tasks added rules;
  `docs/superpowers/specs/2026-12-09-magpie-design.md` (Web and htmx
  section: season table and wish model now described by the design-pass
  spec; add a one-line pointer)

- [ ] **Step 1: Find leftovers**

Run: `grep -rniE "\bwant(ed|s)?\b" internal/web internal/kind --include=*.templ`
and the same over `*.go` string literals.
Expected after fixes: only Go identifiers and the `want_*` form field names.

- [ ] **Step 2: Full check**

Run: `just generate && just test && just lint && just build`
Expected: PASS. Then walk every screen from `everything-dark.html` at
375px in light and dark and compare.

- [ ] **Step 3: Commit**

```bash
git add -A internal README.md docs
git commit -m "docs: wishlist wording and design pass notes"
```
