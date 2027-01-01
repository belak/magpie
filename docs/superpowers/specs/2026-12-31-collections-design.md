# Magpie Collections

Or: One Does Not Simply Walk Into a Household

Status: approved by Kaleb on 2026-12-31. Who can see a collection, its
unique name, and membership levels have since changed: see
[private collections](2026-12-31-private-collections-design.md).

Magpie is a catalog of physical media: movies, TV, music, and anything else.
This replaces its households with collections. It's done in the current
server-rendered app, before the move to a JSON API and single-page app, so
the API is built on a data model that's already in use.

## Why

- **Households are hard to explain.** Each copy and wish belongs to one, but
  nothing in the app says what a household is or how to change it.
- **"Add an item" always starts on movies.** Nothing says what's being added,
  so the code falls back to the first kind (`addForm` in
  `internal/web/add.go`).
- **Titles are shared, so anyone can edit them.** People have their own
  preferences for a title's name and sort order.

## Goals

- A model that fits in a sentence: a collection holds items of one kind, and
  an item has copies and wishes.
- Adding always knows the kind, because it always knows the collection.
- Only a collection's members can change anything in it.
- Nothing is lost from the live database, which has over 1,000 items.

## Non-goals

These wait for the new frontend, so their screens aren't built twice:

- sharing collections on the site
- the first page for new users, with one-tap starter collections
- showing the same title from several collections as one search result
- collections that only their members can see

Mixed-kind collections, tags, and different levels of membership aren't
planned.

## The model

| Table | Change |
| --- | --- |
| `collections` | new: `name` (unique, ignoring case) and `kind` |
| `collection_members` | new: which users can edit which collections |
| `items` | gains `collection_id` |
| `copies`, `wants` | lose `household_id`; they belong to their item |
| `item_external_ids` | a TMDB or MusicBrainz match is unique per collection, not everywhere |
| `dismissed_upgrades` | loses `household_id` |
| `users` | loses `household_id` |
| `households` | removed |

`items.kind` stays, and a foreign key on `(collection_id, kind)` makes the
database refuse an item whose kind differs from its collection's. Keeping
the column means existing queries that read it don't change. A collection's
kind can't change.

If two people own *Rocky IV*, each has an item with its own name, sort
order, notes, copies, and wishes. The provider ID they share is what lets a
later search show them together.

### Access

Everyone signed in can see every collection. Only members can add, edit, or
delete items, copies, and wishes in one, and all members are equal. Trying to
change someone else's is a "not found", as it is for copies today.

`internal/catalog` gets one place that answers "which collections can this
person see?", and every read goes through it. For now the answer is all of
them. A private collection is then a new column and a change to that one
answer.

## What changes in the app

**Home.** One Collection filter replaces the Kind and Household filters. It
offers your collections together (the default), everyone's together, and each
one by name. A text search still lists matches the filter left out below the
results, so someone else's copy shows up there with its collection's name.
The filter takes one choice at a time. Picking several collections waits for
the new frontend, and the API should accept a list from the start.

**Adding.** `/items/new` takes a collection instead of a kind.

- From a filtered list, it uses that collection.
- When you're a member of only one, it uses that.
- Otherwise it asks which, listing yours. It never guesses.

The last row of a search, which adds the search text as a new title, becomes
one link for each of your collections:

```
Add "Rocky IV" to   Movies   TV   Music   Other
```

"Already in your catalog" and the possible duplicate check look only in the
chosen collection. The starting format is the last one used there.

**Items.** The page names its collection. The Household columns go away,
since every copy and wish shown has the same owner. Someone who isn't a
member sees the page without its Add, Edit, and Delete links.

**Wishlist and tools.** They cover every collection you're a member of. Those
with a kind filter get a collection filter instead.

**Undo.** A save can be undone by the person who made it, where today anyone
in the household can.

**Managing collections.** A basic page under Tools lists your collections.
Anyone signed in can create one, and becomes its first member. Members can
rename it, and can delete it or change its kind while it has no items.

