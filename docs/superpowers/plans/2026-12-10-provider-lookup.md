# Magpie Provider Lookup Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Look up movies and TV on TMDB and music on MusicBrainz from the
add form; picking a match pre-fills the form and the item remembers the
match's provider ID.

**Architecture:** Two API clients in `internal/provider`. Each kind package
gets a `Lookup` type that wraps its client (through a small interface
defined in the kind package) and maps results to form values. `web.Config`
gains `Lookups map[string]catalog.Lookup`, filled in `cmd` only for kinds
whose provider is configured. Items gain an external-ID table.

**Tech Stack:** Go, templ, htmx, SQLite + sqlc, net/http/httptest,
alecthomas/assert/v2.

**Spec:** `docs/superpowers/specs/2026-12-10-provider-lookup-design.md`
(as amended by `2026-12-10-add-flow-design.md`, which lands first: the add
page is item only, with no `to` parameter);
visual rules in `docs/style.md`; mockup
`.superpowers/brainstorm/22281-1796897043/content/lookup-dark-v3.html`.

## Global Constraints

- No test calls the real TMDB or MusicBrainz APIs; clients take a base URL
  and tests use `httptest` with fixtures under `testdata/`.
- TMDB auth: `Authorization: Bearer <token>` (the v4 read access token),
  against `https://api.themoviedb.org/3`.
- MusicBrainz: `https://musicbrainz.org/ws/2`, `fmt=json`, header
  `User-Agent: Magpie/<version> ( https://github.com/belak/magpie )`, at
  most one request per second per client.
- Client timeout 10 seconds. Provider failures never become a 500 on the
  add form.
- Interfaces live with their consumer: each kind package defines the
  client interface it needs; `catalog` defines `Lookup` and `Match`.
- `catalog` never imports kind or provider packages; `web` never imports
  provider packages.
- Pages work without JavaScript; htmx only swaps the lookup panel.
- Follow `docs/style.md`; add a rule there if the lookup panel needs one.
- Use `just generate`, `just test`, `just lint`, `just build`.
- Commits: `<scope>: <description>`, at most 50 characters, no
  Co-Authored-By.

## Review Focus

1. Search text with Lucene syntax (`AC/DC`, `"Weird Al"`, `R&B: Live!`,
   `(What's the Story) Morning Glory?`) must reach MusicBrainz escaped and
   return results or nothing, never an error. Pinned in Task 3
   (`TestQueryEscaping`).
2. A pasted URL with a slug, trailing slash, query string, or `www.`
   prefix (`https://www.themoviedb.org/tv/1399-game-of-thrones/?language=en`)
   must resolve to the right ID; a URL for the wrong provider or kind must
   say so rather than fetch something unrelated. Pinned in Task 4
   (`TestParseRef*`).
3. A TMDB or MusicBrainz timeout or 5xx must render the panel's "didn't
   answer" message with status 200, and the rest of the form must still
   work. Pinned in Task 6 (`TestLookupProviderError`).
4. Picking a match that's already in the catalog must warn and link, and
   submitting anyway must create the second item without failing on the
   unique external ID. Pinned in Task 1 (`TestCreateItemDuplicateExternal`)
   and Task 6 (`TestLookupDuplicateNotice`).
5. A missing TMDB token must leave movie and TV add forms working with no
   lookup panel. Pinned in Task 6 (`TestNoLookupPanelWithoutProvider`).

---

## File Structure

```
internal/store/migrations/0004_external_ids.sql
internal/store/queries/external_ids.sql
internal/catalog/catalog.go      ExternalRef; ItemInput.External
internal/catalog/lookup.go       Lookup, Match, ErrNotFound reuse, ErrWrongProvider
internal/catalog/service.go      store external ref; ItemByExternalID
internal/provider/tmdb/          client.go, client_test.go, testdata/*.json
internal/provider/musicbrainz/   client.go, client_test.go, testdata/*.json
internal/kind/movie/lookup.go    (+ test)
internal/kind/tv/lookup.go       (+ test)
internal/kind/music/lookup.go    (+ test)
internal/web/lookup.go           panel data, pick/prefill
internal/web/lookup.templ        the panel
internal/web/add.go, add.templ   hidden provider fields, panel placement
cmd/magpie/serve.go              --tmdb-token, clients, Lookups map
README.md, docs/style.md
```

