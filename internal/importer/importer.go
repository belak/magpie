package importer

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"time"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/store/db"
)

// Line states. Nothing is added until a person confirms a proposal or
// saves the line from the add page.
const (
	StatePending  = "pending"  // waiting for the matcher
	StateProposed = "proposed" // has a match to confirm
	StateNoMatch  = "nomatch"  // nothing certain; needs adding by hand
	StateAdded    = "added"    // its item or copy was added
	StateHad      = "had"      // the household already had it
	StateSkipped  = "skipped"  // a person skipped it
)

// Kind is what the importer needs from a kind to turn a match into an
// item and a copy: the same parsing the add page's forms use.
type Kind interface {
	ParseDetails(form url.Values) (json.RawMessage, error)
	ParseCopy(item catalog.Item, form url.Values) (json.RawMessage, error)
}

// Entry is a queued line and what became of it.
type Entry struct {
	ID          int64
	HouseholdID int64
	Kind        string
	Line
	Format string
	Ripped bool
	State  string
	Reason string         // why there's no match, or a note on the match
	Match  *catalog.Match // the proposed match, if any
	ItemID *int64
}

// Config is everything an Importer needs. Lookups name the kinds that can
// be imported; each needs a Kind in Kinds too.
type Config struct {
	DB      *sql.DB
	Catalog *catalog.Service
	Kinds   map[string]Kind
	Lookups map[string]catalog.Lookup
	Logger  *slog.Logger
	Now     func() time.Time // time.Now when nil
}

// Importer holds the import queue and matches it in the background.
type Importer struct {
	cfg  Config
	wake map[string]chan struct{}
}

// New builds an Importer. Call Run to start matching.
func New(cfg Config) *Importer {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	im := &Importer{cfg: cfg, wake: make(map[string]chan struct{})}
	for kind := range cfg.Lookups {
		im.wake[kind] = make(chan struct{}, 1)
	}
	return im
}

// Lookup returns the lookup a kind is imported with; ok is false when the
// kind can't be imported.
func (im *Importer) Lookup(kind string) (l catalog.Lookup, ok bool) {
	l, ok = im.cfg.Lookups[kind]
	return l, ok
}

// Add queues lines for household, each to become a copy in format with
// ripped. Lines already queued are skipped; added counts the rest.
func (im *Importer) Add(ctx context.Context, householdID int64, kind, format string, ripped bool, lines []Line) (added int, err error) {
	if _, ok := im.cfg.Lookups[kind]; !ok {
		return 0, &catalog.ValidationError{Field: "kind", Message: "that kind can't be imported"}
	}
	q := db.New(im.cfg.DB)
	for _, l := range lines {
		n, err := q.AddImportLine(ctx, db.AddImportLineParams{
			HouseholdID: householdID, Kind: kind, Year: l.Year, Artist: l.Artist,
			Title: l.Title, DedupKey: dedupKey(l), Format: format, Ripped: ripped,
		})
		if err != nil {
			return added, fmt.Errorf("add import line: %w", err)
		}
		added += int(n)
	}
	select {
	case im.wake[kind] <- struct{}{}:
	default:
	}
	return added, nil
}

// Entries lists every queued line, oldest first.
func (im *Importer) Entries(ctx context.Context) ([]Entry, error) {
	rows, err := db.New(im.cfg.DB).ListImportLines(ctx)
	if err != nil {
		return nil, fmt.Errorf("list import lines: %w", err)
	}
	out := make([]Entry, len(rows))
	for i, r := range rows {
		out[i] = entryFromRow(r)
	}
	return out, nil
}

// Entry gets one queued line.
func (im *Importer) Entry(ctx context.Context, id int64) (Entry, error) {
	row, err := db.New(im.cfg.DB).GetImportLine(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Entry{}, catalog.ErrNotFound
	}
	if err != nil {
		return Entry{}, fmt.Errorf("get import line: %w", err)
	}
	return entryFromRow(row), nil
}

// Confirm adds e as m: a new item from m's values with e's copy, or e's
// copy on the item already holding m. When e's household already has a
// copy there, nothing is added and e is marked had.
func (im *Importer) Confirm(ctx context.Context, e Entry, m catalog.Match) (Entry, error) {
	state, itemID, err := im.add(ctx, e, m)
	if err != nil {
		return e, err
	}
	e.State, e.Reason, e.Match, e.ItemID = state, "", &m, &itemID
	return e, im.save(ctx, e, 0, time.Time{})
}

// Existing returns the item already holding e's proposed match, and
// whether e's household has a copy there. ok is false when no item does.
func (im *Importer) Existing(ctx context.Context, e Entry) (item catalog.Item, hasCopy, ok bool, err error) {
	if e.Match == nil {
		return catalog.Item{}, false, false, nil
	}
	item, err = im.cfg.Catalog.ItemByExternalID(ctx, e.Match.Provider, e.Match.ID)
	if errors.Is(err, catalog.ErrNotFound) {
		return catalog.Item{}, false, false, nil
	}
	if err != nil {
		return catalog.Item{}, false, false, err
	}
	view, err := im.cfg.Catalog.GetItem(ctx, item.ID)
	if err != nil {
		return catalog.Item{}, false, false, err
	}
	for _, c := range view.Copies {
		if c.HouseholdID == e.HouseholdID {
			return item, true, true, nil
		}
	}
	return item, false, true, nil
}

