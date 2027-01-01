# Magpie API and Single-Page App

Or: The Magpie Formerly Known as Server-Rendered

Status: shelved on 2026-12-31. The [roadmap](../plans/2026-12-30-api-and-spa-roadmap.md)
says why. This still describes households, which
[collections](2026-12-31-collections-design.md) replaced.

This covers why and how magpie moves from server-rendered pages to a JSON
API and a single-page app. Two documents go with it:

- [The API design](2026-12-30-api-v0-design.md), which Kaleb reviews before
  anything is built on it.
- [The roadmap](../plans/2026-12-30-api-and-spa-roadmap.md), which has the
  milestones, their status, and how to pick up the next one.

## Why

Magpie renders its pages in Go with templ and uses htmx for the parts that
update in place. That has worked, but four things push past it:

- A command-line client would need an API.
- So would native apps, which may come later.
- Other apps may want to share magpie's components.
- Kaleb wants more interactive search and adding, such as one search that
  asks TMDB and MusicBrainz at the same time and can retry one that failed.
  Keeping that state in htmx fragments is awkward.

The API is the strongest reason. Once it exists, keeping server-rendered
pages beside it means maintaining the same behavior twice.

The original design (`2026-12-09-magpie-design.md`) turned down a
single-page app because the extra API surface had sunk earlier attempts.
That risk is still real. This design limits it by porting magpie as it is,
so there's always a working version to compare against.

## Port first, improve later

The new frontend does what magpie does today: same pages, same URLs, same
words, same stylesheet. A difference found during the port is then a bug,
not a decision to discuss.

Ideas that come up along the way go in the roadmap's list for later. The
combined search is first on it.

A few differences can't be avoided:

- Magpie stops working without JavaScript.
- The full-page forms for browsers without JavaScript go away. With
  JavaScript on, those forms already open in place.
- The pages that confirm deleting a copy or wish move under their item, such
  as `/items/7/copies/12/delete`. Only the item page links to them.

## Non-goals

- Changing behavior, the data model, or the visual design.
- The command-line client, native apps, and signing in to either.
- OpenAPI, or generating types from Go.
- A shared component package. That waits for a second app that needs it.
- Offline use.

## Anti-goals

- A component library designed up front, which is how `@belak/ui` became
  its own project.
- Rules that decide or change data written in TypeScript. Go decides, and
  the frontend arranges what it's given.
- Build output in git.

## Approaches considered

**Keep templ and add small Svelte widgets.** This is the least work, but
leaves two ways to render a page for good, and doesn't produce an API.

**Go routes that send page data to Svelte.** This avoids a client router,
but turns into a single-page app with extra handlers once every page is
converted.

**A JSON API and a single-page app.** Picked. It has the most moving parts,
and the API is something Kaleb wants anyway.

For the framework, Preact has the better record on breaking changes and
React the bigger ecosystem. Svelte won on ergonomics, since most of
magpie's interface is forms and local state. SvelteKit comes with it so
that routing and data loading aren't hand-built.

For types, `oapi-codegen` and Orval would keep Go and TypeScript in step
from one OpenAPI file, but add two generators and a large spec. Hand-written
types are much simpler while the API is small.

For switching over, pages could move one at a time in production. That
gives earlier feedback, but links, styles, and undo would have to work
across two frontends. Instead the new frontend is finished in development,
where the old and new versions run side by side, and then replaces the old
one in a single change.

## Stack

- SvelteKit 3 and Svelte 5, using `adapter-static` with server rendering
  turned off
- TypeScript 7.1, checked by `svelte-check`
- npm, with `package-lock.json` committed
- Vitest for frontend logic
- plain CSS
- `net/http` and `encoding/json` for the API, with no new Go dependencies

SvelteKit features that need a JavaScript server aren't used: form actions,
remote functions, and `+page.server.ts`.