---

### Task 1: External IDs on items

**Files:**
- Create: `internal/store/migrations/0004_external_ids.sql`,
  `internal/store/queries/external_ids.sql`
- Modify: `internal/catalog/catalog.go`, `internal/catalog/service.go`
- Test: `internal/catalog/service_test.go`

**Interfaces:**
- Produces:

```go
type ExternalRef struct{ Provider, ID string }

// ItemInput gains:
External *ExternalRef // stored on create, ignored on update

func (s *Service) ItemByExternalID(ctx context.Context, provider, id string) (Item, error) // ErrNotFound when absent
```

Migration: `item_external_ids (item_id INTEGER NOT NULL REFERENCES items(id)
ON DELETE CASCADE, provider TEXT NOT NULL, external_id TEXT NOT NULL,
PRIMARY KEY (provider, external_id))` plus an index on `item_id`. The insert
uses `ON CONFLICT DO NOTHING`, so a second item for the same match is
created without the ID.

- [ ] **Step 1: Write failing tests**

```go
func TestCreateItemStoresExternal(t *testing.T)
//   create with External{tmdb, "1399"} -> ItemByExternalID("tmdb","1399")
//   returns it; ItemByExternalID("tmdb","1") -> ErrNotFound;
//   ItemByExternalID("musicbrainz","1399") -> ErrNotFound
func TestCreateItemDuplicateExternal(t *testing.T)
//   two creates with the same External -> both succeed;
//   ItemByExternalID returns the first
func TestDeleteItemRemovesExternal(t *testing.T)
//   delete the item -> ItemByExternalID -> ErrNotFound
```

- [ ] **Step 2–4:** fail, implement (insert inside `CreateItem`'s
  transaction after the item), `just generate && just test && just lint`.

- [ ] **Step 5: Commit**

```bash
git add internal
git commit -m "catalog: remember the provider match"
```

---

### Task 2: TMDB client

**Files:**
- Create: `internal/provider/tmdb/client.go`,
  `internal/provider/tmdb/client_test.go`,
  `internal/provider/tmdb/testdata/{search_movie,search_tv,movie,tv}.json`

**Interfaces:**
- Produces:

```go
type Client struct{ /* BaseURL, Token, HTTP */ }
func New(token string) *Client                       // base https://api.themoviedb.org/3, 10s timeout
func (c *Client) WithBaseURL(u string) *Client       // for tests

type Movie struct{ ID int; Title, OriginalTitle, ReleaseDate string }
type TV struct{ ID int; Name, OriginalName, FirstAirDate string; NumberOfSeasons int }

func (c *Client) SearchMovies(ctx context.Context, query string) ([]Movie, error) // GET /search/movie?query=
func (c *Client) SearchTV(ctx context.Context, query string) ([]TV, error)        // GET /search/tv?query=
func (c *Client) Movie(ctx context.Context, id int) (Movie, error)                // GET /movie/{id}
func (c *Client) TV(ctx context.Context, id int) (TV, error)                      // GET /tv/{id}
var ErrNotFound = errors.New("tmdb: not found")                                   // 404
```

JSON fields: `id`, `title`, `original_title`, `release_date`, `name`,
`original_name`, `first_air_date`, `number_of_seasons`. Fixtures are small
hand-trimmed responses (two or three results each).

- [ ] **Step 1: Write failing tests**

```go
func TestSearchTV(t *testing.T)
//   httptest server asserts path "/search/tv", query "query=the rockford
//   files" (decoded), header "Authorization: Bearer test-token"; serves
//   search_tv.json -> first result {ID: 2390, Name: "The Rockford Files",
//   FirstAirDate: "1974-09-13"}
func TestTVDetails(t *testing.T)     // /tv/2390 -> NumberOfSeasons 6
func TestSearchMovies(t *testing.T)  // /search/movie -> titles and dates
func TestNotFound(t *testing.T)      // server 404 -> errors.Is(err, tmdb.ErrNotFound)
func TestServerError(t *testing.T)   // server 500 -> non-nil error, not ErrNotFound
```

