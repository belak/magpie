# Collections Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace households with single-kind collections that own their items, in the current templ app.

**Architecture:** One SQL migration rebuilds the tables. `catalog.Service` is bound to a user with `For(userID)`, and checks visibility and membership itself, so handlers pass no owner. Pages take a collection where they took a kind or household.

**Tech Stack:** Go, SQLite (`ncruces/go-sqlite3`, FTS5), sqlc, templ, htmx.

**Spec:** [docs/superpowers/specs/2026-12-31-collections-design.md](../specs/2026-12-31-collections-design.md)

## Global Constraints

- Work on `main`, as Kaleb asked. No pushes, deploys, or changes to the server. `main` can't be pushed until Task 8 is done and squashed.
- Never change `dev/magpie.db` or `import/`. Try things on copies in a temporary directory.
- No new dependencies. Don't touch `flake.nix`.
- Use `just generate`, `just test`, and `just lint`. After editing `.sql` or `.templ`, run `just generate` and keep the generated code.
- A collection has one kind, which can't change. Names are unique, ignoring case.
- Everyone signed in sees every collection. Only members change anything in one; anyone else gets a 404.
- Every read goes through the one method that answers "which collections can this person see?"
- IDs of items, copies, and wishes don't change in the migration.
- People see "wishlist", never "want". No user-facing text says "household".
- Interface text follows `docs/style.md`: plain, short, no exclamation marks.
- Creating, renaming, or sharing collections on the site, starter collections, combining the same title across collections, and private collections are out of scope.

## Review Focus

1. **A setup page left open across the deploy** submits `kind=movie` and no collection: refuse it, never guess a collection. (Task 5)
2. **A crafted save naming someone else's item or collection**: 404 and nothing saved. (Task 5)
3. **The same movie in two of your own collections**: adding a copy in one leaves the other's wish alone. (Task 2)
4. **Someone in no collections**: home lists everyone's items rather than a blank page, and tools are empty rather than showing other people's. (Tasks 4 and 6)
5. **Undo after losing membership**: changes nothing and says the save can't be undone. (Task 5)

## Order and commits

`internal/store`, `internal/catalog`, `internal/importer`, and `internal/web` each stop compiling until their own task is done, so Tasks 1-4 check only their packages. `just test` covers everything again from Task 7. The design documents are committed first, on their own, as `docs: design collections`. Then commit after each task, locally. After Task 8, squash those into one commit, `collections: replace households`, so that every commit pushed to `main` builds: `git reset --soft` to the `docs: design collections` commit, then commit again.

**Picking this up in a new session:** read the spec and this plan, then `git log` and the checkboxes for where things stand. Tick each step as it's done. Kaleb chose to run it in one session, without a subagent per task, and with one fresh reviewer over the whole change after Task 8.

---

### Task 1: Schema and queries

**Files:**
- Create: `internal/store/migrations/0011_collections.sql`
- Create: `internal/store/queries/collections.sql`
- Delete: `internal/store/queries/households.sql`, `internal/store/db/households.sql.go`
- Modify: `internal/store/queries/{copies,wants,items,users,external_ids,dismissed_upgrades}.sql`, `internal/store/search.go`
- Test: `internal/store/store_test.go`, `internal/store/search_test.go`

**Interfaces:**
- Produces, in `store`:

```go
// SearchFilter: Kind and HouseholdID are gone. Both lists fail closed: nil
// or empty matches nothing.
type SearchFilter struct {
	Text     string
	Visible  []int64 // collections the viewer can see; always applies
	In       []int64 // the chosen ones; inverted by Hidden, along with Show
	Show     string
	Hidden   bool
	Upgrades map[string][]string
	Limit    int
}
```

- Produces, in `db` (sqlc):
  - `CreateCollection(name, kind)`, `GetCollection(id)`, `RenameCollection(name, id)` (rows affected)
  - `ListCollections(userID)`: `id`, `name`, `kind`, `is_member`, by name; user 0 is a member of none
  - `AddMember(collectionID, userID)` (does nothing if already one), `RemoveMember` (rows affected), `ListMembers(collectionID)`: users by ID
  - `MoveItem(collectionID, id)` (rows affected)
  - `CreateItem` and `AddExternalID` gain `collection_id`; `ItemByExternalID` and `ItemIDsByExternalIDs` filter by it
  - `LastFormat(collectionID)` replaces household and kind
  - `CreateCopy`, `CreateWant`, `UpdateCopy`, `UpdateWant`, `DeleteCopy`, `DeleteWant`, and the dismissed upgrade queries lose `household_id`
  - Gone: every `Move*` and `Transfer*` query, `SetUserHousehold`, and `GetUser` if nothing uses it

- [x] **Step 1: Write the failing migration tests** in `store_test.go`

Add a helper, `openBefore(t, path, version string) *sql.DB`, that opens a database with only the migrations named before `version`, and use it in the two existing migration tests. Those two also open the finished database with migrations before `"0011"`, since they test older schemas; query with plain SQL there, because sqlc's code expects the new one.

`TestMigrationCollections` starts at `"0011"` with:

