# Magpie: a home media catalog

Or: These Aren't the Blu-rays You're Looking For (You Already Own Them)

## Why

Kaleb tracks the household's physical media in a Google Sheet with one tab
per type: Movies, Television, Music, VeggieTales, Other, Wishlist, and
Backlog. The main use is on a phone in a thrift store, answering two
questions quickly: do we already own this, and have we ripped it? The sheet
can't express things that come up in practice, like owning most of a show
on Blu-ray but one season on DVD, or a family member (Dan) owning something.

Two earlier attempts (`~/Code/btools-ai`, `~/Code/serious`) tried to build
this as one app in a suite of homelab tools. Both stalled. The suite work
(auth provider, file browser, shared design system) took over, the seams
between packages were in the wrong places so the code was hard to follow
and extend, and the test suite became a burden. In btools-ai, for example,
TMDB lookups lived in the HTTP layer and every media type had its own
generic handler set.

This project builds one app to done first. Shared code gets pulled out for
other tools only once a second app needs it.

## Goals

- Fast title search on a phone that answers "do we own it, in what format,
  is it ripped, do we want it".
- Movies, TV, music, and a catch-all "other" kind in v1, with adding a kind
  (books, audiobooks) being one new package.
- Manual entry that's quick on a phone. Metadata providers come right after
  v1, and their design (below) is settled so v1 doesn't paint them into a
  corner.
- Ownership by household, so family can contribute later.
- Code small enough to hold in your head, with seams that match the domain.

## Non-goals for v1

- Cover art (fetched or uploaded).
- UPC lookup and barcode scanning.
- Built-in OIDC login. oauth2-proxy handles auth in v1.
- Importing the CSVs. A one-time script comes after v1 is built.
- Offline support.
- Metadata providers (TMDB, MusicBrainz). Designed below, built after v1.
- Deployment. Kaleb adds the NixOS module in nix-infra separately; the app only
  needs to run behind oauth2-proxy with its identity headers.

## Anti-goals

- A framework for a suite of tools. No shared library until two apps need it.
- A schemaless "nosql-ish" data model where nothing is typed.
- A table, handler set, and form per media type.
- An end-to-end-heavy test suite.

## Approaches considered

A fresh standalone Go app with server-rendered pages was picked. It is one
binary and one SQLite file behind the existing oauth2-proxy, with no JS
build step and no JSON API to keep in sync.

Extracting `serious-inventory` from btools-ai would have been faster to
features, but it carries the code and tests that caused the stall, plus
dependencies on the shared `toolbox` and `@belak/ui` packages.

A Go API with a TypeScript single-page app would make offline use easier,
but doubles the codebases and adds an API seam. That extra surface is what
sank the earlier attempts.

## Stack

Go, starting from the libraries `~/Code/serious` used:

- `a-h/templ` for HTML, `htmx` vendored and embedded as one static file
- `ncruces/go-sqlite3` with FTS5, `sqlc` for queries
- `belak/x` (`httpx`, `migrate`, `slogx`, `versionx`), `peterbourgon/ff/v4`
  for flags
- stdlib `net/http` routing
- `alecthomas/assert/v2` for tests

Deliberately left out: sessions and OIDC libraries (oauth2-proxy owns the
login session, see Auth), bleve (FTS5 is plenty for a few thousand items), a second SQLite
driver.

## Development setup

The repo borrows from `~/Code/serious` but keeps only what one small app
needs.

**Nix flake.** Built on flake-parts, for aarch64-linux, x86_64-linux, and
aarch64-darwin. Outputs are the `magpie` package (`buildGoModule`, version
stamped through ldflags since nix builds have no VCS info), a dev shell (go, gopls, golangci-lint, treefmt,
nixfmt, gotools, just, reflex, sqlc, templ), and `nix fmt` wired to
treefmt. The repo has a `.envrc` containing `use flake`.

**justfile.**

- `generate` runs `go generate ./...` (sqlc and templ). It's run by hand
  after changing SQL or templates, not watched.