- [ ] **Step 2–4:** fail, implement, `just test && just lint`.

- [ ] **Step 5: Commit**

```bash
git add internal/provider/tmdb
git commit -m "tmdb: add search and details client"
```

---

### Task 3: MusicBrainz client

**Files:**
- Create: `internal/provider/musicbrainz/client.go`,
  `internal/provider/musicbrainz/client_test.go`,
  `internal/provider/musicbrainz/testdata/{search,release_group,release}.json`

**Interfaces:**
- Produces:

```go
func New(userAgent string) *Client                // base https://musicbrainz.org/ws/2
func (c *Client) WithBaseURL(u string) *Client
func (c *Client) WithInterval(d time.Duration) *Client // rate limit; default time.Second

type ReleaseGroup struct {
	ID, Title, FirstReleaseDate, PrimaryType string
	Artist string // artist-credit names joined with their joinphrases
}

func (c *Client) SearchReleaseGroups(ctx context.Context, query string) ([]ReleaseGroup, error)
//   GET /release-group?query=<escaped>&fmt=json&limit=8
func (c *Client) ReleaseGroup(ctx context.Context, id string) (ReleaseGroup, error)
//   GET /release-group/{id}?inc=artists&fmt=json
func (c *Client) ReleaseGroupOfRelease(ctx context.Context, releaseID string) (ReleaseGroup, error)
//   GET /release/{id}?inc=release-groups+artists&fmt=json, returns its "release-group"
var ErrNotFound = errors.New("musicbrainz: not found")
func EscapeQuery(s string) string
```

`EscapeQuery` backslash-escapes the Lucene specials
`+ - & | ! ( ) { } [ ] ^ " ~ * ? : \ /`. The rate limit is a mutex and the
time of the last request: each call waits until `interval` has passed,
respecting `ctx`.

- [ ] **Step 1: Write failing tests**

```go
func TestSearchReleaseGroups(t *testing.T)
//   asserts User-Agent "Magpie/test ( https://github.com/belak/magpie )",
//   fmt=json, limit=8; fixture -> {Title "Romanza", Artist "Andrea Bocelli",
//   FirstReleaseDate "1996", PrimaryType "Album"}
func TestQueryEscaping(t *testing.T)
//   EscapeQuery(`AC/DC`) == `AC\/DC`; `"Weird Al"` == `\"Weird Al\"`;
//   `R&B: Live!` == `R\&B\: Live\!`; and the server sees the escaped form
func TestArtistCredit(t *testing.T)
//   credits [{name "Simon", joinphrase " & "}, {name "Garfunkel"}] -> "Simon & Garfunkel"
func TestReleaseGroupOfRelease(t *testing.T) // release fixture -> its group's ID and title
func TestRateLimit(t *testing.T)
//   WithInterval(50ms); three calls take at least 100ms
func TestNotFound(t *testing.T)               // 404 -> ErrNotFound
```

- [ ] **Step 2–4:** fail, implement, `just test && just lint`.

- [ ] **Step 5: Commit**

```bash
git add internal/provider/musicbrainz
git commit -m "musicbrainz: add release group client"
```

---

### Task 4: Kind lookups

**Files:**
- Create: `internal/catalog/lookup.go`, `internal/kind/movie/lookup.go`,
  `internal/kind/tv/lookup.go`, `internal/kind/music/lookup.go`, and a
  `lookup_test.go` in each kind package
- Modify: `internal/kind/tv/form.go` only if needed for value names

**Interfaces:**
- Produces, in `catalog`:

```go
type Match struct {
	Provider string
	ID       string
	Title    string
	Meta     string
	Values   url.Values // add-form field names: title, year, season_count, artist
}

type Lookup interface {
	Provider() string      // "tmdb" or "musicbrainz"
	ProviderLabel() string // "TMDB" or "MusicBrainz"
	// IsRef reports whether search text is a link or ID to Fetch rather
	// than words to Search.
	IsRef(s string) bool
	Search(ctx context.Context, query string) ([]Match, error)
	Fetch(ctx context.Context, ref string) (Match, error)
}

