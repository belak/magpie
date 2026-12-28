package importer

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/movie"
	"github.com/belak/magpie/internal/kind/music"
	"github.com/belak/magpie/internal/provider"
	"github.com/belak/magpie/internal/store/storetest"
)

// fakeLookup answers searches from results, or with err.
type fakeLookup struct {
	results map[string][]catalog.Match
	err     error
	calls   int
}

func (*fakeLookup) Provider() string      { return "tmdb" }
func (*fakeLookup) ProviderLabel() string { return "TMDB" }
func (*fakeLookup) IsRef(string) bool     { return false }
func (*fakeLookup) PageURL(id string) string {
	return "https://www.themoviedb.org/" + id
}
func (f *fakeLookup) Search(_ context.Context, query string) ([]catalog.Match, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return f.results[query], nil
}
func (*fakeLookup) Fetch(context.Context, string) (catalog.Match, error) {
	return catalog.Match{}, catalog.ErrNotFound
}

type fixture struct {
	im     *Importer
	svc    *catalog.Service
	lookup *fakeLookup
	now    time.Time
	m      *matcher
	home   int64 // the importing household
	other  int64
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	database := storetest.Open(t)
	mv, mu := movie.New(), music.New()
	svc := catalog.NewService(database, catalog.NewRegistry(mv, mu))
	f := &fixture{svc: svc, lookup: &fakeLookup{results: map[string][]catalog.Match{}}}
	f.now = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	f.im = New(Config{
		DB: database, Catalog: svc,
		Kinds:   map[string]Kind{"movie": mv, "music": mu},
		Lookups: map[string]catalog.Lookup{"movie": f.lookup},
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now:     func() time.Time { return f.now },
	})
	f.m = &matcher{im: f.im, kind: "movie", lookup: f.lookup}
	for _, name := range []string{"Home", "Other"} {
		h, err := svc.CreateHousehold(t.Context(), name)
		assert.NoError(t, err)
		if f.home == 0 {
			f.home = h.ID
		} else {
			f.other = h.ID
		}
	}
	return f
}

// queue adds one movie line for the home household and returns its ID.
func (f *fixture) queue(t *testing.T, l Line) int64 {
	t.Helper()
	n, err := f.im.Add(t.Context(), f.home, "movie", "DVD", true, []Line{l})
	assert.NoError(t, err)
	assert.Equal(t, 1, n)
	entries, err := f.im.Entries(t.Context(), f.home)
	assert.NoError(t, err)
	return entries[len(entries)-1].ID
}

func (f *fixture) step(t *testing.T) bool {
	t.Helper()
	worked, err := f.m.step(t.Context())
	assert.NoError(t, err)
	return worked
}

func (f *fixture) entry(t *testing.T, id int64) Entry {
	t.Helper()
	e, err := f.im.Entry(t.Context(), f.home, id)
	assert.NoError(t, err)
	return e
}

func TestAddSkipsDuplicates(t *testing.T) {
	f := newFixture(t)
	lines := []Line{{Year: year(1993), Title: "The Firm"}, {Year: year(1993), Title: "Firm"}, {Title: "The Firm"}}
	n, err := f.im.Add(t.Context(), f.home, "movie", "DVD", false, lines)
	assert.NoError(t, err)
	assert.Equal(t, 2, n)
	n, err = f.im.Add(t.Context(), f.home, "movie", "DVD", false, lines)
	assert.NoError(t, err)
	assert.Equal(t, 0, n)

	_, err = f.im.Add(t.Context(), f.home, "tv", "DVD", false, lines)
	assert.Error(t, err)
}

func TestRateLimitBacksOffWithoutCountingAgainstLine(t *testing.T) {
	f := newFixture(t)
	f.lookup.err = &provider.RateLimitedError{Provider: "tmdb", RetryAfter: 2 * time.Minute}
	id := f.queue(t, Line{Year: year(1993), Title: "The Firm"})

	assert.True(t, f.step(t))
	assert.Equal(t, f.now.Add(2*time.Minute), f.m.pausedUntil)
	e := f.entry(t, id)
	assert.Equal(t, StatePending, e.State)
	// Still due: a rate limit doesn't push the line back or count against
	// it. Asked to wait again, the matcher waits twice as long.
	assert.True(t, f.step(t))
	assert.Equal(t, 2, f.lookup.calls)
	assert.Equal(t, f.now.Add(4*time.Minute), f.m.pausedUntil)

	// A Retry-After past the cap is still honored.
	f.lookup.err = &provider.RateLimitedError{Provider: "tmdb", RetryAfter: time.Hour}
	assert.True(t, f.step(t))
	assert.Equal(t, f.now.Add(time.Hour), f.m.pausedUntil)

	// Without Retry-After, the pause doubles from the minimum.
	f.lookup.err = &provider.RateLimitedError{Provider: "tmdb"}
	f.m.backoff = 0
	assert.True(t, f.step(t))
	assert.Equal(t, f.now.Add(minProviderBackoff), f.m.pausedUntil)
	assert.True(t, f.step(t))
	assert.Equal(t, f.now.Add(2*minProviderBackoff), f.m.pausedUntil)
}

