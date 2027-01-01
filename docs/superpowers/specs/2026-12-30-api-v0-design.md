# Magpie API v0

Or: Speak, Friend, and Enter Valid JSON

Status: shelved on 2026-12-31. The [roadmap](../plans/2026-12-30-api-and-spa-roadmap.md)
says why. This still describes households, which
[collections](2026-12-31-collections-design.md) replaced.

This is the JSON API behind magpie's new frontend, described in
[the frontend design](2026-12-29-api-and-spa-design.md). It has to cover
everything today's pages do. A command-line client is the likely second
user, so it shouldn't be shaped only around pages.

Version 0 can change without notice. The frontend ships in the same binary,
so the two change together. A tab left open across a deploy may break until
it's reloaded.

## Decisions to review

These are the choices that would be hardest to change later. The rest of the
document assumes them.

1. **`details` stays kind-specific JSON.** It's what the database holds and
   what each kind already validates, so a new kind doesn't change the API.
   The other way is plain fields such as `season` and `artist` on every item
   and copy, empty where they don't apply. That's flatter to read, but every
   kind leaks into every response.
2. **An item always includes its copies and wishes**, in lists too. There's
   one `Item` shape to learn, and search already loads all of it.
3. **Changing a copy or wish returns the updated item.** Adding a copy can
   also clear a wish, so the client would have to ask again anyway.
4. **Go writes the ownership summaries**, like "DVD S1-3" and "not ripped:
   S3". The rules differ by kind, and every client would otherwise repeat
   them. The client adds the words around them, like "Yours:".
5. **Go renders notes to HTML.** Magpie already limits which links are
   allowed. The original Markdown is included for editing.
6. **Saving from the add page is one request with a key from the client.**
   Repeating it on a bad connection can't add a second copy.
7. **Upgrades, missing seasons, and the other tools have their own
   endpoints**, so the rules behind them stay in Go.

## Conventions

- Paths below are under `/api/v0`. Bodies are JSON in both directions.
- Names are `snake_case`. IDs are numbers.
- Every response is an object, so fields can be added later. Lists are `[]`
  when empty, never `null`.
- `null` means there's no value. An empty format is `""`: no format on a
  copy, any format on a wish, as in the database.
- `PUT` replaces everything that can be edited. Leaving a field out is the
  same as clearing it, except where noted.
- A field the API doesn't know is an error, so a typo isn't ignored.
- Writes always act on the signed-in user's household. No request names one.
- Someone else's copy or wish is a 404, as it is today.
- What the database and Go call a "want" is a `wish` here, as in the
  interface.
- Responses are sent with `Cache-Control: no-store`.

Identity comes from the proxy headers magpie already trusts, and Go's
cross-origin protection covers every write.

### Errors

```json
{
  "error": {
    "code": "invalid",
    "message": "Check the highlighted fields.",
    "fields": { "year": "use a four-digit year" }
  }
}
```

