# Magpie API and Single-Page App Roadmap

Or: Previously, on Magpie

Status: on hold until [collections](../specs/2026-12-31-collections-design.md) are in use, then to be
revised to match. Don't build from this yet.

This is the starting point for anyone, person or agent, picking up the move
from templ pages to a JSON API and a SvelteKit frontend. It says what's
done, what's next, and what each step has to leave behind.

Read these first:

1. [Frontend design](../specs/2026-12-29-api-and-spa-design.md): why, the
   stack, and how it's built and served.
2. [API v0 design](../specs/2026-12-30-api-v0-design.md): every endpoint and
   shape.
3. `docs/style.md`: how magpie looks and reads.

## Status

| # | Milestone | Needs | Status |
| --- | --- | --- | --- |
| 0 | [Design review](#0-design-review) | - | On hold for collections |
| 1 | [Shared rules](#1-shared-rules) | 0 | Not started |
| 2 | [API](#2-api) | 1 | Not started |
| 3 | [Frontend foundation](#3-frontend-foundation) | 2 | Not started |
| 4 | [Port home and items](#4-port-home-and-items) | 3 | Not started |
| 5 | [Port adding and the wishlist](#5-port-adding-and-the-wishlist) | 4 | Not started |
| 6 | [Port the tools](#6-port-the-tools) | 4 | Not started |
| 7 | [Switch over](#7-switch-over) | 5, 6 | Not started |

Magpie works and can be deployed after every milestone. Until 7, people
using it see no change.

## Working on a milestone

1. Take the first one that isn't done and whose needs are. Set its status to
   "In progress".
2. Read its section and the notes left by the milestones before it.
3. Write a detailed plan with the superpowers:writing-plans skill, saved in
   this directory as `YYYY-MM-DD-spa-<number>-<name>.md`. Link it from the
   milestone's section.
4. Do the work on a branch named `belak/spa-<number>-<name>`.
5. Check everything under "Done when", and run `just test` and `just lint`.
6. Fill in the milestone's notes, set its status to "Done", and stop. Don't
   start the next one in the same session unless Kaleb asks.

If you stop partway, leave the status as "In progress" and use the notes to
say what's finished, what isn't, and what to do next.

### Rules for every milestone

- **Port, don't improve.** Match what magpie does today, including wording.
  Put ideas under [Later](#later).
- **The API design is reviewed.** If it's wrong or missing something, stop
  and ask Kaleb. Once he agrees, change the document and the code together.
- **`types.ts` and the Go structs change in the same commit.** Nothing
  checks them against each other.
- Kaleb pushes and deploys. Don't do either.
- Ask before changing `flake.nix` or other infrastructure beyond what the
  milestone lists.

## 0. Design review

Kaleb reviews the API design, starting with its "Decisions to review", and
the frontend design.

**Done when** Kaleb approves both, and both documents say so in their status
line.

**Notes:**

## 1. Shared rules

Move rules that the API will need out of `internal/web`, so both use one
copy. The pages don't change.

- To `internal/catalog`: which copies need ripping, upgrade suggestions,
  missing seasons, duplicates, and the check for a title that's probably in
  the catalog already.
- Also to `internal/catalog`: turning a format, note, and list of seasons
  into copies or wishes, including one wish for a whole show.
- To `internal/identity`: reading the proxy headers and finding the user's
  household.
- Rendering notes to HTML, to somewhere both can import.

Wording that only pages use stays in `internal/web`. Building a match's
details relies on form parsers in the kind packages, which the spreadsheet
import uses too.

**Done when** the existing page tests pass without changes to what they
expect, and each moved rule has its own tests where it now lives.

**Notes:**

## 2. API

Build everything in the API design in `internal/api`, mounted at `/api/v0`
beside the templ pages.

- Saves keep their own record for undo. The pages' receipts store a
  submitted form, which the API doesn't have, so the two stay separate until
  the pages are gone.
- Provider requests stop when the client goes away. Passing the request's
  context to the lookup already does this.

**Done when**

- Every endpoint has tests for its exact JSON, its errors, and using another
  household's copies and wishes.
- Sending the same save twice, including at the same moment, saves once.
- Every list is `[]` when empty, checked in tests.
- `curl` against `just run` works for a search, a save, and an undo.

**Notes:**

## 3. Frontend foundation

Set up the SvelteKit project, its place in the build, and an empty layout
with the header and footer.

**Needs Kaleb's OK first:** the `flake.nix` changes below.

- `web/`, the embedding, and the fallback route, as in the frontend design.
- `types.ts` with every shape in the API design, and `client.ts` with a
  function per endpoint and one error type.
- The layout, using `style.css` unchanged from `/static/`, and a page for
  addresses that don't exist.
- `just build`, `dev`, `test`, `lint`, and `generate` where they apply, and
  the README's development section.
- Find out what the deployed proxy sends when a login expires during a
  `fetch`, and have the client reload the page. This needs Kaleb's help,
  since it depends on the real deployment.

These settings worked together in a throwaway build:

```ts
// web/vite.config.ts
import adapter from '@sveltejs/adapter-static';

sveltekit({ adapter: adapter({ fallback: 'index.html' }) })
```

```jsonc
// web/tsconfig.json
{
  "extends": "$app/tsconfig",
  "compilerOptions": { "strict": true },
  "include": ["src", "vite.config.ts"],
  "contentMappers": [
    { "package": "@sveltejs/ts-content-mapper", "include": ["src/**/*"] }
  ]
}
```

```ts
// web/src/routes/+layout.ts
export const ssr = false;
```

```nix
# flake.nix
frontend = pkgs.buildNpmPackage {
  pname = "magpie-frontend";
  inherit version;
  src = ./web;
  npmDeps = pkgs.importNpmLock { npmRoot = ./web; };
  npmConfigHook = pkgs.importNpmLock.npmConfigHook;
  preBuild = "npm run check";
  installPhase = "cp -r build $out";
};

# in the magpie buildGoModule
preBuild = "cp -r ${frontend}/. web/build/";
```

- Scaffold with `npx sv create web --template minimal --types ts
  --no-add-ons`, then switch to `adapter-static`, `typescript@^7.1`, and
  `@sveltejs/ts-content-mapper`.
- `web/embed.go` needs `//go:embed all:build`. Without `all:`, Go skips
  `_app` because of its underscore.
- The scaffold's `web/.gitignore` ignores `/build` entirely. Change that so
  `web/build/.gitkeep` is tracked, and add an empty `web/static/.gitkeep`.
- Add `ignore ./web/node_modules` to `go.mod`.
- Register the fallback as `/`, not `GET /`, which Go's router refuses next
  to `/api/`.

**Done when**

- `nix build` makes one binary, and its runtime dependencies don't include
  Node.
- A clean checkout passes `just test` without building the frontend.
- An address magpie doesn't have shows the new frontend's "not found" page
  inside the normal header and footer.
- `just dev` serves the old pages and the new frontend against the same
  database.
- Using a field that isn't in `types.ts` fails `just lint`.

**Notes:**

## 4. Port home and items

- `/`: search, filters, results, "Show more", hidden matches, and adding the
  search text. The notice after saving comes in milestone 5.
- `/items/{id}`: details, notes, and the copies and wishlist tables with
  their inline forms.
- `/items/{id}/edit` and the three pages that confirm a delete.

Watch for these, which are easy to lose:

- Filters and search text are in the URL. Typing replaces the history entry
  rather than adding one.
- One form is open at a time, and opening another asks before discarding
  changes. Cancel doesn't ask.
- Focus moves to a form when it opens and back to what opened it. A row
  stays where it was on screen.
- Result counts are announced to screen readers.

**Done when** each page has been compared with the old one at phone and
desktop sizes, in light and dark, for a movie, a show, an album, and an
Other item, and any differences are listed in the notes.

**Notes:**

## 5. Port adding and the wishlist

- `/items/new`: matches for one kind at a time, as today.
- `/items/new/setup`: format, seasons, and details for new and existing
  titles, saving, and the possible duplicate prompt.
- The confirmations on the home page and season grid, with undo and "Keep on
  wishlist".
- `/wishlist`, with "Got it".

Watch for these:

- Season shortcuts: All, Missing, and Range, which takes two taps.
- A show stays on the season grid after saving. Everything else goes home.
- Undo returns to the form with everything still filled in, and so does
  reloading the page afterwards.
- A provider that doesn't answer still leaves a way to enter the title by
  hand.

**Done when** the comparison from milestone 4 is done for these pages, plus a
search with no TMDB token, a provider failure, and retrying a save after the
connection drops.

**Notes:**

## 6. Port the tools

`/tools`, `/rip-needed`, `/upgrades`, `/missing-seasons`, and `/duplicates`.

A row that was acted on stays in place, with its result and Undo, until you
leave the page. This can be done at the same time as milestone 5.

**Done when** the comparison from milestone 4 is done for these pages,
including acting on a row, undoing it, and an upgrade that someone else
already handled.

**Notes:**

## 7. Switch over

- Go through the templ page tests. Match each to an API test, a Vitest test,
  or a behavior that went away on purpose, and list the last group in the
  notes.
- Delete `internal/web`, `internal/ui`, htmx, and `app.js`, along with
  templ in `go.mod`, the dev shell, and `just generate`.
- Remove the parts of the kind packages that render forms. The spreadsheet
  import still needs some of their parsers.
- Move `style.css` into the frontend.
- Update the README and `docs/style.md`, including its rule that everything
  works without JavaScript.

**Needs Kaleb's OK first:** removing templ from `flake.nix`, and the switch
itself, after he's tried the new frontend.

**Done when** nothing refers to templ or htmx apart from old design
documents, and Kaleb has used the new version on his phone.

**Notes:**

## Later

Not part of the port. Each gets its own design.

- **Combined search.** One box that asks the catalog, TMDB, and MusicBrainz
  together. Each group loads, fails, and retries on its own. This is the
  first thing to do after the switch.
- **Command-line client.** It can import the Go structs in `internal/api`.
  How it signs in through oauth2-proxy is an open question.
- **Shared CSS and components.** Split `style.css` into variables, base
  elements, component classes, and magpie's layout, once a second app wants
  them.
- **OpenAPI.** Worth it when `types.ts` keeps drifting from the Go structs,
  or a client that isn't Go or TypeScript appears.
