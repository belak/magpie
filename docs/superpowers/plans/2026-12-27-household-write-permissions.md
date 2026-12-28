# Magpie Household Write Permissions
Or: Look at the Other Shelf, Don’t Rearrange It

Keep one shared catalog for the family. Members can browse everyone's
copies and wishlists, but can change only their household's records.
Import queues are visible only to their own household. A movie can be
owned by several households without making separate catalog entries.
Physical location is independent of ownership.

## Policy

**Changed 2026-12-28:** new users now get their own household on first
sign-in instead of waiting for an operator, so the pending page is gone.
Operators can also rename and merge households and transfer wishlist
entries. The README has the current behavior; the rest of this plan is as
first written.

| Action | Who can do it |
| --- | --- |
| Browse the catalog and see who owns a copy | Any assigned member |
| Add a shared title or edit its metadata | Any assigned member |
| Add, edit, or delete copies and wishlist entries | Members of the owning household |
| View or manage an import queue | Members of that household |
| Create households, assign members, transfer copies, or delete a shared title | Operator using a local command, not a web route |

Magpie already stores local users, one household per user, and household
ownership for copies, wishlist entries, and import lines. Reuse those
records. Keep oauth2-proxy and the existing trusted identity configuration.
No private libraries, role framework, invitations, account dashboard, audit
history, or location field in this pass.

## Working order

Milestones are sequential and can go to different models. For each
handoff, give the next model this file and the milestone number, and ask
it to implement only that milestone on top of the previous changes.
Keep each diff reviewable and leave the build and tests passing.
**Do not deploy a partial implementation:** locking membership does not
lock down copy edits or import queues.

At handoff, record the diff or commit, checks run and their results, and any
remaining risks or interface changes the next model needs to know about.
Only commit if asked. Use `just test` for every implementation milestone,
`just generate` when SQL queries or templ templates change, and `just build`
for command changes. Use temporary databases in tests, not `dev/magpie.db`
or the live database.

## Milestone 1: Control household membership

**Start in:** [identity middleware](../../../internal/web/identity.go),
[household handlers](../../../internal/web/household.go), and
[CLI setup](../../../cmd/magpie/main.go).

- [ ] Keep first-sign-in account creation and existing memberships. Give
  unassigned users a pending page explaining that an operator must assign
  them. They cannot browse or write until assigned. Remove web-based
  household creation, joining, and switching, including the POST route.
- [ ] Add a local operator command to list user IDs and assignments, list
  or create households, and assign or reassign an existing user. Use stable
  local IDs for assignments, not email or display name. Require an explicit
  database path. Document how a new user signs in once and gets assigned,
  including local `--dev-user` setup.
- [ ] Test that an existing member keeps access, an unassigned user cannot
  self-assign or write through a direct POST, and an assigned user cannot
  switch households through the old endpoint. Test assignment and invalid
  IDs on a temporary database.

**Done when:** A new sign-in stays pending until the operator assigns it,
and the assigned user can enter Magpie without signing in again.

## Milestone 2: Protect copies, wishlists, and the shared catalog

**Depends on:** Milestone 1. **Start in:**
[route registration](../../../internal/web/server.go),
[catalog writes](../../../internal/catalog/service.go), and the copy and
wishlist queries under `internal/store/queries/`.

- [ ] Derive the destination for new copies and wishlist entries from the
  signed-in user's household. Never use a submitted owner or the current
  search filter. Remove the owner picker and label add actions with the
  destination household. Hide edit and delete actions for other households
  in both full pages and inline fragments.
- [ ] For edits and deletes, scope the database mutation to the record ID
  and the caller's household, not just a prior lookup. Regular edits must
  not change ownership. Check the item add flow, item-page copy and wishlist
  handlers, Rip Needed, and Find Upgrades. Leave import routes to Milestone 3.
- [ ] Keep shared title creation and metadata edits. Remove browser-based
  title deletion, including its POST route, because deletion cascades to
  other households' copies and wishlists. Extend the operator command with
  explicit copy transfer and shared title deletion. Require explicit
  confirmation for title deletion and document its cascade.