- household 1 "Home" with users 1 and 2, and an empty household 2 with user 3
- items 10 (movie, with a copy), 20 (tv, a copy with `{"season":2}` and a wish), 30 (music, a wish), 40 (movie, nothing)
- a provider ID on item 10, a dismissed upgrade on item 20, format and note text on the copies and wishes, and search text for item 10

```go
assert.Equal(t, []string{"Movies|movie", "Music|music", "TV|tv"},
	list(`SELECT name || '|' || kind FROM collections ORDER BY name`))
assert.Equal(t, []string{"10|Movies", "20|TV", "30|Music", "40|Movies"},
	list(`SELECT i.id || '|' || c.name FROM items i JOIN collections c ON c.id = i.collection_id ORDER BY i.id`))
assert.Equal(t, []string{"1|3", "2|3"},
	list(`SELECT user_id || '|' || count(*) FROM collection_members GROUP BY user_id ORDER BY user_id`))
assert.Equal(t, []string{"3"}, list(`SELECT count(*) FROM users`))
assert.Equal(t, copiesBefore, list(copiesQuery)) // id, item_id, format, notes, details, both dates
assert.Equal(t, wantsBefore, list(wantsQuery))   // id, item_id, format, note, details, created_at
assert.Equal(t, []string{"10|Movies|tmdb|movie/1"}, list(externalIDsWithCollectionName))
assert.Equal(t, []string{"20|2"}, list(`SELECT item_id || '|' || season FROM dismissed_upgrades`))
assert.Equal(t, []string{"10"}, list(`SELECT rowid FROM items_fts`))
assert.Equal(t, []string{}, list(`SELECT "table" FROM pragma_foreign_key_check`))
```

`TestMigrationCollectionsRefusesTwoHouseholds`, once with the second household owning a copy, once a wish, and once a dismissed upgrade:

```go
_, err := store.Open(ctx, path)
assert.Error(t, err)
// Reopened with migrations before 0011:
assert.Equal(t, before, list(`SELECT id || '|' || household_id FROM copies ORDER BY id`))
assert.Equal(t, []string{"0"}, list(`SELECT count(*) FROM sqlite_master WHERE name = 'collections'`))
```

`TestCollectionSchema`, on a new database:

- an item whose kind isn't its collection's fails
- collections named "Movies" and "movies" together fail
- one provider ID can be in two collections, but not twice in one
- `MoveItem` to another movie collection takes the provider ID's `collection_id` along

Delete `TestCollectionMutationsRequireMatchingHousehold`; Task 2 covers membership.

- [x] **Step 2: Run them to see them fail**

Run: `go test ./internal/store/`
Expected: FAIL (`no such table: collections`, or a compile error for the new `db` methods)

- [x] **Step 3: Write the migration.** Use this text as it is. It was tried on a copy of the development database. The order of the `DROP`s matters: dropping `items` while `copies` still refers to it deletes every copy.