// ClearFinished removes added and already-had lines, returning how many.
// Their items stay in the catalog.
func (im *Importer) ClearFinished(ctx context.Context) (int, error) {
	n, err := db.New(im.cfg.DB).DeleteImportLinesInStates(ctx, []string{StateAdded, StateHad})
	if err != nil {
		return 0, fmt.Errorf("clear finished import lines: %w", err)
	}
	return int(n), nil
}

// Clear removes every line, returning how many. Items already added stay
// in the catalog.
func (im *Importer) Clear(ctx context.Context) (int, error) {
	n, err := db.New(im.cfg.DB).DeleteAllImportLines(ctx)
	if err != nil {
		return 0, fmt.Errorf("clear import lines: %w", err)
	}
	return int(n), nil
}

// NoMatch moves e to the no-match list with reason, clearing any
// proposal.
func (im *Importer) NoMatch(ctx context.Context, e Entry, reason string) error {
	e.State, e.Reason, e.Match = StateNoMatch, reason, nil
	return im.save(ctx, e, 0, time.Time{})
}

// Skip marks e skipped.
func (im *Importer) Skip(ctx context.Context, e Entry) error {
	e.State = StateSkipped
	return im.save(ctx, e, 0, time.Time{})
}

// MarkAdded records that e was added by hand as itemID.
func (im *Importer) MarkAdded(ctx context.Context, e Entry, itemID int64) error {
	e.State, e.Reason, e.ItemID = StateAdded, "", &itemID
	return im.save(ctx, e, 0, time.Time{})
}

// add saves m as an item with e's copy, or adds e's copy to the item
// already holding m. It reports StateHad without adding when e's
// household already has a copy there.
func (im *Importer) add(ctx context.Context, e Entry, m catalog.Match) (string, int64, error) {
	kind, ok := im.cfg.Kinds[e.Kind]
	if !ok {
		return "", 0, fmt.Errorf("import kind %q has no form", e.Kind)
	}
	values := url.Values{}
	if e.Ripped {
		values.Set("ripped", "on")
	}
	copyDetails, err := kind.ParseCopy(catalog.Item{Kind: e.Kind}, values)
	if err != nil {
		return "", 0, err
	}
	copyIn := catalog.CopyInput{HouseholdID: e.HouseholdID, Format: e.Format, Details: copyDetails}

	existing, err := im.cfg.Catalog.ItemByExternalID(ctx, m.Provider, m.ID)
	switch {
	case err == nil:
		view, err := im.cfg.Catalog.GetItem(ctx, existing.ID)
		if err != nil {
			return "", 0, err
		}
		for _, c := range view.Copies {
			if c.HouseholdID == e.HouseholdID {
				return StateHad, existing.ID, nil
			}
		}
		if _, err := im.cfg.Catalog.AddCopy(ctx, existing.ID, copyIn); err != nil {
			return "", 0, err
		}
		return StateAdded, existing.ID, nil
	case !errors.Is(err, catalog.ErrNotFound):
		return "", 0, err
	}

	details, err := kind.ParseDetails(m.Values)
	if err != nil {
		return "", 0, err
	}
	var year *int64
	if y, err := strconv.ParseInt(m.Values.Get("year"), 10, 64); err == nil {
		year = &y
	}
	item, err := im.cfg.Catalog.CreateItem(ctx, catalog.ItemInput{
		Kind: e.Kind, Title: m.Values.Get("title"), Year: year, Details: details,
		External: &catalog.ExternalRef{Provider: m.Provider, ID: m.ID},
	}, []catalog.CopyInput{copyIn}, nil)
	if err != nil {
		return "", 0, err
	}
	return StateAdded, item.ID, nil
}

// save writes e's state, with the attempts so far and when it's next due.
func (im *Importer) save(ctx context.Context, e Entry, attempts int64, dueAt time.Time) error {
	var due int64
	if !dueAt.IsZero() {
		due = dueAt.Unix()
	}
	params := db.UpdateImportLineParams{
		State: e.State, Reason: e.Reason, Attempts: attempts, DueAt: due, ItemID: e.ItemID, ID: e.ID,
	}
	if m := e.Match; m != nil {
		params.MatchProvider, params.MatchID, params.MatchValues = m.Provider, m.ID, m.Values.Encode()
	}
	err := db.New(im.cfg.DB).UpdateImportLine(ctx, params)
	if err != nil {
		return fmt.Errorf("update import line: %w", err)
	}
	return nil
}

func entryFromRow(r db.ImportLine) Entry {
	e := Entry{
		ID: r.ID, HouseholdID: r.HouseholdID, Kind: r.Kind,
		Line:   Line{Year: r.Year, Artist: r.Artist, Title: r.Title},
		Format: r.Format, Ripped: r.Ripped, State: r.State, Reason: r.Reason, ItemID: r.ItemID,
	}
	if r.MatchProvider != "" {
		// Values were written by Encode, so they parse.
		values, _ := url.ParseQuery(r.MatchValues)
		e.Match = &catalog.Match{
			Provider: r.MatchProvider, ID: r.MatchID, Title: values.Get("title"), Values: values,
		}
	}
	return e
}