- [ ] Test with two households that share a movie. Each can add and manage
  its own copy and wishlist. Direct requests against the other's IDs cannot
  mutate them. A stale or crafted owner field cannot redirect a write, and
  browsing another household does not change the destination. Test that
  operator transfer preserves copy details and changes whose collection
  contains it, and that members cannot trigger title deletion.

**Done when:** Both households can see the same title and each other's
ownership, but neither can mutate the other's copies or wishlist entries
through the normal catalog and tools.

## Milestone 3: Isolate household import queues

**Depends on:** Milestone 2. **Start in:**
[import handlers](../../../internal/web/import.go),
[importer](../../../internal/importer/importer.go), and
[import queries](../../../internal/store/queries/import_lines.sql).

- [ ] Scope queue pages, status/counts, line lookups, and user-initiated
  mutations to the viewer's household. Cover single and bulk confirm,
  skip, clear, clear finished, and manual add from an import. Scope bulk
  queries in SQL. Keep the background matcher working across households;
  it processes existing queued rows, not a user-selected household.
- [ ] Treat a foreign queue ID like a missing one. In a mixed bulk request,
  process only the caller's own lines. A form that explicitly claims to
  add from an invalid or foreign import ID must fail before creating an
  item or copy, not silently become an ordinary add. Check both confirming
  into an existing shared item and creating a new item with an imported copy.
- [ ] Test that two households can queue the same title independently.
  Neither can see, confirm, skip, or clear the other's rows. Assert that
  crafted input leaves the other queue and collection unchanged, and that
  the matcher's ordinary flow still works.

**Done when:** Import can reuse shared titles but cannot alter another
household's queue or collection.

## Milestone 4: Review and prepare rollout

**Depends on:** Milestone 3. Give this pass to a fresh reviewer or model.

- [ ] Walk the HTTP routes in `internal/web/server.go` and trace each write
  to its service or database operation. Check direct POSTs, inline forms,
  and bulk actions against the policy above. Confirm no HTTP route reaches
  an operator-only mutation. Add regression tests for any gaps found.
- [ ] Run `just test`, `just lint`, and `just build`. Smoke-test the shared
  catalog and add flow with two local identities. Confirm that everyone
  can still see who owns a title but new copies land in the right household.
- [ ] Verify the README covers first sign-in, operator commands, and the
  shared-read rule. Prepare a rollout checklist: back up the database,
  review existing assignments, assign any missing users, and reassign
  mixed-in copies deliberately. Keep the existing proxy trust boundary:
  only the proxy can reach Magpie, and it sets the trusted identity headers.
  Do not change proxy configuration or deploy as part of this review.

**Done when:** The full policy is covered by regression tests, the reviewer
has no unresolved findings, and the operator can perform the rollout with
no undocumented database edits.

## Rollout checklist

Run these commands on the host with the database, as the same user as the
server. Replace `magpie.db` with the path to the live database. Run the
query while the server is up: SQLite can't open a WAL database read-only
once nothing else has it open.

- [ ] Back up the database with SQLite's `.backup`, not a file copy, since
  recent writes may still be in the WAL file. Check that the backup opens.
- [ ] Deploy the new version. This also applies any migrations added since
  the deployed one.
- [ ] After deploying, review `admin users` and `admin households`. Members
  can switch households until the new version is running. Match people by
  email or subject, not name.
- [ ] Have new users sign in once, then assign them with `admin assign`.
- [ ] List copies by household with the read-only query below, then move
  misplaced ones with `admin transfer-copy`. Wishlist entries can't be
  transferred; their household can delete them and the other can add them.
- [ ] Check which household owns the existing import lines. Each queue is
  now visible only to its own household.
- [ ] With a member of each household, confirm that both see who owns a
  shared title and that a new copy lands in the right household.

```sh
sqlite3 -readonly magpie.db "
  SELECT c.id, h.name, i.title, c.format FROM copies c
  JOIN households h ON h.id = c.household_id
  JOIN items i ON i.id = c.item_id ORDER BY h.name, i.sort_title;
  SELECT h.name, l.state, count(*) FROM import_lines l
  JOIN households h ON h.id = l.household_id GROUP BY h.name, l.state;"
```

Rolling back to the previous version brings back household switching and
unscoped writes, so treat it as temporary.