```sql
-- Collections replace households. Each holds one kind of item, and copies and
-- wishes belong to their item. Stops if more than one household has anything,
-- since that would mean splitting shared titles. AUTOINCREMENT keeps a deleted
-- row's ID from being used again, since Undo and open pages refer to rows by ID.
CREATE TABLE migration_check (
  ok INTEGER NOT NULL CONSTRAINT more_than_one_household_has_items CHECK (ok)
);
INSERT INTO migration_check
SELECT count(DISTINCT household_id) <= 1 FROM (
  SELECT household_id FROM copies UNION ALL
  SELECT household_id FROM wants UNION ALL
  SELECT household_id FROM dismissed_upgrades);
DROP TABLE migration_check;

CREATE TABLE collections (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL COLLATE NOCASE UNIQUE,
  kind TEXT NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE (id, kind)
);
INSERT INTO collections (name, kind)
SELECT CASE kind WHEN 'movie' THEN 'Movies' WHEN 'tv' THEN 'TV'
  WHEN 'music' THEN 'Music' WHEN 'other' THEN 'Other' ELSE kind END, kind
FROM (SELECT DISTINCT kind FROM items) ORDER BY kind;

CREATE TABLE users_new (
  id INTEGER PRIMARY KEY,
  subject TEXT NOT NULL UNIQUE,
  email TEXT NOT NULL DEFAULT '',
  name TEXT NOT NULL DEFAULT '',
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
INSERT INTO users_new SELECT id, subject, email, name, created_at FROM users;
CREATE TABLE collection_members (
  collection_id INTEGER NOT NULL REFERENCES collections (id) ON DELETE CASCADE,
  user_id INTEGER NOT NULL REFERENCES users_new (id) ON DELETE CASCADE,
  PRIMARY KEY (collection_id, user_id)
);
INSERT INTO collection_members
SELECT c.id, u.id FROM collections c, users u
WHERE u.household_id IN (SELECT household_id FROM copies UNION SELECT household_id FROM wants);

CREATE TABLE items_new (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  collection_id INTEGER NOT NULL,
  kind TEXT NOT NULL,
  title TEXT NOT NULL,
  sort_title TEXT NOT NULL,
  year INTEGER,
  notes TEXT NOT NULL DEFAULT '',
  details TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(details)),
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  UNIQUE (id, collection_id),
  FOREIGN KEY (collection_id, kind) REFERENCES collections (id, kind)
);
INSERT INTO items_new
SELECT i.id, c.id, i.kind, i.title, i.sort_title, i.year, i.notes, i.details, i.created_at, i.updated_at
FROM items i JOIN collections c ON c.kind = i.kind;
CREATE TABLE copies_new (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  item_id INTEGER NOT NULL REFERENCES items_new (id) ON DELETE CASCADE,
  format TEXT,
  notes TEXT NOT NULL DEFAULT '',
  details TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(details)),
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
INSERT INTO copies_new SELECT id, item_id, format, notes, details, created_at, updated_at FROM copies;
CREATE TABLE wants_new (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  item_id INTEGER NOT NULL REFERENCES items_new (id) ON DELETE CASCADE,
  format TEXT NOT NULL DEFAULT '',
  note TEXT NOT NULL DEFAULT '',
  details TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(details)),
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
INSERT INTO wants_new SELECT id, item_id, format, note, details, created_at FROM wants;
CREATE TABLE item_external_ids_new (
  item_id INTEGER NOT NULL,
  collection_id INTEGER NOT NULL,
  provider TEXT NOT NULL,
  external_id TEXT NOT NULL,
  PRIMARY KEY (collection_id, provider, external_id),
  FOREIGN KEY (item_id, collection_id) REFERENCES items_new (id, collection_id)
    ON DELETE CASCADE ON UPDATE CASCADE
);
INSERT INTO item_external_ids_new
SELECT e.item_id, i.collection_id, e.provider, e.external_id
FROM item_external_ids e JOIN items_new i ON i.id = e.item_id;
CREATE TABLE dismissed_upgrades_new (
  item_id INTEGER NOT NULL REFERENCES items_new (id) ON DELETE CASCADE,
  season INTEGER NOT NULL,
  PRIMARY KEY (item_id, season)
);
INSERT INTO dismissed_upgrades_new SELECT item_id, season FROM dismissed_upgrades;

-- Dropping a table deletes the rows that refer to it, so items goes after
-- everything that does.
DROP TABLE dismissed_upgrades;
DROP TABLE item_external_ids;
DROP TABLE wants;
DROP TABLE copies;
DROP TABLE items;
DROP TABLE users;
DROP TABLE households;
ALTER TABLE users_new RENAME TO users;
ALTER TABLE items_new RENAME TO items;
ALTER TABLE copies_new RENAME TO copies;
ALTER TABLE wants_new RENAME TO wants;
ALTER TABLE item_external_ids_new RENAME TO item_external_ids;
ALTER TABLE dismissed_upgrades_new RENAME TO dismissed_upgrades;

CREATE INDEX items_kind_sort_title ON items (kind, sort_title COLLATE NOCASE);
CREATE INDEX items_collection ON items (collection_id);
CREATE INDEX copies_item ON copies (item_id);
CREATE INDEX wants_item ON wants (item_id);
CREATE INDEX item_external_ids_item ON item_external_ids (item_id);
CREATE INDEX collection_members_user ON collection_members (user_id);
```

- [x] **Step 4: Write the queries and `SearchItemIDs`**, matching the interfaces above, then run `just generate`.

`SearchItemIDs` passes `Visible` and `In` as JSON arrays (a nil list as `[]`). A row matches when `collection_id` is in `Visible` and `Hidden <> (collection_id is in In AND the Show case)`. With `Show` empty that case is always true. The Show cases lose their household conditions.

- [x] **Step 5: Update `search_test.go`**: replace household cases with collection ones, and add `TestSearchVisible`: an item outside `Visible` is never returned, with `Hidden` or without it, and nil lists return nothing.

- [x] **Step 6: Run** `go test ./internal/store/...`
Expected: PASS

- [x] **Step 7: Commit** `store: add collections`

---

### Task 2: Catalog

**Files:**
- Create: `internal/catalog/collections.go` (collections, members, access), `internal/catalog/collections_test.go`
- Modify: `internal/catalog/{catalog,service,upgrades}.go`
- Test: `internal/catalog/{service,save}_test.go`

**Interfaces:**
- Consumes: Task 1's queries and `store.SearchFilter`
- Produces:

```go
type Collection struct {
	ID     int64
	Name   string
	Kind   string
	Member bool // whether the service's user is one
}

// For acts as a user, who sees only what they're allowed to and changes only
// collections they're a member of. A Service without For has no limits, for
// local operators and imports. For(0) is a member of nothing.
func (s *Service) For(userID int64) *Service

func (s *Service) Collections(ctx context.Context) ([]Collection, error) // visible ones, by name
func (s *Service) Collection(ctx context.Context, id int64) (Collection, error)

// For operators:
func (s *Service) CreateCollection(ctx context.Context, name, kind string) (Collection, error)
func (s *Service) RenameCollection(ctx context.Context, id int64, name string) error
func (s *Service) Members(ctx context.Context, collectionID int64) ([]User, error)
func (s *Service) AddMember(ctx context.Context, collectionID, userID int64) error
func (s *Service) RemoveMember(ctx context.Context, collectionID, userID int64) error
func (s *Service) MoveItems(ctx context.Context, collectionID int64, itemIDs []int64) error

type SearchQuery struct {
	Text         string
	CollectionID int64 // 0 for any
	Mine         bool  // only collections the user is a member of
	Show         string
	Hidden       bool
	Limit        int
}

func (s *Service) StartFormat(ctx context.Context, collectionID, itemID int64) (string, FormatSource, error)
func (s *Service) ItemByExternalID(ctx context.Context, collectionID int64, provider, id string) (Item, error)
func (s *Service) ItemsByExternalIDs(ctx context.Context, collectionID int64, provider string, externalIDs []string) (map[string]ItemView, error)
func (s *Service) Undo(ctx context.Context, saved Saved) error
func (s *Service) UpdateCopy(ctx context.Context, id int64, in CopyInput) (Copy, error)
func (s *Service) SetRipped(ctx context.Context, id int64, ripped bool) error
func (s *Service) DeleteCopy(ctx context.Context, id int64) error
func (s *Service) UpdateWant(ctx context.Context, id int64, in WantInput) (Want, error)
func (s *Service) DeleteWant(ctx context.Context, id int64) error
func (s *Service) DismissedUpgrades(ctx context.Context) (map[Upgrade]bool, error)
func (s *Service) DismissUpgrade(ctx context.Context, itemID int64, season int) error
func (s *Service) RestoreUpgrade(ctx context.Context, itemID int64, season int) error
```

- `Item` gains `CollectionID`. `ItemView` gains `Collection Collection`. `ItemInput.Kind` becomes `CollectionID`, used only on create; the kind comes from the collection.
- `Copy`, `Want`, `CopyInput`, `WantInput`, and `User` lose `HouseholdID`. `Household`, every `*Household*` method, `TransferCopy`, and `TransferWant` go.

- [x] **Step 1: Convert the test fixtures.** `newService(t)` returns `(*catalog.Service, map[string]catalog.Collection)`, unrestricted, with collections Movies, TV, Music, and Other keyed by kind. `addMovie` adds to Movies. Adjust existing tests to it. Delete the household, `EnsureHousehold`, transfer, and merge tests, and `TestUpdateItemRejectsKindChange`.

- [x] **Step 2: Write the failing tests** in `collections_test.go`

`TestOnlyMembersChangeACollection`: Alex is a member of Movies and Dan isn't. Movies has an item with a copy and a wish. Each of these through `svc.For(dan.ID)` returns `catalog.ErrNotFound`, and `GetItem` is the same before and after: `Save` of a new title, `Save` to the item, `AddCopy`, `AddWant`, `UpdateItem`, `DeleteUnusedItem` (on a second, empty item), `UpdateCopy`, `SetRipped`, `DeleteCopy`, `UpdateWant`, `DeleteWant`, `DismissUpgrade`, `RestoreUpgrade`, `Undo`. The same table through `svc.For(alex.ID)` succeeds, each on a fresh fixture. `svc.For(0)` fails like Dan.

`TestEveryoneSeesEveryCollection`:

```go
got, err := svc.For(dan.ID).Collections(ctx)
assert.NoError(t, err)
assert.Equal(t, []string{"Movies false", "Music false", "Other false", "TV true"}, names(got)) // name and Member
view, err := svc.For(dan.ID).GetItem(ctx, movie.ID)
assert.NoError(t, err)
assert.False(t, view.Collection.Member)
```

`TestSearchMine`: `Mine` finds only Dan's TV item; `Mine` with `Hidden` and the movie's title finds the movie; `Mine` for someone in no collections finds nothing.

`TestSameMatchInTwoCollections`: collections Movies and VeggieTales, both movies.

```go
first := saveMatch(t, svc, movies.ID, "movie/1")
second := saveMatch(t, svc, veggie.ID, "movie/1")
assert.True(t, second.Created)
assert.NotEqual(t, first.Item.ID, second.Item.ID)
again := saveMatch(t, svc, movies.ID, "movie/1")
assert.False(t, again.Created)
assert.Equal(t, first.Item.ID, again.Item.ID)
```

Then, with a wish on each, adding a copy to the first clears only the first's.

`TestMoveItems`:

- moving two movies to VeggieTales keeps their copies, wishes, and provider IDs
- a TV item in the list is a `ValidationError` on `kind`
- an item whose provider ID is already in VeggieTales is a `ValidationError` on `item` that names the title
- after either error, none of the listed items moved
- an unknown item is `ErrNotFound`, and an unknown collection a `ValidationError` on `collection`

`TestCollectionNames`: an empty name, "movies" when "Movies" exists, and an unknown kind are `ValidationError`s on `name`, `name`, and `kind`, for create and (names) rename.

- [x] **Step 3: Run them to see them fail**

Run: `go test ./internal/catalog/`
Expected: FAIL to compile (`svc.For undefined`)

- [x] **Step 4: Implement**, with access in two unexported methods that everything else uses:

```go
// visible is the one place that decides which collections the user can see.
func (s *Service) visible(ctx context.Context, q *db.Queries) ([]Collection, error)

// editable returns ErrNotFound unless the user can change the collection.
func (s *Service) editable(ctx context.Context, q *db.Queries, collectionID int64) error
```