**People without a collection.** They can browse. The add page offers to
create a collection, or says to ask to be added to one.

### Admin commands

The household commands go away, replaced by:

| Command | Purpose |
| --- | --- |
| `collections` | list collections with their kinds and members |
| `create-collection NAME KIND` | |
| `rename-collection ID NAME` | |
| `add-member`, `remove-member` | give or take away a user's access |
| `move-items COLLECTION_ID ITEM_ID...` | move items to another collection of the same kind, such as VeggieTales |

`import` takes a collection ID instead of a household's and refuses a sheet
with rows of another kind.

## The migration

One SQL migration, which runs when the new version starts:

1. Stop if copies, wishes, or dismissed upgrades belong to more than one
   household. The live database has one, so the migration doesn't handle
   splitting titles.
2. Create a collection for each kind that has items: Movies, TV, Music, and
   Other.
3. Put every item in the one for its kind, including items with no copies or
   wishes. All IDs stay the same, so links to items keep working.
4. Make everyone in that household a member of all of them.
5. Remove households.

**Copies and wishes must be moved out of the way before the old `items` table
is dropped.** Dropping it deletes everything that refers to it, and foreign
keys can't be turned off inside a migration's transaction. So every table is
rebuilt under a new name, the old ones are dropped starting with those that
refer to others, and the new ones are renamed. The indexes are created again
at the end.

A trial on a copy of the development database (about 50 items) showed that:

- rebuilding only `items` deletes every copy and wish, without an error
- rebuilding in the order above keeps every item, copy, wish, and provider ID
- a second household with a copy stops it, leaving the database unchanged

The live database hasn't been tried yet. As of 2026-12-31 it has one
household, and nothing filed under Other, so it gets Movies, TV, and Music.

### Rolling out

1. Copy the live database and run the new version against the copy.
2. Compare it with the original: the number of items of each kind, copies,
   wishes, and provider IDs, and the contents of each row that moved.
3. Stop magpie, back up the database, and deploy.
4. Run the same comparison on the live database.

Going back means restoring the backup along with the old version. Anything
added in between would be lost, so step 4 comes before adding anything.

Kaleb runs or approves everything that touches the server.

## Approaches considered

**For the model:**

- **One shared title with copies in each collection** is closest to today,
  but anyone could still edit everyone's titles.
- **A shared title that each collection can override** fixes names and sort
  order, but every title gets two layers, and someone still has to be allowed
  to edit the shared one.
- **A separate title in each collection.** Picked. Titles entered by hand
  have no provider ID to connect them, and a show's season count is updated
  in each collection.

A default kind for each collection, instead of only one kind, was turned
down because adding would still have to ask. It's also easier to loosen this
rule later than to tighten it.

**For the order:**

- **Finish collections in the current app first** would build the sharing and
  starter screens twice.
- **Change the model, API, and frontend together** wastes nothing, but makes
  problems harder to trace, and nothing improves until all of it is done.
- **The smallest useful change now, then the API.** Picked. Some template
  work is thrown away.

## Testing

- The migration runs against a database at the previous version with every
  kind, wishes, provider IDs, dismissed upgrades, and an item nobody owns.
  Another test has two households and checks that nothing changes.
- Every write is tried by someone who isn't a member.
- The same provider match can be in two collections, but not twice in one.
- Saving, clearing wishes, and undo keep their existing tests, adapted to
  collections.
- Adding is tested with no collections, one, and several.

## Afterward

The [API design](2026-12-30-api-v0-design.md),
[frontend design](2026-12-29-api-and-spa-design.md), and
[roadmap](../plans/2026-12-30-api-and-spa-roadmap.md) are on hold until this
is in use, then get revised to match. Errors, saves that are safe to retry,
lookups, and the frontend stack should mostly carry over. Ownership, adding,
search results, and the rule against changing behavior during the port need
rewriting, and the items under Non-goals join the roadmap.

The README's description of households changes along with the code.