- `build`, `test`, `lint`, `fmt`
- `run` does a `go run` of the server, passing flags through.
- `dev` runs the server under reflex, restarting on `.go` changes. Since
  generated code is Go, running `generate` by hand also restarts it.

**Migrations.** Hand-written, numbered SQL files in
`internal/store/migrations/`, applied at startup with `belak/x/migrate`.
sqlc reads the same directory as its schema, so there's no separate schema
file to keep in sync. Generated code (`*_templ.go` and sqlc output) is
committed.

**Config.** Flags with environment variable fallbacks, through `ff/v4`:
listen address, database path, identity header names, and the dev user. No
config file; a NixOS module can set everything through the environment.

**Version.** `versionx.Get(version)` returns the ldflags value when set and
the VCS revision otherwise, so `go run` and nix builds both report something
useful. It shows in the page footer and `magpie version`.

**Formatting and lint.** treefmt runs goimports and nixfmt, skipping
generated files. golangci-lint uses the same small config as serious.

**CI.** Left out for now. If it's added later, a Woodpecker pipeline like
serious's (`nix fmt -- --ci`, a generated-files check, `nix build`) is the
starting point, and Kaleb decides when.

**gitignore.** `.direnv/`, `tmp/`, `result*`, and the dev database files
under `dev/`.

## Data model

The core idea is splitting an **item** (the thing in the world, which has
metadata and is what you search for) from a **copy** (a specific physical
thing a household owns). Most items
have one copy, but this handles owning an album on CD and vinyl, two copies
of a book, or Downton Abbey on Blu-ray except season 4 on DVD. Metadata code
only touches items and ownership code only touches copies, which is the
main seam in the app.

### Items

Columns every item has: `id`, `kind`, `title`, `sort_title`, `year`
(nullable), `notes`, timestamps.

Kind-specific metadata lives in a `details` JSON column whose shape is
owned by a Go struct in that kind's package, which decodes and validates it.
Nothing in `details` is free-form. TV details include the list of seasons
that exist; music details include the artist.

A field that needs filtering or sorting gets exposed as a generated column
with an index, named `<kind>_<field>`:

```sql
music_artist TEXT GENERATED ALWAYS AS (details->>'artist') VIRTUAL
```

Promoting a field is a migration, not a data move. The kind prefix keeps
columns from colliding when two kinds use the same key with different
meanings, and makes it obvious which kind a column belongs to (it's null for
every other kind).

There are no user-defined collections in v1. The sheet's tabs map onto
things the model already has: Movies, Television, and Music are kinds,
Wishlist is wants, and Backlog is copies owned by Dan's household.
VeggieTales items are movies whose titles all start with "VeggieTales:",
so search finds them. Themed groupings come back later as tags.

The catalog is shared by every household. There's one Rocky IV item, and
Dan's DVD is a copy owned by Dan's household. "Dan's collection" is the
catalog filtered to that household's copies, and a thrift-store search for Rocky IV
shows that Dan has it. Separate catalogs per household would duplicate
items and metadata and hide that.

### Copies

`id`, `item_id`, `household_id`, `format` (nullable), `notes`, plus a
`details` JSON column owned by the kind. Formats are a fixed list per kind,
in code: Blu-ray, 4K, DVD, VHS, Digital, Other for video; CD, Vinyl,
Cassette, Digital, Other for music. A kind with no formats leaves it null.
There are no user-defined formats in v1, because free text drifts
("Bluray", "blu-ray", "BD") and breaks filtering. "Other" plus the copy's
notes covers the odd case; adding a format is a one-line change.

Ripped status lives on the copy, since ripping a Blu-ray after upgrading
from DVD is a fact about the new copy. Movie and music copies have
`{"ripped": bool}`. Each TV copy is one season, with its own format and
ripped flag, so a box set of seasons 1-3 is three copies:

```json
{"season": 4, "ripped": true}
```

An item is owned when it has at least one copy. For TV, the season table on
the item page is computed from the copies; it could later come from
provider metadata too.

### Wants

