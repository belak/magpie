# Magpie

A catalog of the physical media a family owns, built to answer one question
quickly from a phone in a thrift store: do we already have this, in what
format, and have we ripped it?

Magpie tracks **items** (a movie, a show, an album, anything else) and the
**copies** each household owns. Copies have a format and a ripped flag, and
each TV copy is one season. Households keep a **wishlist** of items, or
specific seasons, they're looking for. A wishlist entry can specify a
format, a note, or neither, and adding one identical to an entry you
already have changes nothing. The catalog is shared: members can
add titles, edit their metadata, and see every household's copies and
wishlist entries. Adding a copy, on the site or with `magpie admin import`,
takes your household's matching wishes off its wishlist: ones for that
format or any format, and for TV that season. A wish for a whole show stays
until you own every season. On item pages and in the tools, members can add, edit,
or remove only their own household's copies and wishlist entries. The
catalog filter changes what you see, not where new copies or wishlist
entries go. **Show → Owned** keeps only items with a copy in the selected
household, or in any household when **Everyone** is selected. With a
household selected, **Everything** is what it owns or wants.

Search ignores punctuation, accents, and most spacing, so "spiderman" finds
*Spider-Man*, and a year narrows it down ("arrival 2016"). Exact titles come
first. Each result says what your household has and hasn't ripped, what
other households have, and what you want. Titles that match the search but
not the filters are listed below the results with the reason, and the last
row adds the search text as a new title.

To add something, pick its match, choose a format, and press **I own
this** or **Wishlist it**. The format starts on the one you wished for,
then the one your other copies of that show are in, then the last one you
used for that kind. A new copy
isn't ripped; change that on the item's page. The confirmation offers
**Undo** for an hour, or until Magpie restarts. It reverses the whole save,
including a title it created and any wishes it took off your wishlist.

For TV, also pick the seasons. The page stays open after each save, so a
set in mixed formats takes one save per format. **All**, then **Wishlist
it**, saves one wish for the whole show. A show without a season count asks
for it first, and saves it to the shared title.

**Wishlist** in the header lists what your household is looking for, with
a filter by kind. **Got it** opens the page for adding a copy, with the
wish's format and season filled in.

An item's page lists every household's copies and wishes. On a show, a
season only another household owns has an **Add** link for your own copy,
and seasons nobody owns share one row that opens the season grid.

Under **Tools**, **Rip Needed** lists your household's unripped copies,
including individual TV seasons, with a filter by kind. **Mark ripped**
takes one tap, and the copy keeps its place in the list, with **Undo**,
until you leave the page.
**Find upgrades** suggests better formats for copies your household owns.
Review a suggestion inline, change the preselected format if needed, and
add a note before saving it to your wishlist. Already-wishlisted items
and seasons are skipped, and nothing is added automatically. **Dismiss**
hides a suggestion from your household for good; **Undo** is there until
you leave the page.
**Missing seasons** lists shows your household owns part of, with the
seasons it doesn't have, skipping any already on your wishlist. Each opens
the season grid. It compares against the number of seasons saved on the
show, so update that when a new one comes out.
**Duplicate copies** lists items and seasons your household has more than
one copy of, with repeats of the same format separate from copies in
different formats. It doesn't look for titles that are in the catalog
twice.

The design lives in
[docs/superpowers/specs/2026-12-09-magpie-design.md](docs/superpowers/specs/2026-12-09-magpie-design.md),
with the visual design and later changes in
[docs/superpowers/specs/2026-12-10-design-pass-design.md](docs/superpowers/specs/2026-12-10-design-pass-design.md).
How Magpie looks is written down in [docs/style.md](docs/style.md).

## Development

Tools come from the Nix dev shell (`direnv allow`, or `nix develop`).

```sh
just run       # serve on 127.0.0.1:8080 with a dev user and dev/magpie.db
just dev       # same, restarting on Go, CSS, and JS changes
just test
just lint
just generate  # after editing .sql or .templ files; generated code is committed
```

## Bulk import

Open **Tools → Bulk import** (`/import`) to paste lines from a spreadsheet:
`year, title` for movies or `year, artist, title` for music. Only members
of your household can see or manage your queue. Confirming a line can
reuse a shared title, but adds the copy to your household. Choose one
format and ripped setting for the whole paste. The year is optional,
though lines without one match far less often. Magpie looks each line up
in the background and proposes a match when exactly one result has the
same title within a year. Nothing is added until it's confirmed:
proposals are listed beside the lines as
pasted to confirm in bulk, and anything needing changes, or without a
match, opens on the add page. Lookups are spaced out, and back off when a
provider fails or asks Magpie to slow down. It's meant for loading an
existing collection once; the design is in
[docs/superpowers/specs/2026-12-20-guided-import-design.md](docs/superpowers/specs/2026-12-20-guided-import-design.md).

## Running

Magpie has no login of its own. It expects to sit behind
[oauth2-proxy](https://oauth2-proxy.github.io/oauth2-proxy/) (or anything
that sets the same headers) and trusts the identity headers on every
request, so it should only listen on localhost.

```sh
magpie serve --db /var/lib/magpie/magpie.db
```