`svelte-check` still calls its TypeScript 7.1 support experimental. It needs
`@sveltejs/ts-content-mapper` in `tsconfig.json`, and explicit types on
route exports, such as `export const load: PageLoad`. If it causes trouble,
going back to TypeScript 6 is a small change to dependencies and config.

## Layout

```
internal/api/            v0 handlers, and their request and response structs
internal/identity/       the signed-in user, shared by api and web
internal/web/            the templ pages, deleted at the end
web/
  embed.go               embeds build/
  package.json
  src/lib/api/types.ts   the API's types, written by hand
  src/lib/api/client.ts  the only code that calls fetch
  src/lib/components/    parts used by more than one page
  src/routes/
```

Some rules live in `internal/web` today, such as which copies are worth
upgrading and which seasons are missing. They move into `internal/catalog`
first, so the templ pages and the API use the same code. The existing page
tests show that nothing changed.

## Serving

`/api/` goes to the API, and an unknown path there is a 404 in the API's
error shape. `/_app/` serves the built files, and a missing one is a 404.
Everything else gets SvelteKit's `index.html`, which is how most Go programs
serve a single-page app. Until the switch, templ pages keep their more
specific routes, so only addresses that don't exist today reach the new
frontend.

Go's router rejects `GET /` next to `/api/` without a method, so the
fallback is registered as `/` and checks the method itself.

Files under `/_app/immutable/` have a hash in their names and are cached for
good. `index.html` is checked on every load, so a deploy takes effect the
next time a page loads.

## Building

**Nix.** `flake.nix` gains a `buildNpmPackage` that type-checks and builds
the frontend. It uses `importNpmLock`, so there's no npm hash to update. The
Go build copies the result into `web/build/` before compiling. The dev shell
gains `nodejs`.

**Without a frontend build.** `web/build/` is ignored apart from an empty
`.gitkeep`, which lets Go compile from a clean checkout. The file also lives
in `web/static/`, so building the frontend puts it back. A binary built
without the frontend says so instead of showing a blank page.

**Local recipes.** `just build` builds the frontend and then the binary.
`just dev` runs Go and Vite together, with Vite forwarding `/api` and
`/static` to Go. The old pages are on Go's port and the new ones on Vite's,
using the same database. `just test` and `just lint` cover both languages.
`go.mod` ignores `web/node_modules`.

## CSS

The new frontend uses `style.css` unchanged and keeps the markup and class
names it expects. Splitting it into parts that other apps could share comes
after the port. Svelte's `<style>` blocks aren't used during the port, so
there's one place to look when something is out of line.

## Testing

- Go tests cover each endpoint's JSON, errors, and household permissions.
- Vitest covers logic such as season ranges and list wording.
- The templ page tests stay until the switch. Before they're deleted, each
  one is matched to an API test, a Vitest test, or a behavior that went away
  on purpose.
- There's no end-to-end suite. Each ported page is compared with the old one
  in a browser, at phone and desktop sizes.

## What it costs

- Roughly 1,600 lines of templ are rewritten in Svelte.
- A new kind needs a Go package and a Svelte form, where it used to need
  only the Go package.
- Nothing visible improves until the port is done.
- SvelteKit has a major release every year or two. Staying on an old one for
  a while is fine, since only the build uses it.
- A first visit downloads about 35 kB of compressed framework code before
  the first API call. Later visits use the cached copy.

## What was tested

A throwaway build on 2026-12-29 confirmed that:

- SvelteKit 3, `adapter-static`, and TypeScript 7.1 work together
- using a field missing from `types.ts` fails `svelte-check`
- a clean checkout compiles without the frontend
- the Nix build makes one binary that serves the frontend and a sample
  endpoint, with no Node among its runtime dependencies
- Firefox renders a page from that binary using data from the endpoint
- Vite forwards `/api` to Go

It did not cover an expired login. When oauth2-proxy's session runs out, a
`fetch` may get a redirect to the sign-in page instead of JSON. The
foundation milestone has to find out what the deployed proxy does and make
the frontend reload the page.