`Service` holds the user as `viewer *int64`: nil has no limits, so a zero ID can't be mistaken for an operator. `WithTx` keeps it. `Collection`, `views`, `Search`, `GetCopy`, `GetWant`, and the external ID lookups leave out what `visible` does. Writes call `editable` inside their transaction, so `UpdateCopy`, `UpdateWant`, and the deletes now need one. `MoveItems` runs in one transaction.

- [x] **Step 5: Run** `go test ./internal/catalog/ ./internal/kind/...`
Expected: PASS

- [x] **Step 6: Commit** `catalog: replace households with collections`

---

### Task 3: Spreadsheet import

**Files:**
- Modify: `internal/importer/sheet.go`
- Test: `internal/importer/sheet_test.go`

**Interfaces:**
- Consumes: `catalog.Service.Collection`, `ItemInput.CollectionID`, `ItemByExternalID(ctx, collectionID, provider, id)`, `SearchQuery.CollectionID`
- Produces: `func (s *Sheet) Import(ctx context.Context, collectionID int64, rows []SheetRow, apply bool) (SheetResult, error)`

- [x] **Step 1: Write the failing tests.** The fixture has a collection per kind, and `run` imports into the one named by a new `kind` argument. Add:

`TestSheetRefusesOtherKinds`: a sheet with a movie and a TV row, into Movies.

```go
assert.EqualError(t, err, "Movies holds only movie rows, and this sheet also has: tv. Split it by kind.")
assert.Equal(t, 0, f.lookup.calls) // checked before asking a provider
assert.Equal(t, 0, len(f.items(t)))
```

`TestSheetIgnoresOtherCollections`: the title is already in VeggieTales; importing into Movies creates a new one there.

- [x] **Step 2: Run** `go test ./internal/importer/`
Expected: FAIL to compile

- [x] **Step 3: Implement.** Check kinds first, listing the others sorted and without repeats. `titleIndex` and `findItem` look only in the collection.

- [x] **Step 4: Run** `go test ./internal/importer/`
Expected: PASS

- [x] **Step 5: Commit** `import: add to a collection`

---

### Task 4: Web access and item pages

**Files:**
- Modify: `internal/web/{identity,server,items,item_edit,copies,wishlist,delete,receipts,search}.go`, `internal/web/{items,layout,search}.templ`, and whatever else `internal/web` needs to compile
- Rename: `internal/web/household_groups.go` to `internal/web/groups.go`, keeping only `wishesForAll`
- Test: `internal/web/{web,permissions,items,edit,inline,review,wishlist,other,add}_test.go`

**Interfaces:**
- Consumes: Task 2
- Produces:

```go
type viewer struct {
	User        catalog.User
	Collections []catalog.Collection // every visible one, by name
}

func (v viewer) mine() []catalog.Collection                    // the ones they're a member of
func (v viewer) member(id int64) (catalog.Collection, bool)    // one of mine
func (v viewer) name() string                                  // name, or the email before @, or "Signed in"

func (s *server) catalog(r *http.Request) *catalog.Service      // s.cfg.Catalog.For the viewer
func (s *server) loadItem(w, r) (itemPageData, bool)            // for reading
func (s *server) loadMemberItem(w, r) (itemPageData, bool)      // 404 unless a member
func (s *server) addForm(r *http.Request, collectionID int64) (itemFormData, bool) // false unless a member
```

- `itemFormData` has `Collection catalog.Collection` and `Collections []catalog.Collection` (mine), instead of `Household` and `Kinds`.
- `receipt.HouseholdID` becomes `UserID`, and `receipts` methods and `receiptID` take a user ID.
- Test helper: `newTestServerWithCollections(t *testing.T, subject string) (http.Handler, *catalog.Service, map[string]catalog.Collection)`, with subject a member of Movies, TV, Music, and Other. Also `addMember(t, svc, collectionID int64, subject string)`.

This task makes the package compile, so home, adding, and tools get their smallest working version here: home lists `Mine`, tools use `SearchQuery{Mine: true}`, and `/items/new` needs `?collection=`. Tasks 5 and 6 finish them.

- [x] **Step 1: Convert the test helpers and write the failing tests**

`TestOnlyMembersEdit` replaces `TestHouseholdsManageOnlyTheirOwnCollection`. Movies has an item with a copy and a wish, and a second item with neither. For someone who isn't a member:

- GET of the item is 200, shows the copy's format and the collection's name, and has none of `/edit"`, `/copies/new`, `/wishlist/new`, or `/delete"`, as a full page and with `HX-Request`
- GET and POST, each full and with `HX-Request`, of the item's `/edit`, `/delete`, `/copies/new`, and `/wishlist/new`, the item itself (POST), and the copy's and wish's `/edit`, `/delete`, and update routes are all 404, as are the `/rip-needed/{id}` and `/upgrades/{id}` routes
- the items are unchanged afterward

The same requests from a member work as they did.

`TestNewUserHasNoCollections`: a first request is 200, creates the user, and creates no collection.

`TestFooterNamesUser`: the footer has the user's name in place of the household's.

- [x] **Step 2: Run** `go test ./internal/web/`
Expected: FAIL to compile

- [x] **Step 3: Implement**

