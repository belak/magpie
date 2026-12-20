# Magpie Guided Import

Or: Mostly Harmless Data

## Why

The family's collection lives in a Google Sheet: about 1,500 movies and
albums worth keeping. Its years are often wrong and some rows have been
overwritten, so copying it in as-is would carry those mistakes into the
catalog. Entering each title by hand with provider lookup gets the data
right but is slow.

Guided import does the lookup for every line and proposes a match where
it's sure of one. A person confirms the proposals in a list, a page at a
time, and adds anything that needs changes, or has no match, on the add
page. Nothing is added without a person saying so. It runs once, for the
initial load.

## Goals

- Paste lines of year and title (movies) or year, artist, and title
  (music), copied straight from the sheet. The year can be left off, and
  for music the artist too.
- Propose a match for a line when there's exactly one confident provider
  match, and list the proposals to confirm with one click for many.
- Show each line as pasted beside its match, so one that's way off
  stands out.
- Send anything needing changes, or without a match, to the add page,
  where every field can be edited.
- Survive across sessions: the queue is in the database, so the work can
  be spread over several evenings and devices.

## Non-goals

- TV. Owned seasons vary too much for a one-click add; shows go through
  the add page.
- Other kind and the sheet's Wishlist and Backlog tabs. They're small and
  go through the normal pages.
- Reading the sheet's other columns. Format and ripped are set per paste.
- Keeping the import around. Once the queue is done, the import pages and
  table can be removed.

## How it works

### Pasting

`/import` has a kind picker (Movie, Music), the add page's format select
and ripped checkbox, and a text box. Copying cells from Sheets gives
tab-separated lines, which is the expected input; commas work too.

- Movie lines are `year, title`; music lines are `year, artist, title`.
  The year can be left off, and so can a music line's artist. With tabs, a
  first column that's a year (or blank) is the year column and extra
  columns are ignored. Without tabs, a line starting with a year and a
  comma has it split off, and a music line's artist is split off at the
  next comma; the title keeps any other commas ("Monsters, Inc.").
- A first line of column names ("Year", "Title", "Artist") is skipped.
- A line that repeats one already in the queue (same kind, artist, title,
  and year, ignoring case and punctuation) is dropped, so pasting a tab
  twice is harmless.
- Every line gets the paste's format and ripped flag and belongs to the
  viewer's household. The page says how many lines were queued and how
  many dropped.

To import a tab, filter or sort the sheet by format and ripped and paste
each group with matching settings.

### Matching

Each provider gets one goroutine, owned by the server, that works through
its pending lines one at a time with the kind's existing `catalog.Lookup`.
Music doesn't hold up movies. A paste wakes the matchers; otherwise they
check for due lines every 30 seconds.

For each line it searches the title (artist and title for music) and
compares results to the line. Titles compare after dropping case,
punctuation, and a leading article, the way sort titles do.