A `wants` table: `item_id`, `household_id`, `note`, and a kind-owned
`details` JSON column, unique on `(item_id, household_id)`. This covers the
sheet's Wishlist tab (something wanted and not owned, with the requester
being the household) and upgrades (owned on DVD, wanted on Blu-ray, with
the note saying so). TV wants list seasons: `{"seasons": [4]}`.

Owned and wanted are independent. Downton Abbey with all seasons on Blu-ray
except season 4 on DVD, and season 4 wanted on Blu-ray, renders as:

```
Downton Abbey
Season  Owned  Format   Ripped  Wanted
1       ✓      Blu-ray  ✓
...
4       ✓      DVD      ✓       ✓
5       ✓      Blu-ray  ✓
6       ✓      Blu-ray

Arrested Development
1-3     ✓      DVD      ✓
4-5     -                            (not owned, not wanted: just a gap)
```

### Households and users

Copies and wants belong to a **household**, not a person, because Kaleb and
Sereina share everything. Dan is a separate household. Households are just a
name.

A **user** is a login: `id`, `subject` (the OIDC subject), `email`,
`name`, `household_id`. Several users can share a household: Kaleb and
Sereina each have their own Pocket ID account, and both users point at the
same household. Users don't own anything directly. Every logged-in
user can see and edit the whole catalog in v1, since this is family.

New copies and wants default to the current user's household. If individual
ownership inside a household is ever needed, that's a later membership
table, not a v1 concern.

## Kinds

Layers that only depend downward:

```
internal/kind/movie     Details structs, validation, formats, search text,
internal/kind/tv        and templ form fields for one kind.
internal/kind/music
internal/kind/other

internal/catalog        Items, copies, wants, households, search. Talks to
                        kinds through a small interface; never imports one.

internal/store          sqlc queries, migrations, FTS maintenance.
internal/web            Handlers, pages, identity middleware.
cmd/magpie              Flags, wiring, the kind registry.
```

Roughly, the interface in `catalog`:

```go
type Kind interface {
	Name() string
	Formats() []string
	DecodeDetails(json.RawMessage) (Details, error)  // validates
	DecodeCopy(json.RawMessage) (CopyDetails, error)
	DecodeWant(json.RawMessage) (WantDetails, error)
	SearchText(Details) []string
}
```

Adding a kind is one package plus one line in the registry in `cmd`.
`catalog.SortTitle` drops a leading "The" or "A" and similar; the user can
change `sort_title` freely (Harry Potter and the Sorcerer's Stone sorts as
"Harry Potter 1").

## Metadata providers (after v1)

Superseded by `2026-12-10-provider-lookup-design.md`: a match only
pre-fills the add form and the item remembers its provider ID. The
fetched/overrides/refresh design below was dropped.

Not built in v1, but settled here so v1's model leaves room. Adding it
means a migration for the columns and table below plus new packages; v1
code doesn't change shape.

**Packages.** `internal/provider/tmdb` and `internal/provider/musicbrainz`
are API clients only. They return their own types (`tmdb.Movie`,
`musicbrainz.Release`) and know nothing about items. Each kind maps
provider types into its own details with a small function like `fromTMDB`.
There's no generic intermediate "Album" type; a second provider feeding a
kind gets a second mapping function. `web` never imports a provider.

**Interface.** Kinds with a provider also implement:

```go
type Lookup interface {
	Search(ctx context.Context, query string) ([]Candidate, error)
	Fetch(ctx context.Context, provider, id string) (Fetched, error)
	ParseRef(input string) (provider, id string, ok bool)
}
```

`Candidate` carries the provider, external ID, title, year, and a one-line
disambiguation the kind chooses (director for movies; label, country, and
format for an album pressing). `Fetched` carries the core fields, the
kind's details, and any extra external IDs. `ParseRef` accepts a pasted ID
or URL (a MusicBrainz release URL, a TMDB URL) so a specific release can be
looked up directly instead of searched for, which matters for MusicBrainz
where one album has many near-identical pressings.

**Provider IDs.** `item_external_ids (item_id, provider, external_id)`,
unique on `(provider, external_id)`. An item can have IDs from several
providers (TMDB and IMDb, say). This drives refresh and catches duplicates:
picking a search result for something already in the catalog says so before
a second item is created.