- `identity` loads the user, then `Collections` through `For(user.ID)`.
- Only `identity.go` uses `s.cfg.Catalog`. Every handler goes through `s.catalog(r)`.
- Every handler but `itemPage` that loads an item uses `loadMemberItem`. `loadCopy` and the wish loader check `view.Collection.Member`.
- The item page's meta line ends with the collection's name, linked to `/?collection=<id>`.
- The Owner column and the wishlist's For column go, along with `ownerText`, `householdName`, and `offersOwn`. `owns(g)` is `len(g.Copies) > 0`. Without membership there's no actions column and no Add, Edit, or Delete.
- The delete page's lines lose "(yours)".
- A title in use says "This title has a copy or a wish, so it can't be deleted."

- [x] **Step 4: Check nothing skips access control**

Run: `rg -n 'cfg\.Catalog' internal/web --glob '!*_test.go'`
Expected: matches only in `identity.go`

- [x] **Step 5: Run** `go test ./internal/web/`
Expected: failures only in `setup_test.go`, `seasons_test.go`, `lookup_test.go`, and tests of home and the tools, which Tasks 5 and 6 convert. List them in the commit body if working in separate sessions.

- [x] **Step 6: Commit** `web: check collection membership`

---

### Task 5: Adding to a collection

**Files:**
- Modify: `internal/web/{add,match,setup,seasons,lookup,receipts}.go`, `internal/web/{match,setup,add}.templ`, `internal/web/static/style.css`
- Test: `internal/web/{setup,seasons,lookup,add}_test.go`

**Interfaces:**
- Consumes: `addForm`, `viewer.mine`, `viewer.member`, `s.catalog(r)`
- Produces: `newItemURL(collectionID int64, title string) templ.SafeURL`, leaving out a zero ID; `/items/new?collection=&title=` and `/items/new/setup?collection=&title=&pick=`; hidden form field `collection`

- [x] **Step 1: Write the failing tests**

`TestAddAsksForCollection`:

- in several collections, `/items/new?title=Rocky+IV` is 200 with "Add to" and a link per collection of yours, such as `/items/new?collection=1&title=Rocky+IV`, and none for anyone else's
- in one collection, it goes straight to that collection's matches
- in none, it says "You aren't a member of any collection yet. Ask whoever runs Magpie to add you to one."
- an old link, `/items/new?kind=music&title=X`, asks too

`TestAddKnowsKind`: `/items/new?collection=<Music>` searches MusicBrainz, and `<Other>` redirects to `/items/new/setup?collection=<Other>`.

`TestStaleSetupPage`: posting `kind=movie&title=The+Firm&save=copy` with no collection is a 400, "Choose a collection to add to.", and saves nothing, including for someone in only one collection.

`TestSetupChecksMembership`: posting someone else's `collection`, or an `item` in one, is a 404 and saves nothing. GET of the same pages is a 404.

`TestSetupLooksInOneCollection`: a match and a title typed by hand that are already in VeggieTales aren't "already in Magpie" or a possible duplicate when adding to Movies, and are when adding to VeggieTales.

`TestUndoAfterLeaving`: save, remove the member, then undo. It redirects to `/?expired=1`, and the copy is still there. `TestUndoIsYours`: another member's undo of the same save does the same.

Convert the rest of these files from `kind=` to `collection=`.

- [x] **Step 2: Run** `go test ./internal/web/ -run 'Add|Setup|Season|Undo|Lookup|Match|Show'`
Expected: the new tests FAIL

- [x] **Step 3: Implement**

- One helper decides for `matchPage` and `setupPage`: the `collection` given, else the only one, else the page that asks. That page is a panel headed "Add to" with a link row per collection, keeping `title` or the lookup text.
- `kindSwitch` becomes `collectionSwitch`, with a segment per collection of yours. Give `.segmented` `flex-wrap: wrap`, since there can now be many.
- An `item` in a setup form decides the collection, and any `collection` field is ignored.
- `namesake` searches `SearchQuery{Text, CollectionID}`, and its panel says the title "is in <collection>."
- The line under a new title says "Adding to <collection>".

- [x] **Step 4: Run** the command from Step 2
Expected: PASS

- [x] **Step 5: Commit** `web: add items to a collection`

---

### Task 6: Home, wishlist, and tools

**Files:**
- Modify: `internal/web/{search,wishes,rip_needed,upgrades,missing_seasons,duplicates,toollist}.go`, `internal/web/{search,wishes,rip_needed,upgrades,missing_seasons,tools,toollist}.templ`, `internal/web/static/style.css`
- Test: `internal/web/{items,review,wishlist,rip_needed,upgrades,missing_seasons,duplicates}_test.go`

**Interfaces:**
- Consumes: `SearchQuery.{CollectionID,Mine}`, `viewer`, `newItemURL`
- Produces: `func (s *server) collectionFilter(r *http.Request) int64`, one of the viewer's own or 0; `collectionLinks(path string, collections []catalog.Collection, current int64)` in place of `kindLinks`; `newResultRow(view catalog.ItemView, kind catalog.Kind) resultRow`

- [x] **Step 1: Write the failing tests.** Kaleb is in Movies and TV. "Dan's Movies" is someone else's.

`TestHomeCollectionFilter`:

