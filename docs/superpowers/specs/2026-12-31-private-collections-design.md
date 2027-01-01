# Private Magpie Collections

Or: You Shall Not Browse

Status: agreed with Kaleb on 2026-12-31, and built. Private collections and
viewers deploy together.

Magpie is a catalog of physical media. Everything in it belongs to a
collection, and until now everyone who signed in could see every collection,
while only its members could change it. This makes collections private, then
adds viewers: members who can look but not edit. It replaces the access rules
in the [collections design](2026-12-31-collections-design.md).

## Why

- People should choose who sees what they own, not find out that everyone
  can.
- Seeing what someone else wants is still useful, mostly for gifts. That
  should come from them sharing it.

## Private collections

**You see a collection only if you're a member of it.** That includes the
collections that exist today. There's no "open to everyone" setting, so
there's one rule to explain, and nothing is shared by a forgotten checkbox.
The cost is adding each person by hand.

To anyone else, a collection and everything in it is a "not found", the same
as one that doesn't exist. Searches, the hidden matches below them, lookups,
and tools leave it out. `visible()` in `internal/catalog/collections.go`
decides this for every read.

The home page's filter loses Everyone's and the Mine and Others groups, and
"In other collections" goes away. Nothing is left for them to show.

Operators still see everything with `magpie admin`.

### Names

Names were unique across all collections, so "that name is taken" would
reveal a private one. Two collections can now share a name:

- You can't use the name of another collection you're in. That reveals
  nothing and prevents most mix-ups.
- Being added to a second "Movies" can still cause one. Each then shows who
  can edit it: "Movies (you)", "Movies (Dan)". If that's the same too, the ID
  follows: "Movies (you, Dan) #4".

Showing everyone in it was turned down because two people who share with each
other are in both. Collections have no single owner to show, since editors
are all equal.

### People aren't private

The list for adding a member has the name and email of everyone who has
signed in. Typing an exact email would hide that, but makes the common case
harder, and everyone in this Magpie already knows each other.

## Viewers

Each member is an editor or a viewer, and everyone who's a member today
becomes an editor.

| | Editor | Viewer |
| --- | --- | --- |
| See items, copies, and wishes | yes | yes |
| Add, edit, or delete them | yes | no |
| Rename or delete the collection | yes | no |
| See who's in it | yes | yes |
| Add or remove people, or change their role | yes | no |
| Leave | yes, unless they're the last editor | yes |

The last editor can't become a viewer either.

A collection you can only view isn't one of "yours":

- The home page lists it along with yours, and its copies and wishes go by
  the collection's name. In the filter it's in its own group.
- The Wishlist page shows its wishes in a second panel, under the
  collection's name and without Got it.
- Rip Needed, upgrades, missing seasons, duplicates, and adding leave it out.

Someone new is added as a viewer unless the editor picks otherwise, so
letting them edit is always a choice.

## The migration

SQLite can't remove a unique rule, so `collections` is rebuilt. Dropping the
old table deletes every membership, so the migration copies them first and
puts them back. Items refer to collections as well, so foreign keys are
checked when it finishes instead of at each step. IDs don't change, and a
deleted collection's ID still isn't used again.

A second migration adds a `role` column to `collection_members`. Everyone
already in a collection becomes an editor.

## Rolling out

1. Run `magpie admin collections` and `magpie admin users` on the server.
   Anyone who browses a collection without being a member is about to lose it.
2. Back up the database and deploy.
3. Add those people as viewers, on the site or with `magpie admin add-viewer`.

Going back means restoring the backup along with the old version.

## Testing

- Every read is tried by someone who isn't a member, and gives the same
  answer as for something that doesn't exist.
- Every change is tried by a viewer, including making themselves an editor.
- The migration runs on a database with members, items, copies, wishes, and
  provider matches, and nothing but the unique rule changes.
- Two collections with the same name are told apart on every page that lists
  them.
