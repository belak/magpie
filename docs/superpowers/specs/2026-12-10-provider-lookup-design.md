# Magpie Provider Lookup

Or: So Long, and Thanks for All the Metadata

## Why

Adding an item means typing its title, year, and details by hand. On a
phone that's slow and error-prone, and TV shows need their season count
entered before the copies table can show what's missing. Looking an item up
on TMDB or MusicBrainz and picking the right match should fill the form in.

The original design (`2026-12-09-magpie-design.md`, "Metadata providers")
also stored the fetched data, tracked manual overrides, and supported
refresh and rematch. That is more machinery than the few fields Magpie
keeps need. This design replaces it: a match pre-fills the form, and the
item remembers which match it came from. Nothing else is stored or kept in
sync.

## Goals

- Look up movies and TV on TMDB and music on MusicBrainz from the add form,
  by title or by a pasted link or ID.
- Picking a match fills Title, Year, Sort title, and the kind's own fields:
  number of seasons for TV, artist for music. Everything stays editable.
- Picking a match that's already in the catalog says so and links to it.
- Works without JavaScript; htmx makes search update as you type.

## Non-goals

- Refresh, rematch, stored provider data, or override tracking.
- Cover art, UPC lookup, barcode scanning.
- Lookup when editing an existing item (it can come later; the stored ID
  makes it possible).
- Book and audiobook providers.

## Approaches considered

Server-side lookup was picked: the add form talks to Magpie, Magpie talks
to the provider, and each kind turns provider results into its own form
values. The TMDB token stays on the server and pages work without
JavaScript.

Calling provider APIs from the browser would expose the TMDB token and need
real client-side code, which Magpie avoids.

The original fetched-data-and-overrides design was dropped as more than a
pre-fill needs.

## How it works

### Providers

`internal/provider/tmdb` and `internal/provider/musicbrainz` are API clients
that return their own types and know nothing about items.

- **TMDB:** search movies, search TV, get a movie, get a TV show (for its
  season count). Auth is the v4 "API Read Access Token" as a bearer token.
- **MusicBrainz:** search release groups (albums, not individual
  pressings), get a release group, get a release (a pasted pressing link
  resolves to its release group). Requests carry
  `User-Agent: Magpie/<version> ( https://github.com/belak/magpie )` and are
  limited to one per second, as MusicBrainz asks.
- Both use a 10 second timeout and take a base URL so tests can point them
  at a local `httptest` server.

### Kinds

A kind that supports lookup also implements:

```go
// in catalog
type Lookup interface {
	Provider() string // "tmdb", "musicbrainz"; also the stored provider name
	Search(ctx context.Context, query string) ([]Match, error)
	// Fetch takes an ID or a pasted provider URL.
	Fetch(ctx context.Context, ref string) (Match, error)
	IsRef(s string) bool // a link or ID to Fetch rather than words to Search
}

type Match struct {
	Provider string
	ID       string     // the provider's ID, as stored
	Title    string
	Meta     string     // "1974 · 6 seasons", "1997 · Andrea Bocelli"
	Values   url.Values // form values to pre-fill: title, year, season_count, artist
}
```

`Values` uses the add form's own field names, so pre-filling is the same
code path as reading a submitted form. Search results may have empty
`Values`; `Fetch` fills them (TV needs a second request for the season
count). Movie and TV wrap the TMDB client, music wraps MusicBrainz, other
has no lookup. Without a TMDB token, movie and TV are constructed without a
lookup and the add form shows no lookup panel for them.

### Remembering the match

A migration adds `item_external_ids (item_id, provider, external_id)`, with
`item_id` cascading on delete and `(provider, external_id)` unique. The add
form carries the picked match as hidden `provider` and `external_id`
fields; `CreateItem` stores them in the same transaction. The service gains
`ItemByExternalID(ctx, provider, id) (Item, error)` for the duplicate check.

### The add form

Both destinations (collection and wishlist) get the lookup when the
current kind has one. The panel sits between the kind links and the item
panel.

- **Searching:** a "Look up" panel with a search box (pre-filled from the
  title) and a Search button, then the hint "Searches TMDB. A TMDB link or
  ID works too." (MusicBrainz for music). Submitting is a GET of the same
  page with `lookup=<query>`; htmx swaps just the panel as you type. A
  query that looks like a link or bare ID goes straight to Fetch.
- **Matches:** rows under a rule, each a link with the title and the
  `Meta` line. A link is the same page with `pick=<provider>:<id>`, keeping
  `to`, `kind`, and `title`.
- **After picking:** the server calls Fetch and renders the form with
  `Values` filled in. The panel collapses to "From TMDB" with a "Change"
  link in its header and the match's title and meta line in its body.
- **Already in the catalog:** if `ItemByExternalID` finds the match, the
  same panel adds a line under a rule: "Already in the catalog." with
  "Add a copy to it" (or "Add it to the wishlist" on the wishlist form)
  linking to the existing item's add page. The form still submits if the
  person wants a second item anyway, without storing the duplicate ID.
- **Nothing found:** "No matches. Fill the form in below."
- **Provider trouble:** a timeout or error renders "TMDB didn't answer.
  Fill the form in below." in the panel. Never a 500.

The mockups are in `.superpowers/brainstorm/22281-1796897043/content/`
(not committed); `lookup-dark-v3.html` is final.

### Config

`--tmdb-token` / `MAGPIE_TMDB_TOKEN`. The README says to use the
environment variable (flags show up in `ps`), points at `.envrc` for local
development, and notes that deployments load it from a secret into the
service environment. MusicBrainz needs no configuration.

## Testing

- Provider clients: request shape and parsing against `httptest` servers
  serving recorded JSON fixtures in `testdata/`; the MusicBrainz client's
  User-Agent and rate limit.
- Kinds: mapping fixtures to `Match` (meta line, `Values`), and parsing
  pasted URLs and IDs.
- Store/service: external IDs saved with the item, unique per provider,
  removed with the item; `ItemByExternalID`.
- Web: with a fake `Lookup`, the panel lists matches, `pick` pre-fills the
  form, a duplicate shows the notice, a provider error shows the message
  and still returns 200, and a kind without lookup shows no panel.

No test calls the real TMDB or MusicBrainz APIs.

## Calls made in this doc, open to change

- Music searches release groups; pasted release links resolve to their
  group.
- Bare numbers are searched as titles ("1984", "2012"), so a TMDB ID needs
  its link or a `tmdb:` prefix. MusicBrainz IDs (UUIDs) work bare.
- A duplicate warns but doesn't block a second item.
- The wishlist form gets the same lookup.
- No lookup on the edit form yet.

## Left to the builder

Exact TMDB and MusicBrainz endpoints and fields, URL parsing details, how
many matches to show (around 8), and how the rate limiter is built.