**Overrides.** Each item gains:

- `fetched`: the last provider result, mapped to the kind's fields.
- `overrides`: only the fields the user changed, with their values.
- The effective values (fetched with overrides on top) stay in the normal
  columns and `details`, so search, sorting, and indexes never think about
  the merge.

Merging works on whole fields: the core fields (`title`, `sort_title`,
`year`) and the top-level keys of `details`. A season list is overridden as
a unit. The merge is one function in `catalog`.

Nobody locks fields by hand. On save, any field that differs from `fetched`
becomes an override; setting it back, or the "reset" link next to it,
clears it. Edited fields get a small marker in the form. A Harry Potter
`sort_title` of "Harry Potter 1" survives every refresh. Overriding an
album's artist from "Jonathan Stout and his Campus Five" to "Jonathan
Stout" keeps that value while the tracklist or label still update.

**Flows.**

- **Add:** type a title (or paste an ID or URL), candidates appear via
  htmx, pick one, the edit form opens prefilled, save. "No match" opens a
  blank form, which is the v1 add flow.
- **Refresh:** fetch the same external ID again and preview the fields that
  would change, with overridden fields listed as kept, each with a checkbox
  to drop the override. Confirm to apply.
- **Rematch:** search again (or paste an ID) to pick a different
  candidate, then the same preview. Items entered by hand have no
  `fetched`, so all their values count as overrides and the first match
  uses the preview to choose which to keep.

Config gains a TMDB API key flag. Clients get tested against a local
`httptest` server and mappings against recorded fixtures.

## Search

One FTS5 table indexed on title text plus whatever each kind returns from
`SearchText` (the artist for music, for example). The FTS row is written in
the same transaction as the item, from Go, so the kind decides what's
searchable rather than SQL triggers.

Search and list pages filter by kind (just books, just movies) and by
household (what Dan owns). Those two filters cover "one media type at a
time" in a thrift store and "whose stuff is this" without a collection
object.

Results are grouped by item and show a one-line summary built from copies
and wants, one line per household, e.g. "Yours: Blu-ray · ripped" or
"Yours: Blu-ray S1-3, S5-6 · DVD S4 · not ripped: S6 · wanted: S4", so a
phone screen answers the thrift-store question without opening the item.

With no search text, the page lists everything (narrowed by the kind and
household filters). Text searches show the best 50 matches and say when
there are more.

## Web and htmx

The design pass (`2026-12-10-design-pass-design.md`) replaced the TV season
table with one copies table, made each TV wishlist entry one season, and
moved visual rules to `docs/style.md`; it takes precedence over this
section where they differ.

Every page works as plain links and forms. htmx improves a few places:

- live search (`hx-get` with a short delay, swapping the results list and
  replacing the URL rather than adding history entries)
- editing a copy in place; saving also refreshes the TV season table

Markup is semantic HTML: `header`, `nav`, `main`, `footer`, real `label`s
on every form field, `table` for tabular data like the season grid, `dl` for
an item's fields, `button` for actions and `a` for navigation. The CSS
styles elements rather than classes, so a class only shows up when an
element genuinely needs to look different from others of its kind.

Form errors show beside the field they belong to. Kinds render their own
fields, so they're handed the error for those fields too.

templ components follow two rules. A piece of a page becomes a component
when htmx swaps it (search results, a copy row, a season row) or when it's
used in more than one place (the layout, the copies/wants summary line). Otherwise it stays inline in its page.

Components get pulled out of pages after the repetition shows up, never
built ahead of time. Nobody writes a `Button` or `Card` component because
a page might want one someday; plain elements plus the element-level CSS
cover that. Designing a component set up front is how btools-ai's
`@belak/ui` grew into its own project.

A fragment is always the same templ component the full page renders, so
there's no duplicated markup. Handlers check `HX-Request` to decide whether
to send the page or the component. Anything that needs real client-side
state gets a small standalone JS file rather than stretching htmx; v1
shouldn't need any.