| Flag             | Environment            | Default                          |
| ---------------- | ---------------------- | -------------------------------- |
| `--listen`       | `MAGPIE_LISTEN`        | `127.0.0.1:8080`                 |
| `--db`           | `MAGPIE_DB`            | `magpie.db`                      |
| `--user-header`  | `MAGPIE_USER_HEADER`   | `X-Forwarded-User`               |
| `--email-header` | `MAGPIE_EMAIL_HEADER`  | `X-Forwarded-Email`              |
| `--name-header`  | `MAGPIE_NAME_HEADER`   | `X-Forwarded-Preferred-Username` |
| `--dev-user`     | `MAGPIE_DEV_USER`      | unset; development only          |
| `--tmdb-token`   | `MAGPIE_TMDB_TOKEN`    | unset; movie and TV lookup off   |
| `--log-format`   | `MAGPIE_LOG_FORMAT`    | `json`                           |
| `--log-level`    | `MAGPIE_LOG_LEVEL`     | `info`                           |

### Households

Each new user gets their own household the first time they sign in, named
after them, and can start using Magpie right away. Anyone the proxy lets
in can browse the catalog and edit shared titles, so limit who can sign in
there. Members can't change households themselves; an operator does it.

Run these commands locally on the host with the database, as the same user
as the server. Each command requires the path of an existing database on
the command line, and applies any pending migrations to it. Changes show
up the next time a page loads.

```sh
magpie admin users /var/lib/magpie/magpie.db
magpie admin households /var/lib/magpie/magpie.db
magpie admin rename-household /var/lib/magpie/magpie.db 2 'North Shelf'
```

`users` and `households` list the IDs the other commands take. Identify
people by email or subject, since a name may not be verified.

To put someone and everything they've added into another household, merge
theirs into it:

```sh
magpie admin merge-households /var/lib/magpie/magpie.db 3 2 MERGE
```

This moves household `3`'s members, copies, wishlist entries, dismissed
upgrades, and import lines into household `2`, then deletes household `3`.
If both queued the same import line, household `2`'s is kept. It needs the
literal `MERGE`, because Magpie doesn't record who came from where.

To move one person and leave the collection behind, use `assign` with
their user ID and the destination household:

```sh
magpie admin assign /var/lib/magpie/magpie.db 5 2
```

To split a household, create a new one, assign people to it, and transfer
what's theirs. `collection` lists a household's copy and wishlist IDs:

```sh
magpie admin create-household /var/lib/magpie/magpie.db 'South Shelf'
magpie admin assign /var/lib/magpie/magpie.db 5 4
magpie admin collection /var/lib/magpie/magpie.db 2
magpie admin transfer-copy /var/lib/magpie/magpie.db 12 4
magpie admin transfer-wish /var/lib/magpie/magpie.db 8 4
```

Transfers don't change a copy's format, notes, or ripped status, or a
wishlist entry's details.

### Importing a reviewed spreadsheet

`import` adds a CSV of movies, shows, and albums, each with its TMDB or
MusicBrainz link, to a household. Movies and shows need
`MAGPIE_TMDB_TOKEN`. It only previews unless given `--apply`:

```sh
magpie admin import /var/lib/magpie/magpie.db 2 review.csv
magpie admin import --apply /var/lib/magpie/magpie.db 2 review.csv
```

The CSV needs a header row with these columns; any others are ignored:

- `kind`: `movie`, `tv`, or `music`. Other kinds are skipped.
- `title`: only used in messages. The saved title comes from the link.
- `link`: the TMDB page, or the MusicBrainz release group or release.
- `format`: such as `DVD`, `Blu-ray`, `4K`, `CD`, or `Vinyl`.
- `ripped`: `TRUE`, `FALSE`, or `PARTIAL`.
- `seasons` (optional): seasons owned, like `1,5-13`. Blank means every
  season. Each season becomes its own copy.
- `ripped_seasons` (optional): which seasons are ripped when `ripped` is
  `PARTIAL`.
- `row`, `notes`, and `follow_up` (optional): a row with anything in
  `follow_up` is skipped.

Copies the household already has, by format and season, aren't added
again, so it's safe to rerun after filling in more rows. If any row has a
problem, nothing is saved. A row whose site doesn't answer is skipped
instead; run it again to add it. MusicBrainz allows one lookup a second, so
a few hundred albums take several minutes.

### Deleting a shared title

A title with no copies or wishes from any household has a **Delete this
title** link on its edit page. Only a local operator can delete one that's
in use:

```sh
magpie admin delete-item /var/lib/magpie/magpie.db 7 DELETE
```

It needs the literal `DELETE` and removes item `7` and **every household's
copies and wishlist entries** for that title. Item IDs appear in their
URLs (`/items/7`).

## Looking things up

The add page looks titles up: movies and TV on
[TMDB](https://www.themoviedb.org/), music on
[MusicBrainz](https://musicbrainz.org/). Search by title, or paste a link
to the exact movie, show, album, or pressing. Matches already in the
catalog say who has them. On the import form, picking a match fills
in the details, replacing the search text and anything an earlier pick
filled in, but not what you typed. If nothing matches, enter the title by
hand; Magpie points out an item with the same title and year. The item
remembers the match, so its page links back to TMDB or MusicBrainz. Adding
the same match again puts your copies and wishlist entries on the existing
item and leaves its details as they are.

Music lookup needs no setup. Requests identify Magpie as
`Magpie/<version> ( https://github.com/belak/magpie )` and are spaced at
least a second apart, as MusicBrainz asks.

Movie and TV lookup needs a TMDB "API Read Access Token" (the long v4
token from your TMDB account's API settings). Set it in the environment
rather than with the flag, since flags show up in `ps`:

```sh
# .envrc, for local development with direnv
export MAGPIE_TMDB_TOKEN=...
```

For a deployment, keep the token in a secret and load it into the
service's environment (for example with systemd's `EnvironmentFile`).
Without it, movies and TV are entered by hand.