func TestFailuresBackOffThenNeedReview(t *testing.T) {
	f := newFixture(t)
	f.lookup.err = errors.New("connection refused")
	id := f.queue(t, Line{Year: year(1993), Title: "The Firm"})

	wantPause := minProviderBackoff
	for attempt := range maxAttempts - 1 {
		assert.True(t, f.step(t))
		assert.Equal(t, f.now.Add(wantPause), f.m.pausedUntil)
		wantPause = min(wantPause*2, maxProviderBackoff)
		e := f.entry(t, id)
		assert.Equal(t, StatePending, e.State)

		// Not due again until its own backoff passes.
		assert.False(t, f.step(t))
		f.now = f.now.Add(lineBackoff << attempt)
	}
	assert.True(t, f.step(t))
	e := f.entry(t, id)
	assert.Equal(t, StateNoMatch, e.State)
	assert.Equal(t, "Lookups kept failing: connection refused", e.Reason)

	// A success resets the provider's backoff.
	f.lookup.err = nil
	f.queue(t, Line{Year: year(1999), Title: "The Matrix"})
	assert.True(t, f.step(t))
	assert.Equal(t, time.Duration(0), f.m.backoff)
}

func TestMatchProposesWithoutAdding(t *testing.T) {
	f := newFixture(t)
	f.lookup.results["The Firm"] = []catalog.Match{match("37233", "The Firm", "1993", "")}
	id := f.queue(t, Line{Year: year(1994), Title: "The Firm"})

	assert.True(t, f.step(t))
	e := f.entry(t, id)
	assert.Equal(t, StateProposed, e.State)
	assert.Equal(t, "37233", e.Match.ID)
	assert.Equal(t, "1993", e.Match.Values.Get("year"))
	assert.Equal(t, "Sheet says 1994, TMDB has 1993.", e.Reason)
	assert.Zero(t, e.ItemID)
	views, err := f.svc.Search(t.Context(), catalog.SearchQuery{})
	assert.NoError(t, err)
	assert.Equal(t, 0, len(views))

	// Nothing left to do.
	assert.False(t, f.step(t))
}

func TestMatchNoMatch(t *testing.T) {
	f := newFixture(t)
	f.lookup.results["The Firm"] = []catalog.Match{match("37233", "The Firm", "1993", "")}
	id := f.queue(t, Line{Year: year(2005), Title: "The Firm"})
	assert.True(t, f.step(t))
	e := f.entry(t, id)
	assert.Equal(t, StateNoMatch, e.State)
	assert.Equal(t, "Sheet says 2005, TMDB has 1993.", e.Reason)
	assert.Zero(t, e.Match)
}

func TestMatchRetriesWithoutPrefix(t *testing.T) {
	f := newFixture(t)
	// The provider can't see past the prefix, but finds the rest.
	f.lookup.results["The Wrath of Khan"] = []catalog.Match{match("154", "Star Trek II: The Wrath of Khan", "1982", "")}
	id := f.queue(t, Line{Year: year(1982), Title: "Star Trek 2: The Wrath of Khan"})

	assert.True(t, f.step(t))
	assert.Equal(t, 2, f.lookup.calls)
	e := f.entry(t, id)
	assert.Equal(t, StateProposed, e.State)
	assert.Equal(t, "154", e.Match.ID)
	assert.Equal(t, "", e.Reason)
}

func TestConfirm(t *testing.T) {
	f := newFixture(t)
	f.lookup.results["Harry Potter 1: The Sorcerer's Stone"] = []catalog.Match{
		match("671", "Harry Potter and the Sorcerer's Stone", "2001", ""),
	}
	id := f.queue(t, Line{Year: year(2001), Title: "Harry Potter 1: The Sorcerer's Stone"})
	assert.True(t, f.step(t))

	e, err := f.im.Confirm(t.Context(), f.home, id, nil)
	assert.NoError(t, err)
	assert.Equal(t, StateAdded, e.State)
	got := f.entry(t, id)
	assert.Equal(t, StateAdded, got.State)
	view, err := f.svc.GetItem(t.Context(), *got.ItemID)
	assert.NoError(t, err)
	// Always the provider's title.
	assert.Equal(t, "Harry Potter and the Sorcerer's Stone", view.Item.Title)
	assert.Equal(t, int64(2001), *view.Item.Year)
	assert.Equal(t, 1, len(view.Copies))
	assert.Equal(t, "DVD", view.Copies[0].Format)
	assert.Equal(t, `{"ripped":true}`, string(view.Copies[0].Details))
}