## Auth

v1 runs behind oauth2-proxy and Pocket ID, the same way inkheart is set up
in `~/Code/infra/nix-infra`. The app listens on localhost and trusts the
identity headers from oauth2-proxy (header names are configurable).

There are no sessions in the app. oauth2-proxy owns the login session (its
own cookie), and every request that reaches magpie carries the identity
headers. The app looks the user up per request and keeps no state of its
own between requests.

Without its own sessions the app still needs CSRF protection for form
posts, since a browser would send oauth2-proxy's cookie along with a forged
cross-site request. Go's `http.CrossOriginProtection` (stdlib, based on the
`Sec-Fetch-Site` header) wraps the mux and covers that without tokens in
forms.

An identity middleware in `web` reads the headers and puts a user into the
request context. Users are keyed by OIDC subject rather than email, so a
later built-in OIDC middleware can drop in and set the same context without
the rest of the app changing. A dev flag supplies a fake user locally.

A user seen for the first time is created on that request and sent to a
page to pick or create their household.

## Testing

Unit tests for kinds (decode, validate, sort titles, search text) and for
`catalog` logic like the TV season table and summary lines. Boundary tests
for `store` against a real SQLite file. Web tests run handlers in process
and check single behaviors (a page renders, a form error lands by its
field, a cross-origin post is rejected) rather than long workflows; logic
belongs in the catalog and kind tests.

## Follow-ups after v1

- One-time CSV import script (the TV "seasons owned" notes parse where
  they're plain, otherwise stay as notes).
- TV specials: accept season 0 for copies and wishlist entries (TMDB files
  specials as season 0), with "Specials" or "S" typed in a season field
  meaning season 0, and "Specials" shown in season columns and summaries.
- Lookup on the edit form, using the stored provider ID.
- Cover art: fetch and store on disk by content hash, then uploads.
- UPC lookup for kinds with a decent barcode source (MusicBrainz, Open
  Library), then camera scanning.
- Built-in OIDC.
- Book and audiobook kinds.
- Tags on items (VeggieTales, Christmas, kids).
- Collections, if tags and filters turn out not to be enough.
- Private catalogs per user or household that can be shared with others,
  for when this is used beyond family.

## Calls made in this doc, open to change

- Name and binary `magpie`, module `github.com/belak/magpie`.
- Item and copy as the two core nouns. "Release" is reserved for a possible
  middle level later (a specific product or pressing, holding format and
  UPC) if providers or barcode lookup make it worthwhile. Go code avoids
  naming variables `copy`, which would shadow the builtin.
- v1 kinds are movie, TV, music, and other; books and audiobooks follow.
- Every logged-in user sees and edits everything.
- First login creates the user and asks for a household.
- Styling starts nearly bare: semantic HTML, a viewport meta tag,
  `color-scheme: light dark` for light and dark mode, a max-width content
  column, a sticky footer, and tables wrapped to scroll sideways on narrow
  screens. One small embedded CSS file, no framework, no build step. Real
  styling comes later.
- Colors come from the Modus themes in two layers of CSS custom
  properties. The palette layer uses Modus's own names (`--modus-bg-main`,
  `--modus-fg-dim`, `--modus-blue`, and so on), with Operandi values by
  default and Vivendi values in a `prefers-color-scheme: dark` block,
  copied from `~/Code/btools-ai/ui/docs/modus-themes-palette.md`. The
  semantic layer (`--color-bg`, `--color-bg-alt`, `--color-text`,
  `--color-text-muted`, `--color-border`, `--color-link`, `--color-focus`,
  `--color-danger`, `--color-success`, `--color-warning`) points at palette
  variables, and the rest of the CSS only uses semantic names. Another color
  scheme later means a new palette block and remapping, nothing else.
- Hand-written numbered migrations applied with `belak/x/migrate`, read
  by sqlc as its schema.
- Flags and environment variables only, no config file.
- No Caddy in local dev.

## Left to the builder

Exact table and column names, URL layout, page design within the CSS
choice, and which fields each kind's details struct carries beyond the ones
named here.