Sheet titles often carry a grouping prefix: "007: Skyfall", "Harry Potter
1: The Sorcerer's Stone", "Star Trek TNG 1: Generations". A result has
the line's title when it matches the whole title, or ends with the part
after the first colon on a word boundary ("Harry Potter and the Chamber
of Secrets", "Star Trek: Generations"). When the first search finds
nothing with the title, the matcher searches again with just that part.

- **Proposed:** exactly one result with the line's title (and artist)
  and a year within one of the line's. The match is stored with the
  line, noting a year that differs.
- **No match:** anything else, with a reason: no results, several
  plausible results, a title match more than a year off ("sheet says
  2005, TMDB has 2001"), or a lookup that kept failing.

A line without a year has nothing to rule out a different film that
ends the same way, so its proposal must be the only result with exactly
its title, and that result must have a year to show when confirming.
Otherwise it has no match: "3 results on TMDB have this title". In a
sample of twenty titles from the sheet without years, about half got a
proposal.

### Rate limits and retries

Providers are shared with the add page's lookup, so limits apply to both
together.

- **Pacing.** The MusicBrainz client already waits a second between
  requests. The TMDB client gets the same pacing at four requests a
  second, far under TMDB's limit.
- **Being told to slow down.** Both clients return a rate-limited error,
  carrying `Retry-After` when sent, for 429 and for MusicBrainz's 503.
- **Provider backoff.** When a lookup is rate limited or fails, the
  matcher pauses that provider rather than moving on to the next line, so
  an outage doesn't burn through every line's attempts. The pause doubles
  with each failure in a row, up to 15 minutes. It starts at 30 seconds,
  or at `Retry-After` when the provider sends one, and is never shorter
  than `Retry-After`. MusicBrainz often answers 503 with
  `Retry-After: 1`; doubling from there keeps a busy MusicBrainz from
  being asked again every second. A successful lookup resets it.
- **Line retries.** A failure other than rate limiting also counts
  against the line, which waits a minute, doubling, before its next try.
  After five failed attempts it needs a look, with the last error.
  Rate-limited tries don't count against the line.

The matcher never adds anything, so a restart mid-line just repeats the
lookup.

### Confirming

`/import` shows the queue's counts and, while lines are pending,
refreshes itself with htmx. Below them:

- **To confirm:** proposals, fifty at a time, each showing the line as
  pasted with its format, then the match ("→ Harry Potter and the Chamber
  of Secrets (2002)"), and any note: a year that differs, or that the
  match is already in the catalog. Every row starts checked; "Confirm
  checked" adds them. Each row also has Edit and Skip.
- **No match:** lines without a proposal, with the reason, Add by hand,
  and Skip.
- Added, already had, and skipped lines, collapsed. Skipped lines can be
  added by hand later.
- "Clear finished lines" removes added and already-had lines. "Clear the
  queue", after asking, removes every line. Either way, items already
  added stay in the catalog.

Confirming adds the match's item with the provider's title and year and
the line's copy. When the match is already on an item, the copy is added
there; when the household already has a copy, nothing is added and the
line is marked already had.

**Edit** and **Add by hand** open the add page for the line: filled in
from its match, or searching for its title when it has none, with one
copy in the line's format. A "From the sheet" panel shows the line as
pasted. Every field can be changed, including title and sort title to
keep a grouping prefix. The add page's lookup carries the line through
searches and picks. Saving marks the line added and returns to the list;
Skip marks it skipped. When the picked match is already in the catalog,
the panel offers to use that item, adding the copy there.

### Storage

A migration adds `import_lines`: kind, household, year, artist, title,
format, ripped, state (pending, proposed, nomatch, added, had, skipped),
reason, the proposed match (provider, ID, and the values it fills in),
attempt count, when it's next due, the item it ended up on, and
timestamps.

The queue is in the database because matching music takes a while, the
work is spread over days and devices, and a deploy shouldn't lose it. It
also makes adding more lines later just another paste.

## Testing

- Parsing: tabs and commas, header rows, blank years, titles with commas,
  duplicate lines.
- Matching, with a fake lookup: one result a year off is proposed with a
  note; a bigger gap, no results, and several results have no match;
  grouping prefixes match the provider's titles; a search without the
  prefix follows when the first finds nothing.
- Confirming: a new item takes the provider's title with the line's
  copy; a match already in the catalog gets the copy; one the household
  already has adds nothing.
- Retries, with a fake clock: rate limits pause the provider, double
  while repeated, honor `Retry-After`, and don't count against the line;
  other errors back off the provider and the line, and the fifth failure
  has no match; a success resets the backoff.
- Web: pasting queues lines with the paste's format; confirming checked
  lines adds only those; Edit opens the add page filled in from the
  match, keeps the line through lookups, and saving marks it added; Skip;
  using an existing item.

## Calls made in this note

- Confidence for a proposal is the line's title (whole, or after its
  prefix) and a year within one, with no fuzzy matching. Every line is
  still confirmed by a person.
- Confirmed items always take the provider's title. Overrides, such as
  keeping a prefix, are made with Edit.
- The worker runs inside `magpie serve` rather than as a separate
  command, so the import needs nothing on the server's command line.
- Lines belong to the household that pasted them; anyone can review them,
  like everything else in Magpie.
