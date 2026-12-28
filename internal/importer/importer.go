package importer

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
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

// ErrFinished means a line was already added, or its household already had
// it, so adding it again would make a duplicate.
var ErrFinished = errors.New("import line is already finished")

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

func (e Entry) finished() bool {
	return e.State == StateAdded || e.State == StateHad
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

// Entries lists a household's queued lines, oldest first.
func (im *Importer) Entries(ctx context.Context, householdID int64) ([]Entry, error) {
	rows, err := db.New(im.cfg.DB).ListImportLines(ctx, householdID)
	if err != nil {
		return nil, fmt.Errorf("list import lines: %w", err)
	}
	return entriesFromRows(rows), nil
}

// ProposedIDs filters the selection to the given household's proposals.
func (im *Importer) ProposedIDs(ctx context.Context, householdID int64, ids []int64) ([]int64, error) {
	var own []int64
	q := db.New(im.cfg.DB)
	// Bound SQL parameters even for a submission larger than the page shows.
	for batch := range slices.Chunk(ids, 500) {
		selected, err := q.ListProposedImportIDs(ctx, db.ListProposedImportIDsParams{
			HouseholdID: householdID, Ids: batch,
		})
		if err != nil {
			return nil, fmt.Errorf("list import proposals: %w", err)
		}
		own = append(own, selected...)
	}
	return own, nil
}

// Entry gets one queued line from the given household.
func (im *Importer) Entry(ctx context.Context, householdID, id int64) (Entry, error) {
	return getEntry(ctx, db.New(im.cfg.DB), householdID, id)
}

func getEntry(ctx context.Context, q *db.Queries, householdID, id int64) (Entry, error) {
	row, err := q.GetImportLine(ctx, db.GetImportLineParams{ID: id, HouseholdID: householdID})
	if errors.Is(err, sql.ErrNoRows) {
		return Entry{}, catalog.ErrNotFound
	}
	if err != nil {
		return Entry{}, fmt.Errorf("get import line: %w", err)
	}
	return entryFromRow(row), nil
}

// Confirm adds a household's copy to the matched title, creating it if needed.
// With a nil match, it uses the line's current proposal. If the household
// already has a copy, it only marks the line as had.
func (im *Importer) Confirm(ctx context.Context, householdID, id int64, match *catalog.Match) (Entry, error) {
	var saved Entry
	err := im.editEntry(ctx, householdID, id, func(q *db.Queries, svc *catalog.Service, e Entry) error {
		if e.finished() {
			return ErrFinished
		}
		if match == nil {
			if e.State != StateProposed || e.Match == nil {
				return catalog.ErrNotFound
			}
			match = e.Match
		}
		state, itemID, err := im.add(ctx, svc, e, *match)
		if err != nil {
			return err
		}
		previous := e.State
		e.State, e.Reason, e.Match, e.ItemID = state, "", match, &itemID
		saved = e
		return save(ctx, q, e, previous, 0, time.Time{})
	})
	return saved, err
}

// AddManual adds a title with its copies, or puts the copies on the title
// already holding its match, and records the imported line in one
// transaction.
func (im *Importer) AddManual(ctx context.Context, householdID, id int64, in catalog.ItemInput, copies []catalog.CopyInput) error {
	return im.editEntry(ctx, householdID, id, func(q *db.Queries, svc *catalog.Service, e Entry) error {
		if e.finished() {
			return ErrFinished
		}
		if in.Kind != e.Kind {
			return catalog.ErrNotFound
		}
		inputs := slices.Clone(copies)
		for i := range inputs {
			inputs[i].HouseholdID = householdID
		}
		item, err := svc.CreateItem(ctx, in, inputs, nil)
		if err != nil {
			return err
		}
		previous := e.State
		e.State, e.Reason, e.ItemID = StateAdded, "", &item.ID
		return save(ctx, q, e, previous, 0, time.Time{})
	})
}

// editEntry checks the household within the transaction that changes the
// queue and catalog, so a concurrent clear can't invalidate the check.
func (im *Importer) editEntry(ctx context.Context, householdID, id int64, edit func(*db.Queries, *catalog.Service, Entry) error) error {
	tx, err := im.cfg.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin import transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	q := db.New(tx)
	e, err := getEntry(ctx, q, householdID, id)
	if err != nil {
		return err
	}
	if err := edit(q, im.cfg.Catalog.WithTx(tx), e); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit import transaction: %w", err)
	}
	return nil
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
func (im *Importer) ClearFinished(ctx context.Context, householdID int64) (int, error) {
	n, err := db.New(im.cfg.DB).DeleteImportLinesInStates(ctx, db.DeleteImportLinesInStatesParams{
		HouseholdID: householdID, States: []string{StateAdded, StateHad},
	})
	if err != nil {
		return 0, fmt.Errorf("clear finished import lines: %w", err)
	}
	return int(n), nil
}

// Clear removes all of a household's lines. Items stay in the catalog.
func (im *Importer) Clear(ctx context.Context, householdID int64) (int, error) {
	n, err := db.New(im.cfg.DB).DeleteImportLines(ctx, householdID)
	if err != nil {
		return 0, fmt.Errorf("clear import lines: %w", err)
	}
	return int(n), nil
}

// NoMatch moves a failed proposal to the no-match list if it is still pending
// confirmation.
func (im *Importer) NoMatch(ctx context.Context, householdID, id int64, reason string) error {
	q := db.New(im.cfg.DB)
	e, err := getEntry(ctx, q, householdID, id)
	if err != nil {
		return err
	}
	if e.State != StateProposed {
		return catalog.ErrNotFound
	}
	e.State, e.Reason, e.Match = StateNoMatch, reason, nil
	return save(ctx, q, e, StateProposed, 0, time.Time{})
}

// Skip marks a household's line skipped.
func (im *Importer) Skip(ctx context.Context, householdID, id int64) error {
	return im.editEntry(ctx, householdID, id, func(q *db.Queries, _ *catalog.Service, e Entry) error {
		previous := e.State
		e.State = StateSkipped
		return save(ctx, q, e, previous, 0, time.Time{})
	})
}

// add saves m as an item with e's copy, or adds e's copy to the item
// already holding m. It reports StateHad without adding when e's
// household already has a copy there.
func (im *Importer) add(ctx context.Context, svc *catalog.Service, e Entry, m catalog.Match) (string, int64, error) {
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

	existing, err := svc.ItemByExternalID(ctx, m.Provider, m.ID)
	switch {
	case err == nil:
		view, err := svc.GetItem(ctx, existing.ID)
		if err != nil {
			return "", 0, err
		}
		for _, c := range view.Copies {
			if c.HouseholdID == e.HouseholdID {
				return StateHad, existing.ID, nil
			}
		}
		if _, err := svc.AddCopy(ctx, existing.ID, copyIn); err != nil {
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
	item, err := svc.CreateItem(ctx, catalog.ItemInput{
		Kind: e.Kind, Title: m.Values.Get("title"), Year: year, Details: details,
		External: &catalog.ExternalRef{Provider: m.Provider, ID: m.ID},
	}, []catalog.CopyInput{copyIn}, nil)
	if err != nil {
		return "", 0, err
	}
	return StateAdded, item.ID, nil
}

// save writes e's state if the line still has the previous state.
func save(ctx context.Context, q *db.Queries, e Entry, previous string, attempts int64, dueAt time.Time) error {
	var due int64
	if !dueAt.IsZero() {
		due = dueAt.Unix()
	}
	params := db.UpdateImportLineParams{
		State: e.State, Reason: e.Reason, Attempts: attempts, DueAt: due, ItemID: e.ItemID,
		ID: e.ID, HouseholdID: e.HouseholdID, PreviousState: previous,
	}
	if m := e.Match; m != nil {
		params.MatchProvider, params.MatchID, params.MatchValues = m.Provider, m.ID, m.Values.Encode()
	}
	n, err := q.UpdateImportLine(ctx, params)
	if err != nil {
		return fmt.Errorf("update import line: %w", err)
	}
	if n == 0 {
		return catalog.ErrNotFound
	}
	return nil
}

func entriesFromRows(rows []db.ImportLine) []Entry {
	out := make([]Entry, len(rows))
	for i, row := range rows {
		out[i] = entryFromRow(row)
	}
	return out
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