| `collection` | Lists |
| --- | --- |
| none, unknown, or not a number | yours |
| `all` | everyone's |
| an ID | that one's, yours or not |

The options are "My collections" (no value), "Everyone's" (`all`), then groups labeled "Mine" and "Others". For someone in no collections, "My collections" isn't offered, and no value lists everyone's.

`TestSearchListsOtherCollections`: with no filter chosen, searching a title only Dan has lists it in a second panel, "In other collections", with "In Dan's Movies". With Movies chosen, a TV match is under "Hidden by your filters" with "In TV". With Show set to Wishlisted, an owned match of yours says "Not on the wishlist"; Owned says "Not owned"; Not owned says "Owned".

`TestResultLines`:

```go
// yours:  "Yours: DVD, not ripped", then "You want: 4K"
// Dan's:  "Dan's Movies: DVD", then "Dan's Movies wants: 4K"
// yours without formats: "On your wishlist"; Dan's: "On the wishlist in Dan's Other"
// no copies: "Not owned"
```

`TestSearchAddRow`: with no filter, the last row is "Add “Rocky IV” to" with a link per collection of yours. With one of yours chosen, it's the single link "Add “Rocky IV” to Movies". With Dan's chosen, it offers yours. In no collections, there's no row.

`TestToolsCoverYourCollections`: Rip Needed, Find upgrades, Missing seasons, Duplicate copies, and Wishlist list both of your collections and never Dan's. They're empty for someone in none. Wishlist and Rip Needed filter with `?collection=`; Rip Needed doesn't offer Other, and someone else's ID is no filter.

- [x] **Step 2: Run** `go test ./internal/web/`
Expected: the new tests FAIL

- [x] **Step 3: Implement**

- `searchForm` has `Collection string` (as given), `Mine`, and `Collections`, in place of `Kind`, `Kinds`, `HouseholdID`, and `Households`. "Show more" keeps `collection`.
- The hidden search runs for any text search that isn't `all` with no Show. `Filtered`, and so "Clear filters", means a collection or Show was chosen.
- With no filter chosen and more than 10 hidden matches, the last link is "Show everyone's" and goes to `collection=all`.
- Tool functions lose their household argument and use the item's own copies and wishes. `ripURL` and `ripListURL` carry `collection` instead of `kind`.
- "for your household" and "your household" in the tools' text become "you" or go: "No copies to rip.", "No upgrade suggestions.", "No missing seasons.", "See which copies you still need to rip.", "See what you have more than one copy of."

- [x] **Step 4: Run** `go test ./internal/web/`
Expected: PASS, the whole package

- [x] **Step 5: Commit** `web: filter by collection`

---

### Task 7: Admin commands

**Files:**
- Modify: `cmd/magpie/admin.go`, `cmd/magpie/admin_import.go`
- Test: `cmd/magpie/admin_test.go`, `cmd/magpie/admin_import_test.go`

**Interfaces:**
- Consumes: Task 2's operator methods, `Sheet.Import`
- Produces: the commands below, each after `magpie admin`

| Command | Prints |
| --- | --- |
| `users DB_PATH` | `USER_ID NAME EMAIL SUBJECT`, by tabs |
| `collections DB_PATH` | `COLLECTION_ID NAME KIND MEMBERS`, members as user IDs joined by commas, or `-` |
| `create-collection DB_PATH NAME KIND` | the new ID and name |
| `rename-collection DB_PATH COLLECTION_ID NAME` | |
| `add-member DB_PATH COLLECTION_ID USER_ID` | |
| `remove-member DB_PATH COLLECTION_ID USER_ID` | |
| `collection DB_PATH COLLECTION_ID` | as today, with a first column for the item's ID, which `move-items` needs |
| `move-items DB_PATH COLLECTION_ID ITEM_ID...` | how many moved |
| `delete-item DB_PATH ITEM_ID DELETE` | as today |
| `import [--apply] DB_PATH COLLECTION_ID CSV_PATH` | as today |

- [x] **Step 1: Write the failing tests**: `TestAdminCollections` (create, rename, add and remove a member, and list after each), `TestAdminMoveItems` (two items, then an item of another kind, which moves nothing and names `kind`), and invalid or unknown IDs for each command. Convert `TestAdminImport`. Delete the household and transfer tests.

- [x] **Step 2: Run** `go test ./cmd/magpie/`
Expected: FAIL

- [x] **Step 3: Implement.** `command` takes a minimum number of arguments and whether more are allowed, for `move-items`. The registry it builds needs the real kinds, since `create-collection` checks the kind.

- [x] **Step 4: Run** `just test && just lint`
Expected: PASS for every package

- [x] **Step 5: Commit** `admin: manage collections`

---

### Task 8: Documentation and trying it out

**Files:**
- Modify: `README.md`, `docs/style.md`

- [x] **Step 1: Update the README**: the introduction, the paragraphs on searching, adding, undo, wishlist, and tools, and "Households", which becomes "Collections" with Task 7's commands. Say that a new user can look around but needs `add-member` to add anything.

- [x] **Step 2: Update `docs/style.md`**: the footer, tables without owner columns, result lines, the Collection filter and "In other collections", the add rows, the collection switch, and the rules on naming households.

