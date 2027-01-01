# Catalog Workflows Implementation Plan

Or: The Handlers Will Be Light, and the Service Will Do the Heavy Lifting

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans, for **one task per session**. Start with [Picking up a task](#picking-up-a-task). Steps use checkbox (`- [ ]`) syntax for tracking.

## Status

| # | Task | Needs | Status |
| --- | --- | --- | --- |
| 1 | [Typed matches and kind details](#task-1-typed-matches-and-kind-details) | - | Done |
| 2 | [Adding and undo](#task-2-adding-and-undo) | 1 | Done |
| 3 | [Search and lookups](#task-3-search-and-lookups) | 2 | Done |
| 4 | [Tools](#task-4-tools) | 1 | Done |
| 5 | [One place for htmx responses](#task-5-one-place-for-htmx-responses) | 3, 4 | Done |
| - | Review of all the tasks | 5 | Done |

## Picking up a task

Kaleb may clear the session between tasks, so this page has to hold everything the next one needs.

1. Work on `main`. Run `git status` and `git log --oneline 5478f93..`, and check that they agree with the table. If they don't, trust git and fix the table.
2. Take the task that's "In progress", or else the first one that isn't started and whose needs are done. Set it to "In progress".
3. Read from here through [Files](#files), then that task, and the **Notes** of the tasks before it. The shelved API and single-page app documents aren't needed.
4. Run `just test` before changing anything. It should pass.
5. Read the code the task lists. Names and signatures in the plan were right on 2026-12-31, at `1581e5d`. Where earlier tasks changed them, the code and the notes win.
6. Do the steps in order, and tick each one as it's done.
7. Fill in the task's **Notes**: names or signatures that differ from the plan, decisions the next task needs to know, and anything left undone. Write "None" if there's nothing.
8. Set the status to "Done", and include this file in the task's commit. Then stop and tell Kaleb. Don't start the next task unless he asks.

**Stopping partway:** leave the status as "In progress", and say in the notes what's finished, what isn't, and what to do next. Commit only if it builds and passes.

**Stop and ask Kaleb** if an existing page test needs a different expectation, if something a person can see would change, or if a later task's interface has to change in a way its notes can't explain.

**The review**, after Task 5, is one fresh look at everything in `git diff 5478f93`, the commit before Task 1, checked against the constraints and Review Focus below.

## Goal

Everything magpie can do is a typed call on `catalog.Service`, so a handler only reads the request, makes the call, and picks a view.

**Architecture:** Today `internal/web` holds whole workflows: adding, undo, search ordering, lookups, and the rules behind the tools. They move into `internal/catalog`. Handlers, `magpie admin`, and any later API or command-line client all call the same service. The service returns facts, and each caller words them.

**Tech Stack:** Go, SQLite with sqlc, templ, htmx. Nothing new.

**Spec:** None. This came out of reviewing the [API and single-page app roadmap](2026-12-30-api-and-spa-roadmap.md), which is shelved.

## Who does what

| Part | Where | Job |
| --- | --- | --- |
| Glue | `internal/web` handlers, `cmd/magpie` commands | read the request, make one call, pick a view |
| Controller | `catalog.Service` | workflows, access, transactions |
| Model | `catalog` types, `internal/kind/*`, `internal/store` | data, and rules about one kind of thing |
| View | templ files, command output | wording, links, focus |

**The test for every task:** could a command-line client do this without importing `internal/web` or building a `url.Values`?

## Global Constraints

- Nothing a person can see changes: same pages, words, addresses, and status codes. The one exception is in Task 3.
- Existing tests in `internal/web` keep their expectations. Only their setup code may change.
- `internal/catalog` and `internal/importer` don't import `net/url`, `net/http`, or templ. Kind packages still render and parse their own form fields, for `internal/web` only.
- The service returns data and typed errors, never links, page messages, or what to focus. The text in `SummaryPart` and `ValidationError` stays.
- Every new `Service` method goes through the existing access checks: reads through `visible`, writes through `editable` or `editableItem`.
- No new dependencies, no schema changes, and no changes to `flake.nix`.
- Use `just generate`, `just test`, and `just lint`.
- Work on `main`. Every commit builds and passes. Kaleb pushes and deploys.

## Review Focus

1. **Save tapped twice on a slow connection**: one copy, and both taps reach the same confirmation. (Task 2)
2. **Undo after magpie restarts**: "expired", as today, and nothing changes. (Task 2)
3. **A title someone else added while the page was open**: the copy goes on their item, whose details stay as they are. (Task 2)
4. **Someone who isn't a member making any new write call**: `ErrNotFound`, and nothing saved. (Tasks 2 and 4)
5. **The database failing during a lookup**: an error page, not "TMDB didn't answer". (Task 3)

## Files

| File in `internal/catalog` | Holds |
| --- | --- |
| `add.go` (new) | `Add`, `UndoAdd`, `KeepWishes`, `Receipt`; also `Save`, `Undo`, and `StartFormat`, from `service.go` |
| `receipts.go` (new) | the in-memory record of recent adds, from `internal/web` |
| `browse.go` (new) | `Browse`; also `Search`, from `service.go` |
| `lookup.go` | also `FindMatches` and `FetchMatch` |
| `tools.go` (new) | copies to rip, missing seasons, duplicates |
| `upgrades.go` | also the suggestions themselves |

`service.go` is about 1,000 lines today, and keeps the basic reads and writes.

---

### Task 1: Typed matches and kind details

Provider matches carry form fields, and the spreadsheet import fills in pretend web forms to reuse the kinds' parsers.

**Files:**
- Modify: `internal/catalog/{kind,lookup}.go`, `internal/kind/{disc,movie,music,other,tv}/*.go`, `internal/importer/sheet.go`, `internal/web/{add,seasons,upgrades}.go`, `cmd/magpie/admin_import.go`
- Test: `internal/kind/{movie,music,tv}/lookup_test.go`, `internal/kind/{music,other,tv}/*_test.go`, `internal/importer/sheet_test.go`

**Interfaces:**
- Produces:

```go
// Match loses Values and gains:
Year    *int64
Details json.RawMessage // the new item's, as its kind stores them

// catalog.Kind gains:
// CopyDetails is a new copy's details. season is 0 when not seasonal.
CopyDetails(season int, ripped bool) (json.RawMessage, error)
// WantDetails is a new wish's details. Season 0 is the whole item.
WantDetails(season int) (json.RawMessage, error)

// Seasons lists the seasons an item's details give it, or nil.
func Seasons(kind Kind, item Item) []int
```

- `importer.Kind` and `Sheet.Kinds` are gone. The importer takes a `*catalog.Registry` as `Sheet.Registry`.

- [x] **Step 1: Write the failing tests**

```go
// tv lookup: fetching a show with 3 seasons, first aired in 1999
assert.Equal(t, int64(1999), *m.Year)
assert.Equal(t, `{"seasons":[1,2,3]}`, string(m.Details))
// tv lookup: no season count, or one over maxSeason
assert.Equal(t, `{"seasons":[]}`, string(m.Details))
// music lookup
assert.Equal(t, `{"artist":"Benny Goodman"}`, string(m.Details))
// movie lookup without a release date
assert.Zero(t, m.Year)

// TestCopyDetails, per kind
tv.CopyDetails(2, true)    // {"season":2,"ripped":true}
tv.CopyDetails(0, false)   // *ValidationError on "details"
movie.CopyDetails(0, true) // {"ripped":true}
other.CopyDetails(0, true) // {}
// TestWantDetails
tv.WantDetails(0) // {}
tv.WantDetails(3) // {"season":3}
```

- [x] **Step 2: Run** `go test ./internal/kind/...`. Expected: compile errors for `Year` and `CopyDetails`.
- [x] **Step 3: Implement.** In each kind, `ParseCopy` and `ParseWants` read the form and then call `CopyDetails` and `WantDetails`, so there's one way to build them. `Seasons` reads `kind.Groups(item, nil, nil)`, as `seasonTiles` does.
- [x] **Step 4: Move the callers over.** `itemFormData.prefill`, `setupData.copies`, `setupData.wants`, and `reviewUpgrade` stop building `url.Values` for kinds. The importer uses `Match.Year`, `Kind.Byline(details)` for the artist, `Seasons` for a show's seasons, and `CopyDetails`.
- [x] **Step 5: Check.** `just test && just lint` passes, and `grep -rn '"net/url"' internal/catalog internal/importer --include='*.go'` finds nothing.
- [x] **Step 6: Commit** `catalog: give matches typed details`

**Notes:**

- Extra: `catalog.YearNumber(date) *int64` turns a provider's date into `Match.Year`. `catalog.Year` is still there, for `Meta`.
- `Match.Details` from a search has no seasons for a show; only `Fetch` knows how many there are.
- `CopyDetails` and `WantDetails` return a `*ValidationError` on `details` for a season that's out of range. Kinds without seasons ignore `season`.
- The importer reads "every season" from the match's details, not the item's, since a show added by hand may not list any.
- If TMDB gives a show more than 500 seasons, the import now treats the count as unknown, as the site does. It used to stop with "the number of seasons isn't valid".
- `setupData.copies` and `setupData.wants` still leave `Details` empty for kinds without seasons, and the service fills in the default. Task 2 replaces both.

---

### Task 2: Adding and undo

`saveSetup` decides which item to add to, spots duplicates, turns seasons into copies, saves once per key, and remembers the save. All of that becomes one call.

**Files:**
- Create: `internal/catalog/add.go`, `internal/catalog/receipts.go`, `internal/catalog/add_test.go`
- Modify: `internal/catalog/{service,collections}.go`, `internal/web/{setup,seasons,search,server,forms}.go`, `internal/web/setup.templ`
- Delete: `internal/web/receipts.go`

**Interfaces:**
- Consumes: `CopyDetails`, `WantDetails`, and `Seasons` from Task 1.
- Produces:

```go
type AddAs int

const (
	AddCopy AddAs = iota + 1
	AddWish
)

// AddInput is a copy or wish to add, or one for each of Seasons.
type AddInput struct {
	Key          string // adding again with the same key does nothing; "" always adds
	As           AddAs
	ItemID       int64     // the item to add to, or 0 for the one Item describes
	Item         ItemInput
	Format       string
	Note         string
	Seasons      []int
	SeparateFrom int64 // a DuplicateError's item that this really isn't
}

// Receipt is what an Add did, for confirming or undoing it.
type Receipt struct {
	Key         string
	Input       AddInput
	Saved       Saved
	KeptWishes  bool
	Undone      bool
}

// DuplicateError is returned when a title without a match is probably Item.
type DuplicateError struct{ Item Item }

func (s *Service) Add(ctx context.Context, in AddInput) (Receipt, error)
func (s *Service) Receipt(key string) (Receipt, bool)
func (s *Service) UndoAdd(ctx context.Context, key string) (Receipt, error)
func (s *Service) KeepWishes(ctx context.Context, key string) (Receipt, error)

// CheckSeasons reports a problem with the seasons chosen for item.
func CheckSeasons(kind Kind, item Item, seasons []int) error
```

Rules that `Add` takes over, in the order it applies them:

1. A key with a receipt that isn't undone returns that receipt.
2. If an item in the collection already holds `Item.External`, add to that one and leave its details alone.
3. A seasonal kind needs seasons. The messages are today's: "Enter the number of seasons." on `details`, and "Pick a season first." and "Season 9 isn't one of this show's seasons." on `seasons`.
4. A new title without a match gets today's `namesake` check, unless `SeparateFrom` is that item.
5. Wishing for every season of a show saves one wish for the whole show.

Receipts stay in memory for an hour and belong to the user who made them. `UndoAdd` and `KeepWishes` return `ErrNotFound` for a missing, expired, undone, or someone else's receipt.

- [x] **Step 1: Write the failing tests** in `add_test.go`

```go
TestAddOncePerKey             // 10 goroutines, one key: 1 copy, 10 equal receipts
TestAddAgainAfterUndo         // the same key after UndoAdd adds again
TestAddUsesItemWithMatch      // rule 2: Saved.Created is false, and the title is unchanged
TestAddDuplicate              // errors.As *DuplicateError; with SeparateFrom it saves
TestAddDuplicateOtherYear     // the same title with a different year saves
TestAddSeasons                // {1,3} makes two copies
TestAddWishForEverySeason     // all 3 seasons: one wish, details {}
TestAddSeasonsRejects         // the three messages in rule 3, each with its field
TestAddNotMember              // ErrNotFound, and no items or copies
TestUndoAddRemovesNewItem
TestUndoAddNotYours           // another user's key: ErrNotFound, and the copy stays
TestUndoAddAfterRestart       // a new Service on the same database: ErrNotFound
TestKeepWishes                // Cleared is empty, KeptWishes is true, the wish is back
```

- [x] **Step 2: Run** `go test ./internal/catalog/ -run 'Add|KeepWishes'`. Expected: FAIL, `svc.Add undefined`.
- [x] **Step 3: Implement the service.** `receipts` is a pointer made in `NewService`, so every copy of the service shares it. `For` and `WithTx` list the fields they copy, which would lose it. Change both to copy the struct: `c := *s`. Hold the lock for the whole `Add`, as `receipts.save` does today.
- [x] **Step 4: Run** the command from Step 2. Expected: PASS.
- [x] **Step 5: Move `setup.go` over.** `saveSetup` reads the form into an `AddInput`, calls `Add`, and then shows the form again or redirects. `receiptID` stays in `web` and makes the key. If the form itself has errors, such as a bad year, call `CheckSeasons` too, so both still show at once. The page after an undo is filled in from `Receipt.Input` instead of the saved form.
- [x] **Step 6: Check.** `just test && just lint` passes, and `internal/web` no longer calls `Save` or `Undo`.
- [x] **Step 7: Commit** `catalog: add and undo in one call`

**Notes:**

- `CheckSeasons` takes an `ItemView`, not an `Item`. The season picker also offers seasons a show has copies or wishes of but doesn't list, and only the view knows those. It returns nil for kinds without seasons.
- `Add` does everything in one transaction, including the duplicate check.
- `Add`, `UndoAdd`, and `KeepWishes` fail on a service from `WithTx`, since a receipt would outlive a rollback. Use `Save` and `Undo` there.
- An `Add` without a key still gets a receipt, under a key in `Receipt.Key`. `Receipt.Input` is what the caller passed.
- `Service.Receipt` returns undone receipts too, since the page after an undo needs them. Callers check `Undone`.
- In `web`, `fillSetup` builds the setup page from an `AddInput`, for both a submitted form and an undone one. It still looks for an item holding the match, so the page shows that item; `Add` makes its own check.
- `web`'s `receipt` is now a `catalog.Receipt` plus what its wording needs. `savedReceipt` finds the one a page confirms.

---

### Task 3: Search and lookups

**Files:**
- Create: `internal/catalog/browse.go`, `internal/catalog/browse_test.go`, `internal/catalog/lookup_test.go`
- Modify: `internal/catalog/{lookup,service}.go`, `internal/web/{search,match,lookup,item_edit,items,setup,server}.go`, `internal/web/web_test.go` (setup only), `cmd/magpie/serve.go`

**Interfaces:**
- Produces:

```go
const PageSize = 50 // how many items Browse lists without text, unless Limit says

// Results is one page of a search.
type Results struct {
	Items      []ItemView
	Total      int  // without text: how many there are in all
	More       bool // more matched than Items holds
	Hidden     []ItemView // text matches the filters left out, at most 10
	MoreHidden bool
}

func (s *Service) Browse(ctx context.Context, q SearchQuery) (Results, error)

// Found is a match, and the collection's item that already holds it.
type Found struct {
	Match Match
	Item  *ItemView
}

// ProviderError means a provider didn't answer.
type ProviderError struct {
	Provider string // its label
	Err      error
}

func (s *Service) WithLookups(lookups map[string]Lookup) *Service // by kind
func (s *Service) Lookup(kind string) (Lookup, bool)
func (s *Service) FindMatches(ctx context.Context, collectionID int64, text string) ([]Found, error)
func (s *Service) FetchMatch(ctx context.Context, collectionID int64, ref string) (Found, error)
func LooksLikeLink(s string) bool
```

- `web.Config.Lookups` is gone. `serve.go` and the web tests call `WithLookups`.
- `Search` stays for the importer.

- [x] **Step 1: Write the failing tests**

```go
TestBrowseOrder        // exact titles first, then by sort title
TestBrowsePages        // 60 items: 50 listed, Total 60, More true; Limit 100: all 60
TestBrowseHidden       // text and a filter: the others are in Hidden; 12 of them: 10 and MoreHidden
TestBrowseNothingHidden // text without filters, or filters without text: Hidden is empty
TestFindMatchesMarksItems // only items in that collection
TestFindMatchesLink    // a link gives one match; one for another site is ErrWrongRef
TestFindMatchesProviderDown // errors.As *ProviderError
TestFindMatchesDatabaseError // closed database: not a *ProviderError
```

- [x] **Step 2: Run** `go test ./internal/catalog/ -run 'Browse|Matches'`. Expected: FAIL, undefined methods.
- [x] **Step 3: Implement**, moving `searchViews`, the limits, `lookup`, `matchRows`, and the 10 second timeout out of `web`. `ErrNotFound` and `ErrWrongRef` from a provider pass through as they are.
- [x] **Step 4: Move the handlers over.** `lookupMessage` and `hiddenReason` stay in `web`, since they're wording. `readLink` uses `FetchMatch`.
- [x] **Step 5: Check.** `just test && just lint` passes, and nothing in `internal/web` calls `Lookup.Search` or `Lookup.Fetch`.
- [x] **Step 6: Commit** `catalog: search and look up titles in one call`

**The exception to "nothing changes":** today, if the database fails while checking whether a picked match is already in the catalog, the page logs it and carries on. Now it's an error page.

**Notes:**

- Extra: `catalog.ErrNoLookup`, for a collection whose kind has no provider. `web` checks `Lookup` first, except when the setup page gets a `pick`, where it carries on without a match as before.
- `SearchQuery.Limit` caps `Browse` with text too, and is `PageSize` when it's 0. `web` passes `?limit=` only without text, as before.
- `FindMatches` and `FetchMatch` need only a collection the user can see. They save nothing.
- `web` reads lookups from `cfg.Catalog.Lookup`. `lookupMessage` also returns whether the error was about the lookup at all; if not, it's an error page.
- Changing an item's link now also fails with an error page if the database does, since `FetchMatch` checks for an item holding it.

---

### Task 4: Tools

**Files:**
- Create: `internal/catalog/tools.go`, `internal/catalog/tools_test.go`
- Modify: `internal/catalog/upgrades.go`, `internal/web/{rip_needed,missing_seasons,duplicates,upgrades,toollist,seasons}.go`
- Delete: `internal/web/groups.go`, whose `wishesForAll` moves to `tools.go`

**Interfaces:**
- Consumes: `WantDetails` from Task 1.
- Produces:

```go
// OwnedCopy is a copy with its item. Season is 0 when not seasonal.
type OwnedCopy struct {
	Item   Item
	Season int
	Copy   Copy
	Ripped bool
}
type MissingSeasons struct {
	Item    Item
	Seasons []int
}
// Duplicate is an item, or one season, with more than one copy.
type Duplicate struct {
	Item       Item
	Season     int
	Copies     []Copy
	SameFormat bool
}
type UpgradeSuggestion struct {
	Item      Item
	Season    int
	Owned     []string // formats
	Suggested string
	Wanted    bool
	Dismissed bool
}
var ErrNotSuggested = errors.New("upgrade is no longer suggested")

// keep is a copy to list even if it's ripped, or 0. collectionID 0 is all of the user's.
func (s *Service) CopiesToRip(ctx context.Context, collectionID, keep int64) ([]OwnedCopy, error)
func (s *Service) OwnedCopy(ctx context.Context, copyID int64) (OwnedCopy, error)
func (s *Service) MissingSeasons(ctx context.Context) ([]MissingSeasons, error)
func (s *Service) Duplicates(ctx context.Context) ([]Duplicate, error)
// Upgrades includes the wanted and dismissed ones.
func (s *Service) Upgrades(ctx context.Context) ([]UpgradeSuggestion, error)
func (s *Service) UpgradeSuggestion(ctx context.Context, u Upgrade) (UpgradeSuggestion, error)
func (s *Service) WishForUpgrade(ctx context.Context, u Upgrade, format, note string) (Want, error)
```

- [x] **Step 1: Write the failing tests** in `tools_test.go`

```go
TestCopiesToRip         // unripped only, and keep's copy; never Other; only your collections
TestMissingSeasons      // none owned, or a wish for the whole show: not listed
TestDuplicates          // DVD+DVD is SameFormat, DVD+Blu-ray isn't; seasons count separately
TestUpgrades            // DVD only: Blu-ray suggested; DVD and Blu-ray: not listed
TestUpgradesWantedAndDismissed // listed, with their flags set
TestWishForUpgrade      // the wish is for that season only
TestWishForUpgradeGone  // already wanted, or upgraded since: ErrNotSuggested, no second wish
TestWishForUpgradeNotMember // ErrNotFound
```

- [x] **Step 2: Run** `go test ./internal/catalog/ -run 'Rip|Missing|Duplicates|Upgrade'`. Expected: FAIL, undefined methods.
- [x] **Step 3: Implement.** `WishForUpgrade` checks the suggestion and adds the wish in one transaction.
- [x] **Step 4: Move the pages over.** The candidate types keep only what a row shows. Text such as "2 × DVD" and "Season 3 · You own DVD" stays in `web`.
- [x] **Step 5: Check.** `just test && just lint` passes, and `internal/web` doesn't call `Kind.WorthUpgrading` or `DismissedUpgrades`.
- [x] **Step 6: Commit** `catalog: move the tools' rules out of web`

**Notes:**

- `WishesForAll` is exported, since the season picker in `web` uses it too.
- `UpgradeSuggestion.Open` says whether an upgrade is neither wanted nor dismissed. `WishForUpgrade` refuses one that isn't open, so a dismissed one is `ErrNotSuggested` too.
- `OwnedCopy` is `ErrNotFound` for a kind that doesn't track ripping, which keeps the rip page's 404.
- For an operator, a service without `For`, the lists cover every collection.
- `web` keeps `eachItem` for the wishlist page only.
- If an upgrade changes between loading it and wishing for it, `reviewUpgrade` shows its row as it is now.

---

### Task 5: One place for htmx responses

About 20 places in the handlers check for an htmx request, and each sets its own `Vary` header.

**Files:**
- Modify: `internal/web/{server,add,copies,items,match,rip_needed,search,toollist,upgrades,wishlist}.go`
- Test: `internal/web/web_test.go`

**Interfaces:**
- Produces, in `server.go`:

```go
// respond renders part for htmx, or the whole page. page is only called when it's needed.
func (s *server) respond(w http.ResponseWriter, r *http.Request, status int, part templ.Component, page func() templ.Component)
// saved renders part for htmx, or redirects to next.
func (s *server) saved(w http.ResponseWriter, r *http.Request, part templ.Component, next string)
```

- htmx ignores a 422 unless told otherwise, so `respond` sends parts as 200 and uses `status` only for whole pages, as `copyFormError` does today.
- Going back in the browser always gets the whole page, as `isFragment` does today.

- [x] **Step 1: Write the failing test** `TestPartialResponses`: for `/`, `/items/{id}`, `/items/new`, `/copies/{id}/edit`, and `/wishlist/{id}/edit`, a plain request and one with `HX-History-Restore-Request` have `<html`, one with only `HX-Request` doesn't, and all three have `Vary: HX-Request, HX-History-Restore-Request`.
- [x] **Step 2: Run** `go test ./internal/web/ -run TestPartialResponses`. Expected: FAIL on the `Vary` header for `/`.
- [x] **Step 3: Implement** both helpers, and use them everywhere.
- [x] **Step 4: Check.** `just test && just lint` passes. `isFragment` is called only by the helpers, `askCollection`, and the two handlers that read `close`. `isHTMX` is gone.
- [x] **Step 5: Try it** with `just run`, at phone width: search, go back to a search, add and undo a movie and a season, edit a copy in place, mark one ripped, and dismiss an upgrade.
- [x] **Step 6: Commit** `web: choose between pages and parts in one place`

**Notes:**

- `Vary` is sent as two values, not one joined string. They mean the same, and `TestHistoryRestoreGetsFullPage` expects the first to be `HX-Request`.
- Going back to an add or edit form for a copy or wish now gets the whole page, where it used to get only the part.
- `saved` replaces `respondRow`. `savedCollection` and `openEditor` replace `renderSavedCollection` and `renderEditor`.
- `saved` and `respond` take a finished part, so a save without scripts reloads the item before redirecting, and the item page loads its provider matches even when htmx only wants the tables.
- Step 5 was done in headless Firefox at 390 × 844 against a scratch database. Adding was by hand, without a TMDB match.

## Not in this plan

- **Editing copies and wishes.** It's the most tangled part of the htmx code. Once the rest is clean, decide between using the full pages that already exist and sharing one in-place flow.
- **An API or command-line client.** This makes either one easier, and needs neither.
- **Splitting `catalog` into packages.** Separate files are enough for now.
