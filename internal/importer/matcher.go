package importer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/belak/x/slogx"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/provider"
	"github.com/belak/magpie/internal/store/db"
)

const (
	// idlePoll is how often an idle matcher looks for lines that came
	// due, when no paste wakes it first.
	idlePoll = 30 * time.Second
	// Provider backoff after a failed or rate-limited lookup.
	minProviderBackoff = 30 * time.Second
	maxProviderBackoff = 15 * time.Minute
	// Line backoff after a failed lookup, doubling per attempt.
	lineBackoff = time.Minute
	// maxAttempts is how many failed lookups a line gets before it needs
	// a look.
	maxAttempts = 5
	// lookupTimeout bounds one search, including waiting for the
	// provider's pacing.
	lookupTimeout = time.Minute
)

// Run matches queued lines until ctx is done, one matcher per importable
// kind so a slow provider doesn't hold up the others.
func (im *Importer) Run(ctx context.Context) {
	var wg sync.WaitGroup
	for kind, lookup := range im.cfg.Lookups {
		m := &matcher{im: im, kind: kind, lookup: lookup}
		wg.Go(func() { m.run(ctx) })
	}
	wg.Wait()
}

// matcher works through one kind's pending lines, backing off its
// provider when lookups fail or are rate limited.
type matcher struct {
	im     *Importer
	kind   string
	lookup catalog.Lookup

	backoff     time.Duration // last provider pause; 0 after a success
	pausedUntil time.Time
}

func (m *matcher) run(ctx context.Context) {
	for {
		if wait := m.pausedUntil.Sub(m.im.cfg.Now()); wait > 0 {
			if !sleep(ctx, wait, nil) {
				return
			}
		}
		worked, err := m.step(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			m.im.cfg.Logger.Error("import matcher failed",
				slogx.String("kind", m.kind), slogx.Err(err))
		}
		if !worked && !sleep(ctx, idlePoll, m.im.wake[m.kind]) {
			return
		}
	}
}

// step matches the next due line, if there is one. worked is false when
// there was nothing to do.
func (m *matcher) step(ctx context.Context) (worked bool, err error) {
	row, err := db.New(m.im.cfg.DB).NextDueImportLine(ctx, db.NextDueImportLineParams{
		Kind: m.kind, DueAt: m.im.cfg.Now().Unix(),
	})
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("next import line: %w", err)
	}
	return true, m.match(ctx, row)
}

// match looks one line up and records what it proposes.
func (m *matcher) match(ctx context.Context, row db.ImportLine) error {
	e := entryFromRow(row)
	matches, err := m.search(ctx, e.Line, e.Title)
	// Nothing with the title: try again without a grouping prefix like
	// "007: ", which a provider may not see past.
	if rest := unprefixed(e.Title); err == nil && rest != "" && !hasSameTitle(e.Line, matches) {
		var more []catalog.Match
		more, err = m.search(ctx, e.Line, rest)
		matches = append(matches, more...)
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return m.failed(ctx, e, row.Attempts, err)
	}
	m.backoff = 0

	// Only propose: a person confirms or edits every line.
	best, reason := decide(e.Line, matches, m.lookup.ProviderLabel())
	if best == nil {
		e.State, e.Reason = StateNoMatch, reason
		return m.save(ctx, e, row.Attempts, time.Time{})
	}
	e.State, e.Reason, e.Match = StateProposed, yearNote(e.Line, *best, m.lookup.ProviderLabel()), best
	return m.save(ctx, e, row.Attempts, time.Time{})
}

func (m *matcher) save(ctx context.Context, e Entry, attempts int64, due time.Time) error {
	err := save(ctx, db.New(m.im.cfg.DB), e, StatePending, attempts, due)
	if errors.Is(err, catalog.ErrNotFound) {
		return nil // The line was cleared or handled during the lookup.
	}
	return err
}

// search looks title up, with the line's artist for music.
func (m *matcher) search(ctx context.Context, line Line, title string) ([]catalog.Match, error) {
	query := title
	if line.Artist != "" {
		query = line.Artist + " " + title
	}
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	return m.lookup.Search(ctx, query)
}

// failed pauses the provider after a lookup error. A rate limit doesn't
// count against the line; anything else does, and the line waits longer
// each time until it needs a look.
func (m *matcher) failed(ctx context.Context, e Entry, attempts int64, err error) error {
	now := m.im.cfg.Now()

	// The pause doubles with each failure in a row. A provider's
	// Retry-After is the least it can be, and seeds the doubling, so a
	// provider that keeps saying "wait a second" is waited on longer
	// each time rather than asked again every second.
	var limited *provider.RateLimitedError
	isLimited := errors.As(err, &limited)
	floor := minProviderBackoff
	if isLimited && limited.RetryAfter > 0 {
		floor = limited.RetryAfter
	}
	// The cap limits the doubling, never a provider's own Retry-After.
	m.backoff = max(min(m.backoff*2, maxProviderBackoff), floor)
	m.pausedUntil = now.Add(m.backoff)

	if isLimited {
		m.im.cfg.Logger.Warn("import lookups rate limited",
			slogx.String("kind", m.kind), slogx.Duration("pause", m.backoff))
		return nil
	}

	attempts++
	m.im.cfg.Logger.Warn("import lookup failed",
		slogx.String("kind", m.kind), slogx.Int64("line", e.ID),
		slogx.Int64("attempt", attempts), slogx.Err(err))
	if attempts >= maxAttempts {
		e.State, e.Reason = StateNoMatch, "Lookups kept failing: "+err.Error()
		return m.save(ctx, e, attempts, time.Time{})
	}
	due := now.Add(lineBackoff << (attempts - 1))
	return m.save(ctx, e, attempts, due)
}

// sleep waits for d, a wake, or ctx; it reports false when ctx is done.
func sleep(ctx context.Context, d time.Duration, wake <-chan struct{}) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
	case <-wake:
	}
	return true
}