- [x] **Step 3: Check for leftovers**

Run: `rg -in household --glob '!docs/superpowers/**' --glob '!internal/store/migrations/**' --glob '!import/**'`
Expected: matches only in `store_test.go`'s migration tests

- [x] **Step 4: Migrate a copy of the development database and compare it.** Copy `dev/magpie.db` twice into a temporary directory, as `before.db` and `after.db`, then run `go run ./cmd/magpie admin collections <dir>/after.db`. Save this as `compare.sql` there and run `sqlite3 :memory: < compare.sql` from that directory:

```sql
ATTACH 'before.db' AS b;
ATTACH 'after.db' AS a;
SELECT 'items' AS what, count(*) AS missing_or_changed FROM (
  SELECT id, kind, title, sort_title, year, notes, details, created_at, updated_at FROM b.items
  EXCEPT SELECT id, kind, title, sort_title, year, notes, details, created_at, updated_at FROM a.items)
UNION ALL SELECT 'copies', count(*) FROM (
  SELECT id, item_id, format, notes, details, created_at, updated_at FROM b.copies
  EXCEPT SELECT id, item_id, format, notes, details, created_at, updated_at FROM a.copies)
UNION ALL SELECT 'wishes', count(*) FROM (
  SELECT id, item_id, format, note, details, created_at FROM b.wants
  EXCEPT SELECT id, item_id, format, note, details, created_at FROM a.wants)
UNION ALL SELECT 'provider ids', count(*) FROM (
  SELECT item_id, provider, external_id FROM b.item_external_ids
  EXCEPT SELECT item_id, provider, external_id FROM a.item_external_ids)
UNION ALL SELECT 'dismissed', count(*) FROM (
  SELECT item_id, season FROM b.dismissed_upgrades
  EXCEPT SELECT item_id, season FROM a.dismissed_upgrades)
UNION ALL SELECT 'users', count(*) FROM (
  SELECT id, subject, email, name FROM b.users
  EXCEPT SELECT id, subject, email, name FROM a.users);
SELECT 'items', (SELECT count(*) FROM b.items), (SELECT count(*) FROM a.items)
UNION ALL SELECT 'copies', (SELECT count(*) FROM b.copies), (SELECT count(*) FROM a.copies)
UNION ALL SELECT 'wishes', (SELECT count(*) FROM b.wants), (SELECT count(*) FROM a.wants)
UNION ALL SELECT 'provider ids', (SELECT count(*) FROM b.item_external_ids), (SELECT count(*) FROM a.item_external_ids);
SELECT c.name, c.kind, count(i.id) FROM a.collections c LEFT JOIN a.items i ON i.collection_id = c.id GROUP BY c.id;
SELECT m.user_id, count(*) FROM a.collection_members m GROUP BY m.user_id;
PRAGMA a.foreign_key_check;
```

Expected: every `missing_or_changed` is 0, each pair of counts matches, and `foreign_key_check` prints nothing.

- [x] **Step 5: Use it in a browser** against `after.db`, at phone and desktop widths, in light and dark: search with each filter, add a movie, a season, an album, and an Other item, undo one, mark one ripped, and open the add page with no collection chosen. Sign in as a second dev user and check there's nothing to edit.

- [x] **Step 6: Run** `just test && just lint`, then commit `docs: describe collections`

---

### Task 9: Rehearsal and deploy

Kaleb runs or approves each of these. Agents stop here and hand over.

- [ ] **Step 1: Rehearse.** With a copy of the live database, repeat Task 8's Steps 4 and 5. On 2026-12-31 it had one household with one user, 711 movies, 83 shows, 335 albums, 1,407 copies, and 2 wishes, and every item had a copy or a wish. If the migration stops, find out what the second household holds before going further.
- [ ] **Step 2: Back up, then deploy.** The migration runs as soon as the new version starts, so the backup comes first, with magpie stopped. On garnet, as root:

```fish
systemctl stop magpie
sqlite3 /var/lib/magpie/magpie.db ".backup /var/lib/magpie/before-collections.db"
sqlite3 -readonly /var/lib/magpie/before-collections.db "PRAGMA integrity_check; SELECT count(*) FROM items; SELECT count(*) FROM copies; SELECT count(*) FROM wants;"
```

`.backup` includes changes still in the `-wal` file, which copying only `magpie.db` would miss. Go on only if it prints `ok` and the counts match the live database. Then copy it off garnet, from the Mac: `scp root@garnet.elwert.dev:/var/lib/magpie/before-collections.db ~/`. Deploy after that.
- [ ] **Step 3: Compare** the backup with the live database, as in Task 8's Step 4, before adding anything. To go back, stop magpie, deploy the old version without letting it start on the new database, move `magpie.db` and its `-wal` and `-shm` files aside, copy `before-collections.db` to `magpie.db` owned by `magpie:magpie`, and start it. The old version can't read the new schema, so a rollback always needs the backup too.
- [ ] **Step 4: Add an Other collection** if it's wanted. Nothing live is filed under Other, so the migration won't make one: `magpie admin create-collection DB_PATH Other other`, then `add-member`.
- [ ] **Step 5: Afterward**, revise the API design, frontend design, and roadmap, which are on hold until now.
