# Magpie

A catalog of the physical media a family owns, built to answer one question
quickly from a phone in a thrift store: do we already have this, in what
format, and have we ripped it?

Magpie tracks **items** (a movie, a show, an album, anything else) and the
**copies** you own of them. Copies have a format and a ripped flag, and
each TV copy is one season. Anything filed under Other has only a note.
There's also a **wishlist** of items, or specific seasons, you're looking
for. A wishlist entry can specify a format, a note, or neither, and adding
one identical to an entry you already have changes nothing.

Every item belongs to a **collection**, which holds one kind of thing:
movies, TV, music, or other. A collection is private: only its members can
see it. **Editors** can add, edit, or delete what's in it, and **viewers**
can only look. The same movie can be in two collections, and each has its own
details, copies, and wishes.

Adding a copy, on the site or with `magpie admin import`, takes matching
wishes for that item off the wishlist: ones for that format or any format,
and for TV that season. A wish for a whole show stays until you own every
season.

The home page lists your collections together, or one of them with the
**Collection** filter. **Show → Owned** keeps only items with a copy.

Search ignores punctuation, accents, and most spacing, so "spiderman" finds
*Spider-Man*, and a year narrows it down ("arrival 2016"). Exact titles come
first. Each result says what you have and haven't ripped and what you want,
or names the collection when it's someone else's. Titles that match the
search but not the filters are listed below the results with the reason,
and the last row adds the search text as a new title to one of your
collections.

To add something, choose a collection, pick its match, choose a format, and
press **I own this** or **Wishlist it**. Magpie only asks for a collection
when you're in several and didn't start from one. The format starts on the
one you wished for, then the one your other copies of that show are in,
then the last one used in that collection. A new copy isn't ripped; change
that on the item's page. The confirmation offers **Undo** for an hour, or
until Magpie restarts, and only to whoever saved it. It reverses the whole
save, including a title it created and any wishes it took off the wishlist.

For TV, also pick the seasons. The page stays open after each save, so a
set in mixed formats takes one save per format. **All**, then **Wishlist
it**, saves one wish for the whole show. A show without a season count asks
for it first, and saves it to the title.

**Wishlist** in the header lists what you're looking for in all your
collections, with a filter by collection. **Got it** opens the page for
adding a copy, with the wish's format and season filled in.

An item's page lists its copies and wishes. On a show, seasons in a row
without a copy share one line that opens the season grid.

**Tools** also cover all your collections. **Rip Needed** lists your
unripped copies, including individual TV seasons, with a filter by
collection. **Mark ripped** takes one tap, and the copy keeps its place in
the list, with **Undo**, until you leave the page.

**Find upgrades** suggests better formats for copies you own. Review a
suggestion inline, change the preselected format if needed, and add a note
before saving it to your wishlist. Already-wishlisted items and seasons are
skipped, and nothing is added automatically. **Dismiss** hides a suggestion
from the collection's members for good; **Undo** is there until you leave
the page.

**Missing seasons** lists shows you own part of, with the seasons you don't
have, skipping any already on your wishlist. Each opens the season grid. It
compares against the number of seasons saved on the show, so update that
when a new one comes out.

**Duplicate copies** lists items and seasons you have more than one copy of,
with repeats of the same format separate from copies in different formats.
It doesn't look for titles that are in Magpie twice.

The design lives in
[docs/superpowers/specs/2026-12-09-magpie-design.md](docs/superpowers/specs/2026-12-09-magpie-design.md),
with the visual design and later changes in
[docs/superpowers/specs/2026-12-10-design-pass-design.md](docs/superpowers/specs/2026-12-10-design-pass-design.md).
Collections are described in
[docs/superpowers/specs/2026-12-31-collections-design.md](docs/superpowers/specs/2026-12-31-collections-design.md),
and who can see them in
[docs/superpowers/specs/2026-12-31-private-collections-design.md](docs/superpowers/specs/2026-12-31-private-collections-design.md).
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

A new `dev/magpie.db` is empty. Press **Add item** to create the dev user's
first collection.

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

### Collections