func TestConfirmExistingItem(t *testing.T) {
	f := newFixture(t)
	firm := match("37233", "The Firm", "1993", "")
	f.lookup.results["The Firm"] = []catalog.Match{firm}
	item, err := f.svc.CreateItem(t.Context(), catalog.ItemInput{
		Kind: "movie", Title: "The Firm", External: &catalog.ExternalRef{Provider: "tmdb", ID: "37233"},
	}, []catalog.CopyInput{{HouseholdID: f.other, Format: "VHS"}}, nil)
	assert.NoError(t, err)

	// Another household's copy: ours is added to the same item.
	id := f.queue(t, Line{Year: year(1993), Title: "The Firm"})
	assert.True(t, f.step(t))
	e := f.entry(t, id)
	existing, hasCopy, ok, err := f.im.Existing(t.Context(), e)
	assert.NoError(t, err)
	assert.True(t, ok)
	assert.False(t, hasCopy)
	assert.Equal(t, item.ID, existing.ID)
	e, err = f.im.Confirm(t.Context(), f.home, id, nil)
	assert.NoError(t, err)
	assert.Equal(t, StateAdded, e.State)
	assert.Equal(t, item.ID, *e.ItemID)

	// Now we have one: confirming a second line adds nothing.
	id = f.queue(t, Line{Year: year(1994), Title: "The Firm"})
	assert.True(t, f.step(t))
	e = f.entry(t, id)
	_, hasCopy, _, err = f.im.Existing(t.Context(), e)
	assert.NoError(t, err)
	assert.True(t, hasCopy)
	e, err = f.im.Confirm(t.Context(), f.home, id, nil)
	assert.NoError(t, err)
	assert.Equal(t, StateHad, e.State)
	view, err := f.svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)
	assert.Equal(t, 2, len(view.Copies))
}

func TestMatcherDoesNotOverwriteHandledLine(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	id := f.queue(t, Line{Year: year(1993), Title: "The Firm"})
	pending := f.entry(t, id)
	assert.NoError(t, f.im.Skip(ctx, f.home, id))

	proposal := match("37233", "The Firm", "1993", "")
	pending.State, pending.Match = StateProposed, &proposal
	assert.NoError(t, f.m.save(ctx, pending, 0, time.Time{}))
	assert.Equal(t, StateSkipped, f.entry(t, id).State)
}

func TestImportRollsBackCatalogWriteWhenQueueUpdateFails(t *testing.T) {
	for _, existing := range []bool{false, true} {
		name := "new title"
		if existing {
			name = "existing title"
		}
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			ctx := t.Context()
			proposal := match("37233", "The Firm", "1993", "")
			if existing {
				_, err := f.svc.CreateItem(ctx, catalog.ItemInput{
					Kind: "movie", Title: "The Firm",
					External: &catalog.ExternalRef{Provider: proposal.Provider, ID: proposal.ID},
				}, nil, nil)
				assert.NoError(t, err)
			}
			id := f.queue(t, Line{Year: year(1993), Title: "The Firm"})
			_, err := f.im.cfg.DB.ExecContext(ctx, `
				CREATE TRIGGER reject_added BEFORE UPDATE OF state ON import_lines
				WHEN NEW.state = 'added' BEGIN SELECT RAISE(ABORT, 'queue update rejected'); END;
			`)
			assert.NoError(t, err)

			if existing {
				_, err = f.im.Confirm(ctx, f.home, id, &proposal)
			} else {
				err = f.im.AddManual(ctx, f.home, id,
					catalog.ItemInput{Kind: "movie", Title: "The Firm"},
					[]catalog.CopyInput{{Format: "DVD"}})
			}
			assert.Error(t, err)
			assert.Contains(t, err.Error(), "queue update rejected")
			assert.Equal(t, StatePending, f.entry(t, id).State)
			views, err := f.svc.Search(ctx, catalog.SearchQuery{})
			assert.NoError(t, err)
			if existing {
				assert.Equal(t, 1, len(views))
				assert.Equal(t, 0, len(views[0].Copies))
			} else {
				assert.Equal(t, 0, len(views))
			}
		})
	}
}

func TestSkipAndAddManual(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	id := f.queue(t, Line{Year: year(1999), Title: "The Matrix"})
	assert.NoError(t, f.im.Skip(ctx, f.home, id))
	assert.Equal(t, StateSkipped, f.entry(t, id).State)

	in := catalog.ItemInput{Kind: "movie", Title: "The Matrix"}
	copies := []catalog.CopyInput{{HouseholdID: f.other, Format: "DVD"}}
	assert.NoError(t, f.im.AddManual(ctx, f.home, id, in, copies))
	got := f.entry(t, id)
	assert.Equal(t, StateAdded, got.State)
	view, err := f.svc.GetItem(ctx, *got.ItemID)
	assert.NoError(t, err)
	assert.Equal(t, "The Matrix", view.Item.Title)
	assert.Equal(t, f.home, view.Copies[0].HouseholdID)
}