var ErrWrongRef = errors.New("that link isn't for this kind")
```

- Produces, in kind packages (consumer-side interfaces):

```go
// movie
type TMDB interface {
	SearchMovies(ctx context.Context, q string) ([]tmdb.Movie, error)
	Movie(ctx context.Context, id int) (tmdb.Movie, error)
}
func NewLookup(c TMDB) *Lookup
func (*Lookup) ParseRef(s string) (id string, ok bool)

// tv: same shape with SearchTV / TV
// music
type MusicBrainz interface {
	SearchReleaseGroups(ctx context.Context, q string) ([]musicbrainz.ReleaseGroup, error)
	ReleaseGroup(ctx context.Context, id string) (musicbrainz.ReleaseGroup, error)
	ReleaseGroupOfRelease(ctx context.Context, id string) (musicbrainz.ReleaseGroup, error)
}
```

Mapping:
- Movie: Meta is the year (first 4 of `release_date`); Values `title`,
  `year`. Search results carry Values already (no second request needed).
- TV: Meta is "1974 · 6 seasons" after Fetch, "1974" in search results;
  Fetch sets `season_count`.
- Music: Meta "1996 · Andrea Bocelli"; Values `title`, `year`, `artist`.
  `ParseRef` accepts `musicbrainz.org/release-group/<uuid>` and
  `musicbrainz.org/release/<uuid>` (the latter fetched via
  `ReleaseGroupOfRelease`), and a bare UUID as a release group.
- TMDB `ParseRef`: `themoviedb.org/movie/<id>[-slug]` for movie,
  `themoviedb.org/tv/<id>[-slug]` for TV, and `tmdb:<id>`. Bare digits are
  searched as text, because titles like "1984" and "2012" are numbers. A
  TMDB URL for the other kind is a ref whose Fetch returns `ErrWrongRef`.
- `Fetch` of an unparseable ref returns `ErrWrongRef`.

- [ ] **Step 1: Write failing tests**

```go
func TestParseRefTV(t *testing.T)
//   "https://www.themoviedb.org/tv/1399-game-of-thrones/?language=en" -> "1399"
//   "themoviedb.org/tv/1399" -> "1399"; "tmdb:1399" -> "1399";
//   "1399" -> not ok (searched as a title);
//   "https://www.themoviedb.org/movie/603" -> not ok; "rockford" -> not ok
func TestParseRefMusic(t *testing.T)
//   release-group URL, release URL (marked as a release), bare UUID,
//   uppercase UUID normalized to lowercase
func TestTVFetchValues(t *testing.T)
//   fake TMDB returning TV{Name "The Rockford Files", FirstAirDate
//   "1974-09-13", NumberOfSeasons 6} -> Match{Provider "tmdb", ID "2390",
//   Meta "1974 · 6 seasons", Values title/year/season_count}
func TestMovieSearchMatches(t *testing.T)  // two results -> two matches with Values set
func TestMusicFetchRelease(t *testing.T)   // release URL -> ReleaseGroupOfRelease called; Values artist set
func TestFetchWrongRef(t *testing.T)       // movie URL to the TV lookup -> errors.Is(err, catalog.ErrWrongRef)
```

- [ ] **Step 2–4:** fail, implement, `just test && just lint`.

- [ ] **Step 5: Commit**

```bash
git add internal
git commit -m "kind: look up movies, tv, and music"
```

---

### Task 5: Configuration and wiring

**Files:**
- Modify: `cmd/magpie/serve.go`, `internal/web/server.go` (Config field)
- Test: `internal/web/web_test.go` (compile only; behavior is Task 6)

**Interfaces:**
- Produces: `web.Config.Lookups map[string]catalog.Lookup` (keyed by kind
  name); flag `--tmdb-token` (env `MAGPIE_TMDB_TOKEN`, default empty).

`serve` builds the MusicBrainz client always (`Magpie/` +
`versionx.Get(version)` + ` ( https://github.com/belak/magpie )`) and the
TMDB client only with a token; logs which lookups are on at Info.

- [ ] **Step 1:** add the field and wiring.
- [ ] **Step 2:** `just build && just test && just lint`; run
  `./tmp/magpie serve --help` and check `--tmdb-token` is listed.
- [ ] **Step 3: Commit**

```bash
git add cmd internal/web
git commit -m "magpie: configure provider lookups"
```

---

### Task 6: Lookup panel on the add form

**Files:**
- Create: `internal/web/lookup.go`, `internal/web/lookup.templ`,
  `internal/web/lookup_test.go`
- Modify: `internal/web/add.go`, `internal/web/add.templ`,
  `internal/web/static/style.css`, `docs/style.md`

**Interfaces:**
- Consumes: `catalog.Lookup`, `Match`, `ItemByExternalID`,
  `ItemInput.External`.
- Produces: query params on `GET /items/new`: `lookup` (search text) and
  `pick` (`<provider>:<id>`); hidden form fields `provider` and
  `external_id`; `GET /items/new?…&lookup=…` with `HX-Request` returns just
  the panel.

Behavior per spec "The add form". Details:
- Panel data: `Lookup` (nil hides the panel), `Query`, `Matches`,
  `Picked *Match`, `Existing *catalog.Item`, `Message` ("No matches. Fill
  the form in below." / "<Label> didn't answer. Fill the form in below." /
  "That link isn't for a <kind>.").
- Search text that `ParseRef` accepts goes straight to Fetch and renders
  as picked.
- Picking fills `itemFormData` from `Match.Values` (title, year,
  sort_title if present, and kind details via `Form.ParseDetails(Values)`).
- Provider calls get a 10s context from the request; errors are logged at
  Warn and shown as the message.
- On submit, `provider`/`external_id` become `ItemInput.External` when
  both are set and the provider matches the kind's lookup.
- Match rows reuse the `.result` row style under a rule; picked state is a
  panel headed "From <Label>" with "Change" (link back to the same page
  with `lookup=<title>`).

- [ ] **Step 1: Write failing tests** (fake lookups built from the kind
  packages with fake clients, wired through `web.Config.Lookups`)

```go
func TestLookupPanelSearch(t *testing.T)
//   GET /items/new?kind=tv&lookup=rockford -> panel lists "The Rockford
//   Files" with a link containing pick=tmdb%3A2390 and keeping kind
func TestLookupPickPrefills(t *testing.T)
//   GET /items/new?kind=tv&pick=tmdb:2390 -> title value "The Rockford
//   Files", year "1974", season_count "6", "From TMDB", hidden
//   external_id "2390"
func TestLookupPastedLink(t *testing.T)
//   lookup=https://www.themoviedb.org/tv/2390-the-rockford-files -> picked
func TestLookupDuplicateNotice(t *testing.T)
//   item already stored with tmdb:2390 -> "Already in the catalog." and a
//   "Go to it" link to /items/{id}; POST /items with the same
//   provider/external_id -> 303 and a second item exists
func TestLookupProviderError(t *testing.T)
//   fake client returns an error -> 200 and "TMDB didn't answer."
func TestLookupHTMXReturnsPanel(t *testing.T) // HX-Request -> no <html, has the panel
func TestNoLookupPanelWithoutProvider(t *testing.T)
//   Config.Lookups without "movie" -> GET /items/new?kind=movie has no
//   "Look up" panel; other kind -> never a panel
func TestCreateStoresExternal(t *testing.T)
//   POST /items with provider=tmdb external_id=2390 -> ItemByExternalID finds it
```

- [ ] **Step 2–4:** fail, implement, `just generate && just test && just lint`.
  Then screenshot at 375px light/dark (`scratchpad/shots`, add `lookup`
  and `pick` URLs; a fake-provider dev mode is not needed: use real
  MusicBrainz once by hand for music if network allows, otherwise rely on
  the tests) and compare with `lookup-dark-v3.html`.

- [ ] **Step 5: Commit**

```bash
git add internal/web docs/style.md
git commit -m "web: look up matches on the add form"
```

---

### Task 7: Docs

**Files:**
- Modify: `README.md` (lookup, `MAGPIE_TMDB_TOKEN` via env not flag, `.envrc`
  locally, a secret in the service environment for deployments, the
  MusicBrainz User-Agent); flag table gains `--tmdb-token`.

- [ ] **Step 1:** edit; **Step 2:** `just test`; **Step 3: Commit**

```bash
git add README.md
git commit -m "docs: document provider lookup"
```