**Collections**, under **Tools**, lists the ones you're a member of. Whoever
creates a collection is its first editor, and any editor can rename it. An
empty one can also be deleted or changed to another kind.

Editors add and remove people on a collection's **Edit** page, and switch
them between viewer and editor. Editors are all equal, so another one can
also remove you. Anyone can leave, except the last editor.

Collections you can only view are on the home page with yours, and their
wishes are below yours on the **Wishlist** page. The tools leave them out.

Someone has to sign in once before they can be added. Anyone the proxy lets
in can sign in, create collections, and see the name and email of everyone
else who has, so limit who can sign in there.

Two collections can have the same name, but you can't give one the name of
another you're in. If someone adds you to a second "Movies", each shows who
can edit it: "Movies (you)" and "Movies (Dan)".

Operators can also manage any collection from the command line. Run these
commands locally on the host with the database, as the same user as the
server. Each command requires the path of an existing database on
the command line, and applies any pending migrations to it. Changes show
up the next time a page loads.

```sh
magpie admin users /var/lib/magpie/magpie.db
magpie admin collections /var/lib/magpie/magpie.db
magpie admin create-collection /var/lib/magpie/magpie.db 'North Shelf' movie
magpie admin rename-collection /var/lib/magpie/magpie.db 4 'South Shelf'
```

`users` and `collections` list the IDs the other commands take. Identify
people by email or subject, since a name may not be verified. A
collection's kind is `movie`, `tv`, `music`, or `other`. A collection made
here starts with no members.

To make user `5` an editor of collection `4`, make them a viewer, or take
them out, even if they're the last editor:

```sh
magpie admin add-member /var/lib/magpie/magpie.db 4 5
magpie admin add-viewer /var/lib/magpie/magpie.db 4 5
magpie admin remove-member /var/lib/magpie/magpie.db 4 5
```

To split a collection, create another of the same kind and move items to
it. `collection` lists what's in one, starting with each item's ID:

```sh
magpie admin collection /var/lib/magpie/magpie.db 2
magpie admin move-items /var/lib/magpie/magpie.db 4 12 15 31
```

Items keep their details, copies, and wishes when they move. If one can't
be moved, such as an album into a movie collection, none of them are.

### Importing a reviewed spreadsheet

`import` adds a CSV of movies, shows, and albums, each with its TMDB or
MusicBrainz link, to a collection. Every row has to be the collection's
kind, so split a mixed sheet first. Movies and shows need
`MAGPIE_TMDB_TOKEN`. It only previews unless given `--apply`:

```sh
magpie admin import /var/lib/magpie/magpie.db 2 review.csv
magpie admin import --apply /var/lib/magpie/magpie.db 2 review.csv
```

The CSV needs a header row with these columns; any others are ignored:

- `kind`: `movie`, `tv`, or `music`, matching the collection.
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

Copies the collection already has, by format and season, aren't added
again, so it's safe to rerun after filling in more rows. If any row has a
problem, nothing is saved. A row whose site doesn't answer is skipped
instead; run it again to add it. MusicBrainz allows one lookup a second, so
a few hundred albums take several minutes.

### Deleting a title

A title with no copies or wishes has a **Delete this
title** link on its edit page. Only a local operator can delete one that's
in use:

```sh
magpie admin delete-item /var/lib/magpie/magpie.db 7 DELETE
```

It needs the literal `DELETE` and removes item `7` with **all its copies and
wishlist entries**. Item IDs appear in their
URLs (`/items/7`).

## Looking things up

The add page looks titles up: movies and TV on
[TMDB](https://www.themoviedb.org/), music on
[MusicBrainz](https://musicbrainz.org/). Search by title, or paste a link to
the exact movie, show, album, or pressing. Matches already in the collection
say so. If nothing matches, enter the title by hand; Magpie points out an
item in the collection with the same title and year. The item remembers the
match, so its page links back to TMDB or MusicBrainz. Adding the same match
to the collection again puts your copies and wishlist entries on the
existing item and leaves its details as they are.

The edit page shows the link. Paste another to correct a wrong match, or
clear it to remove the match. Either way the title and other details stay
as they are, and renaming a title keeps its link.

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