| Status | `code` | When |
| --- | --- | --- |
| 400 | `bad_request` | malformed JSON or an unknown field |
| 401 | `not_signed_in` | no identity header |
| 404 | `not_found` | |
| 409 | `in_use` | deleting a title someone has or wants |
| 409 | `possible_duplicate` | see [Saving](#saving) |
| 409 | `not_suggested` | acting on an upgrade that no longer applies |
| 422 | `invalid` | `fields` says what's wrong, by request field name |
| 422 | `wrong_link` | a link for another kind or site |
| 502 | `provider_failed` | TMDB or MusicBrainz didn't answer |
| 500 | `internal` | |

`message` can be shown to a person. `fields` is only on `invalid`.

## Shapes

These are written in TypeScript because they become
`web/src/lib/api/types.ts`.

```ts
interface Household { id: number; name: string }

interface Kind {
  name: string;               // "movie"
  label: string;              // "Movie"
  formats: string[];          // [] when copies have only a note
  seasonal: boolean;          // each copy is one season
  tracks_ripped: boolean;
  provider: { name: string; label: string } | null; // null: no lookup
}

interface ItemRef {
  id: number;
  kind: string;
  title: string;
  year: number | null;
  byline: string;             // a music artist, or ""
}

interface Item extends ItemRef {
  sort_title: string;
  notes: string;              // Markdown
  details: ItemDetails;
  copies: Copy[];
  wishes: Wish[];
  holdings: Holding[];        // only households that have something
}

interface FullItem extends Item {
  notes_html: string;
  link: { label: string; url: string } | null; // "TMDB" and its page
}

interface Copy {
  id: number;
  household_id: number;
  format: string;
  note: string;
  details: CopyDetails;
}

interface Wish {
  id: number;
  household_id: number;
  format: string;
  note: string;
  details: WishDetails;
}

interface Holding {
  household_id: number;
  owned: Summary[];
  wanted: Summary[];
}
interface Summary {
  text: string;               // "DVD S1-3"
  not_ripped: string;         // "not ripped: S3", or ""
}
```

`details` by kind:

| Kind | Item | Copy | Wish |
| --- | --- | --- | --- |
| `movie` | `{}` | `{ripped}` | `{}` |
| `tv` | `{seasons: number[]}` | `{season, ripped}` | `{season?}`, or `{}` for the whole show |
| `music` | `{artist}` | `{ripped}` | `{}` |
| `other` | `{}` | `{}` | `{}` |

## Startup

The frontend asks for these three once, when it loads.

| Request | Response |
| --- | --- |
| `GET /me` | `{user: {id, name, email}, household: Household, version}` |
| `GET /households` | `{households: Household[]}` |
| `GET /kinds` | `{kinds: Kind[]}`, in display order |

## Items

### `GET /items`

Searches or lists the catalog. This is the home page.

| Parameter | Meaning |
| --- | --- |
| `q` | search text |
| `kind` | a kind's name |
| `household` | a household's ID |
| `show` | `wishlist`, `owned`, or `unowned` |
| `limit` | how many to list without `q`; 50 unless given |

An unknown filter value is ignored, as it is today, so old links still work.

```ts
{
  items: Item[];
  total: number | null;       // null when searching by text
  has_more: boolean;
  hidden: {                   // text matches the filters left out
    items: Item[];
    has_more: boolean;
  };
}
```

A text search returns the best 50 matches, exact titles first, and at most
10 hidden ones. The client writes the reason each one is hidden from its
`holdings`.

"Show more" asks for a larger `limit`, as it does today, so reloading the
page keeps the longer list.

### One item

| Request | Body | Response |
| --- | --- | --- |
| `GET /items/{id}` | | `FullItem` |
| `PUT /items/{id}` | `ItemInput` | `FullItem` |
| `DELETE /items/{id}` | | 204, or 409 `in_use` |

```ts
interface ItemInput {
  title: string;
  sort_title: string;         // "" derives it from the title
  year: number | null;
  notes: string;
  details: ItemDetails;
  link?: string;              // left out: keep it; "": remove it
}
```

Saving a changed `link` checks it with the provider first. A bad one is a
422 on the `link` field, including when the provider doesn't answer.

New titles are created by [saving](#saving), never on their own, because a
title in the catalog comes with a copy or a wish.

## Copies and wishes

Each returns the updated `FullItem`, including the deletes.

| Request | Body |
| --- | --- |
| `POST /items/{id}/copies` | `{format, note, details}` |
| `PUT /copies/{id}` | `{format, note, details}` |
| `PUT /copies/{id}/ripped` | `{ripped: boolean}` |
| `DELETE /copies/{id}` | |
| `POST /items/{id}/wishes` | `{format, note, details}` |
| `PUT /wishes/{id}` | `{format, note, details}` |
| `DELETE /wishes/{id}` | |

Adding a copy clears the wishes it fulfills. Adding a wish identical to one
the household has changes nothing and still succeeds.

`ripped` has its own endpoint so that marking a copy ripped from a list
can't overwrite a note someone just edited.

`GET /wishes?kind=` is the household's wishlist page:
`{wishes: {item: ItemRef, wish: Wish}[]}`.

## Looking up titles

| Request | Response |
| --- | --- |
| `GET /lookups/{kind}?q=` | `{matches: Match[]}` |
| `GET /lookups/{kind}/{id}` | `FullMatch` |

```ts
interface Match {
  provider: string;           // "tmdb"
  id: string;
  title: string;
  meta: string;               // "1974 · 6 seasons"
  url: string;                // its page on the provider's site
  item: Item | null;          // the item already holding this match
}

interface FullMatch extends Match {
  new_item: {                 // what to fill the form with
    title: string;
    sort_title: string;
    year: number | null;
    details: ItemDetails;
  };
}
```

`q` can be a link, which gives that one match. The second endpoint exists
because a provider's search results don't have everything: TMDB only gives
the number of seasons for a single show.

A kind without a provider is a 404. That includes movies and TV when there's
no TMDB token.

`GET /start-format?kind=&item=` is the format to select first:
`{format, source}`. `source` is `wished`, `same_show`, `last_used`, or
`null`. `item` is left out for a new title.

## Saving

The add page saves copies or wishes, creating the title if needed, and can
undo it.

| Request | Response |
| --- | --- |
| `PUT /saves/{key}` | `Save` |
| `GET /saves/{key}` | `Save` |
| `POST /saves/{key}/undo` | `Save` |
| `POST /saves/{key}/keep-wishes` | `Save` |

`key` is a random UUID the client makes for each press of the button.
Sending the same key again returns the first result without saving twice, so
the client can safely retry when it didn't hear back.

```ts
interface SaveRequest {
  as: 'copy' | 'wish';
  item_id: number | null;     // exactly one of these two is set
  new_item: NewItem | null;
  format: string;
  note: string;
  seasons: number[];          // [] unless the kind is seasonal
  separate_from?: number;     // see below
}

interface NewItem extends Omit<ItemInput, 'link'> {
  kind: string;
  match: { provider: string; id: string } | null;
}

interface Save {
  key: string;
  request: SaveRequest;       // to refill the form after an undo
  item: ItemRef | null;       // null once an undo has deleted it
  created: boolean;           // the title is new
  added: Summary[];           // [] when it was already on the wishlist
  cleared: Summary[];         // wishes taken off the wishlist
  can_undo: boolean;
  kept_wishes: boolean;
  undone: boolean;
}
```

- One copy or wish is saved per season. Wishing for every season of a show
  saves one wish for the whole show.
- A seasonal kind needs at least one season, and each must be one the show
  has. A show with no season count is an error on `details`.
- If an item already holds `match`, the save goes to that item and leaves
  its details alone.
- A hand-entered title that's probably in the catalog already is a 409
  `possible_duplicate`, with an extra `item: Item` beside `code`. The client
  can save to that item, or send the request again with `separate_from` set
  to its ID.
- Undo removes what the save added, puts back the wishes it cleared, and
  deletes the title if the save created it and nothing else uses it.
- Saves are remembered for an hour, or until magpie restarts. After that
  they're a 404.

## Tools

Each covers the signed-in user's household.

| Request | Response |
| --- | --- |
| `GET /tools/rip-needed?kind=` | `{rows: {item: ItemRef, copy: Copy}[]}` |
| `GET /tools/missing-seasons` | `{rows: {item: ItemRef, seasons: number[]}[]}` |
| `GET /tools/duplicates` | `{rows: Duplicate[]}` |
| `GET /tools/upgrades` | `{rows: Upgrade[]}` |
| `POST /tools/upgrades/wish` | 204; body `{item_id, season, format, note}` |
| `POST /tools/upgrades/dismiss` | 204; body `{item_id, season}` |
| `POST /tools/upgrades/restore` | 204; body `{item_id, season}` |

```ts
interface Duplicate {
  item: ItemRef;
  season: number | null;
  copies: Copy[];
  same_format: boolean;       // at least two copies share a format
}

interface Upgrade {
  item: ItemRef;
  season: number | null;
  owned_formats: string[];
  suggested_format: string;
}
```

Marking a copy ripped, and undoing that, use `PUT /copies/{id}/ripped`. The
row staying in the list until you leave the page is up to the client.

Wishing for an upgrade has its own endpoint because it first checks that the
upgrade still applies. If someone else in the household already handled it,
it's a 409 `not_suggested`.

## Where today's pages went

| Page | Requests |
| --- | --- |
| `/` | `GET /items`, and `GET /saves/{key}` after saving |
| `/items/{id}` | `GET /items/{id}`, copies, wishes |
| `/items/{id}/edit`, `/delete` | `GET`, `PUT`, `DELETE /items/{id}` |
| `/copies/{id}/delete`, `/wishlist/{id}/delete` | see below |
| `/items/new` | `GET /lookups/{kind}` |
| `/items/new/setup` | `GET /lookups/{kind}/{id}`, `/start-format`, saves |
| `/wishlist` | `GET /wishes` |
| `/rip-needed`, `/upgrades`, `/missing-seasons`, `/duplicates` | `/tools/...` |

The two delete pages show one copy or wish from its ID alone. There's no
`GET /copies/{id}`, so these pages move under the item, to
`/items/{id}/copies/{copy}/delete` and `/items/{id}/wishes/{wish}/delete`.
They're only reached from the item page, so no saved links should break.

## Left out on purpose

- Operator tasks, such as merging households. Those stay in `magpie admin`.
- Paging by cursor, partial updates with `PATCH`, and bulk changes. Nothing
  needs them yet.
- Signing in from outside a browser, which the command-line client's design
  will cover.
