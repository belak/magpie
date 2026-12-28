# Magpie

A catalog of the physical media a family owns, built to answer one question
quickly from a phone in a thrift store: do we already have this, in what
format, and have we ripped it?

Magpie tracks **items** (a movie, a show, an album, anything else) and the
**copies** each household owns. Copies have a format and a ripped flag, and
each TV copy is one season. Households keep a **wishlist** of items, or
specific seasons, they're looking for. A wishlist entry can specify a
format, a note, or neither. The add page saves an item along
with your household's copies of it, added the same way as on the item's
page, and "Save and add another" returns to it for the next one. Wishlist
entries are added on the item's page. The catalog is shared: members can
add titles, edit their metadata, and see every household's copies and
wishlist entries. On item pages and in the tools, members can add, edit,
or remove only their own household's copies and wishlist entries. The
catalog filter changes what you see, not where new copies or wishlist
entries go. **Show → Owned** keeps only items with a copy in the selected
household, or in any household when **Everyone** is selected.

Under **Tools**, **Rip Needed** lists your household's unripped copies,
including individual TV seasons. Edit a copy inline to mark it ripped
and remove it from the list.
**Find upgrades** suggests better formats for copies your household owns.
Review a suggestion inline, change the preselected format if needed, and
add a note before saving it to your wishlist. Already-wishlisted items
and seasons are skipped, and nothing is added automatically.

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

### Household membership

Have each new user sign in once. Magpie creates their local account and
shows a pending page with their user ID. Until an operator assigns them
to a household, they can't browse or make changes. Existing memberships
are kept.

Run these commands locally on the host with the database, as the same user
as the server. Each command requires the path of an existing database on
the command line, and applies any pending migrations to it. `users` lists
local user IDs and current household IDs (or `pending`):

```sh
magpie admin users /var/lib/magpie/magpie.db
magpie admin households /var/lib/magpie/magpie.db
magpie admin create-household /var/lib/magpie/magpie.db 'North Shelf'
magpie admin assign /var/lib/magpie/magpie.db 5 2
```

In the example, `5` is the user's local ID and `2` is the destination
household ID. Use the IDs from your database, not a name or email. Identify
people by email or subject, since a name may not be verified.
`assign` also reassigns existing members. After assignment, the user can
reload the pending page and enter the catalog without signing in again.

For local development, `just run` starts the server with `--dev-user dev`.
Open `http://127.0.0.1:8080` once to create the `dev:dev` account, then
run `just build` in a second terminal. Use `tmp/magpie admin` with
`dev/magpie.db` in the commands above to create a household and assign the
dev user. Reload the browser to enter the catalog.

### Catalog maintenance

Only a local operator can transfer a copy or delete a shared title:

```sh
magpie admin transfer-copy /var/lib/magpie/magpie.db 12 2
magpie admin delete-item /var/lib/magpie/magpie.db 7 DELETE
```

The first command moves copy `12` to household `2` without changing its
format, notes, or ripped status. Item IDs appear in their URLs (`/items/7`),
and copy IDs appear in their owners' edit URLs (`/copies/12/edit`). To find
copy IDs for a title directly in SQLite, open the database read-only and
run `SELECT id, household_id, format FROM copies WHERE item_id = 7;`.
The second command needs the literal `DELETE` and removes item `7` and
**every household's copies and wishlist entries** for that title.

## Looking things up

The add page can look items up and fill in the form: movies and TV on
[TMDB](https://www.themoviedb.org/), music on
[MusicBrainz](https://musicbrainz.org/). Search by title, or paste a link
to the exact movie, show, album, or pressing. Picking a match fills in the
title, year, artist, or season count, and the item remembers the match so
adding it again says it's already in the catalog.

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
