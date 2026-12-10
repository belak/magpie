# Magpie

A catalog of the physical media a family owns, built to answer one question
quickly from a phone in a thrift store: do we already have this, in what
format, and have we ripped it?

Magpie tracks **items** (a movie, a show, an album, anything else) and the
**copies** each household owns. Copies have a format and a ripped flag, and
each TV copy is one season. Households keep a **wishlist** of items, or
specific seasons, they're looking for. Adding something starts with the
item itself; copies and wishlist entries are added on its page. The catalog is shared, so searching
for something shows who in the family already has it.

The design lives in
[docs/superpowers/specs/2026-12-09-magpie-design.md](docs/superpowers/specs/2026-12-09-magpie-design.md),
with the visual design and later changes in
[docs/superpowers/specs/2026-12-10-design-pass-design.md](docs/superpowers/specs/2026-12-10-design-pass-design.md).
How Magpie looks is written down in [docs/style.md](docs/style.md).

## Development

Tools come from the Nix dev shell (`direnv allow`, or `nix develop`).

```sh
just run       # serve on 127.0.0.1:8080 with a dev user and dev/magpie.db
just dev       # same, restarting on Go changes
just test
just lint
just generate  # after editing .sql or .templ files; generated code is committed
```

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
| `--log-format`   | `MAGPIE_LOG_FORMAT`    | `json`                           |
| `--log-level`    | `MAGPIE_LOG_LEVEL`     | `info`                           |

The first time someone signs in, Magpie asks them to join an existing
household or create one.
