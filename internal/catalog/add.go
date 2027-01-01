package catalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/belak/magpie/internal/store/db"
)

// AddAs is whether an Add is of something owned or something wanted.
type AddAs int

const (
	AddCopy AddAs = iota + 1
	AddWish
)

// AddInput is a copy or wish to add, or one for each of Seasons.
type AddInput struct {
	Key          string // adding again with the same key does nothing; "" always adds
	As           AddAs
	ItemID       int64     // the item to add to, or 0 for the one Item describes
	Item         ItemInput // if its match is in the collection already, that item is used as it is
	Format       string
	Note         string
	Seasons      []int // for a kind with seasons
	SeparateFrom int64 // a DuplicateError's item that this really isn't
}

// Receipt is what an Add did, for confirming or undoing it. It lasts an hour,
// or until a restart, and only the user who made it can use it.
type Receipt struct {
	Key        string // made up if Input has none
	Input      AddInput
	Saved      Saved
	KeptWishes bool // the wishes it cleared were put back
	Undone     bool
}

// DuplicateError is returned when a title without a match is probably Item.
type DuplicateError struct{ Item Item }

func (e *DuplicateError) Error() string {
	return fmt.Sprintf("%q is already in the collection", e.Item.Title)
}

// errCallersTx is returned by the methods that change receipts, which would
// outlive a rollback.
var errCallersTx = errors.New("adding with a receipt can't use a caller's transaction")

// inCallersTx reports whether the service came from WithTx.
func (s *Service) inCallersTx() bool {
	_, ok := s.db.(*sql.Tx)
	return ok
}

// Add adds a copy or wish, creating its item if needed. See Save for what
// happens to wishes, and for adding in a transaction: Add, UndoAdd, and
// KeepWishes fail on a Service from WithTx.
func (s *Service) Add(ctx context.Context, in AddInput) (Receipt, error) {
	if s.inCallersTx() {
		return Receipt{}, errCallersTx
	}
	return s.receipts.add(s.viewer, in, func() (Saved, error) {
		var saved Saved
		err := s.tx(ctx, func(tx *sql.Tx, q *db.Queries) error {
			t := s.WithTx(tx)
			save, err := t.planAdd(ctx, q, in)
			if err != nil {
				return err
			}
			saved, err = t.Save(ctx, save)
			return err
		})
		return saved, err
	})
}

// planAdd checks in and works out what to save for it.
func (s *Service) planAdd(ctx context.Context, q *db.Queries, in AddInput) (SaveInput, error) {
	view, kind, err := s.addTo(ctx, q, in)
	if err != nil {
		return SaveInput{}, err
	}
	seasons := []int{0}
	if kind.Seasonal() {
		seasons = slices.Compact(slices.Sorted(slices.Values(in.Seasons)))
		if err := CheckSeasons(kind, view, seasons); err != nil {
			return SaveInput{}, err
		}
	}
	if view.Item.ID == 0 && !in.Item.External.valid() {
		dup, err := s.duplicate(ctx, kind, view.Item)
		if err != nil {
			return SaveInput{}, err
		}
		if dup != nil && dup.ID != in.SeparateFrom {
			return SaveInput{}, &DuplicateError{Item: *dup}
		}
	}

	out := SaveInput{ItemID: view.Item.ID, Item: in.Item}
	switch in.As {
	case AddCopy:
		for _, n := range seasons {
			details, err := kind.CopyDetails(n, false)
			if err != nil {
				return SaveInput{}, err
			}
			out.Copies = append(out.Copies, CopyInput{Format: in.Format, Notes: in.Note, Details: details})
		}
	case AddWish:
		if kind.Seasonal() && len(seasons) == len(viewSeasons(kind, view)) {
			seasons = []int{0} // the whole show
		}
		for _, n := range seasons {
			details, err := kind.WantDetails(n)
			if err != nil {
				return SaveInput{}, err
			}
			out.Wants = append(out.Wants, WantInput{Format: in.Format, Note: in.Note, Details: details})
		}
	default:
		return SaveInput{}, fmt.Errorf("add as %d: neither a copy nor a wish", in.As)
	}
	return out, nil
}

// addTo finds the item in is for. A new one has no ID yet.
func (s *Service) addTo(ctx context.Context, q *db.Queries, in AddInput) (ItemView, Kind, error) {
	id := in.ItemID
	if id != 0 {
		if _, err := s.editableItem(ctx, q, id); err != nil {
			return ItemView{}, nil, err
		}
	} else {
		if err := s.editable(ctx, q, in.Item.CollectionID); err != nil {
			return ItemView{}, nil, err
		}
		item, _, err := findExternal(ctx, q, in.Item.CollectionID, in.Item.External)
		if err != nil {
			return ItemView{}, nil, err
		}
		id = item.ID
	}

	var view ItemView
	if id != 0 {
		var err error
		if view, err = s.GetItem(ctx, id); err != nil {
			return ItemView{}, nil, err
		}
	} else {
		collection, err := s.collection(ctx, q, in.Item.CollectionID)
		if err != nil {
			return ItemView{}, nil, err
		}
		view = ItemView{Collection: collection, Item: Item{
			CollectionID: collection.ID, Kind: collection.Kind,
			Title: in.Item.Title, Year: in.Item.Year, Details: in.Item.Details,
		}}
	}
	kind, err := s.kind(view.Item.Kind)
	return view, kind, err
}

// duplicate finds an item that a title entered by hand probably is: the same
// title in the collection, with nothing to tell them apart.
func (s *Service) duplicate(ctx context.Context, kind Kind, item Item) (*Item, error) {
	views, err := s.Search(ctx, SearchQuery{Text: item.Title, CollectionID: item.CollectionID})
	if err != nil {
		return nil, err
	}
	byline := kind.Byline(item.Details)
	for _, v := range views {
		other := kind.Byline(v.Item.Details)
		if !v.Exact ||
			(item.Year != nil && v.Item.Year != nil && *item.Year != *v.Item.Year) ||
			(byline != "" && other != "" && !strings.EqualFold(byline, other)) {
			continue
		}
		return &v.Item, nil
	}
	return nil, nil
}

// CheckSeasons reports a problem with the seasons chosen for an item, which
// may not be saved yet.
func CheckSeasons(kind Kind, view ItemView, seasons []int) error {
	if !kind.Seasonal() {
		return nil
	}
	known := viewSeasons(kind, view)
	if known == nil {
		return &ValidationError{Field: "details", Message: "Enter the number of seasons."}
	}
	if len(seasons) == 0 {
		return &ValidationError{Field: "seasons", Message: "Pick a season first."}
	}
	for _, n := range seasons {
		if !slices.Contains(known, n) {
			return &ValidationError{Field: "seasons", Message: fmt.Sprintf("Season %d isn't one of this show's seasons.", n)}
		}
	}
	return nil
}

// viewSeasons lists the seasons an item's details give it, and any others it
// has copies or wishes of. It's nil when the details give none.
func viewSeasons(kind Kind, view ItemView) []int {
	if Seasons(kind, view.Item) == nil {
		return nil
	}
	var seasons []int
	for _, g := range kind.Groups(view.Item, view.Copies, view.Wants) {
		if g.Season > 0 {
			seasons = append(seasons, g.Season)
		}
	}
	return seasons
}

// Receipt returns the user's receipt for an Add, even an undone one.
func (s *Service) Receipt(key string) (Receipt, bool) {
	return s.receipts.find(s.viewer, key)
}

// UndoAdd reverses an Add. It returns ErrNotFound when the user has no
// receipt for it, or it's undone already.
func (s *Service) UndoAdd(ctx context.Context, key string) (Receipt, error) {
	if s.inCallersTx() {
		return Receipt{}, errCallersTx
	}
	return s.receipts.update(s.viewer, key, func(r *Receipt) error {
		r.Undone = true
		return s.Undo(ctx, r.Saved)
	})
}

// KeepWishes puts back the wishes an Add cleared. It returns ErrNotFound
// like UndoAdd.
func (s *Service) KeepWishes(ctx context.Context, key string) (Receipt, error) {
	if s.inCallersTx() {
		return Receipt{}, errCallersTx
	}
	return s.receipts.update(s.viewer, key, func(r *Receipt) error {
		if len(r.Saved.Cleared) == 0 {
			return nil
		}
		in := SaveInput{ItemID: r.Saved.Item.ID}
		for _, w := range r.Saved.Cleared {
			in.Wants = append(in.Wants, w.Input())
		}
		if _, err := s.Save(ctx, in); err != nil {
			return err
		}
		r.Saved.Cleared, r.KeptWishes = nil, true
		return nil
	})
}

// SaveInput is copies and wishlist entries to add to an item: the one with
// ItemID, or the one Item describes when that's 0.
type SaveInput struct {
	ItemID int64
	Item   ItemInput
	Copies []CopyInput
	Wants  []WantInput
}

// Saved is what a Save changed.
type Saved struct {
	Item    Item
	Created bool // Item is new
	Copies  []Copy
	Wants   []Want // without entries it already had
	Cleared []Want // removed because a copy fulfilled them
}

// Save adds copies and wishlist entries in one transaction, creating the
// item if needed. If an item in the collection already holds
// in.Item.External, they go there instead, and that item isn't changed. Each
// copy clears the item's wishes that it fulfills, but not ones saved with it.
func (s *Service) Save(ctx context.Context, in SaveInput) (Saved, error) {
	var out Saved
	err := s.tx(ctx, func(tx *sql.Tx, q *db.Queries) error {
		var err error
		if out.Item, out.Created, err = s.saveItem(ctx, tx, q, in); err != nil {
			return err
		}
		// Copies and wants follow the rules of the item they join.
		kind, err := s.kind(out.Item.Kind)
		if err != nil {
			return err
		}
		for _, c := range in.Copies {
			added, err := s.addCopy(ctx, q, kind, out.Item.ID, c)
			if err != nil {
				return err
			}
			cleared, err := clearWants(ctx, q, kind, out.Item, added)
			if err != nil {
				return err
			}
			out.Copies = append(out.Copies, added)
			out.Cleared = append(out.Cleared, cleared...)
		}
		for _, w := range in.Wants {
			want, added, err := s.addWant(ctx, q, kind, out.Item.ID, w)
			if err != nil {
				return err
			}
			if added {
				out.Wants = append(out.Wants, want)
			}
		}
		return nil
	})
	if err != nil {
		return Saved{}, err
	}
	return out, nil
}

// saveItem finds or creates the item in is for.
func (s *Service) saveItem(ctx context.Context, tx *sql.Tx, q *db.Queries, in SaveInput) (item Item, created bool, err error) {
	if in.ItemID != 0 {
		row, err := s.editableItem(ctx, q, in.ItemID)
		if err != nil {
			return Item{}, false, err
		}
		return itemFromRow(row), false, nil
	}
	if err := s.editable(ctx, q, in.Item.CollectionID); err != nil {
		return Item{}, false, err
	}
	collection, err := s.collection(ctx, q, in.Item.CollectionID)
	if err != nil {
		return Item{}, false, err
	}
	kind, err := s.kind(collection.Kind)
	if err != nil {
		return Item{}, false, err
	}
	params, err := itemParams(kind, in.Item)
	if err != nil {
		return Item{}, false, err
	}
	item, found, err := findExternal(ctx, q, collection.ID, in.Item.External)
	if err != nil || found {
		return item, false, err
	}
	item, err = s.insertItem(ctx, tx, q, kind, params)
	return item, true, err
}

// clearWants removes the wishes that added fulfills and returns them.
func clearWants(ctx context.Context, q *db.Queries, kind Kind, item Item, added Copy) ([]Want, error) {
	wants, err := q.ListWantsForItem(ctx, item.ID)
	if err != nil {
		return nil, fmt.Errorf("list wants: %w", err)
	}
	copies, err := q.ListCopiesForItem(ctx, item.ID)
	if err != nil {
		return nil, fmt.Errorf("list copies: %w", err)
	}
	owned := make([]Copy, len(copies))
	for i, c := range copies {
		owned[i] = copyFromRow(c)
	}
	var cleared []Want
	for _, row := range wants {
		w := wantFromRow(row)
		if !kind.Fulfills(item, w, added, owned) {
			continue
		}
		if _, err := q.DeleteWant(ctx, w.ID); err != nil {
			return nil, fmt.Errorf("clear want: %w", err)
		}
		cleared = append(cleared, w)
	}
	return cleared, nil
}

// Undo reverses a Save: its copies and wants go, and the wishes it cleared
// come back. An item it created goes too, unless it has another copy or wish
// by now.
func (s *Service) Undo(ctx context.Context, saved Saved) error {
	return s.tx(ctx, func(tx *sql.Tx, q *db.Queries) error {
		itemID := saved.Item.ID
		row, err := s.editableItem(ctx, q, itemID)
		if err != nil {
			return err
		}
		kind, err := s.kind(row.Kind)
		if err != nil {
			return err
		}
		for _, c := range saved.Copies {
			if _, err := q.DeleteCopy(ctx, c.ID); err != nil {
				return fmt.Errorf("undo copy: %w", err)
			}
		}
		for _, w := range saved.Wants {
			if _, err := q.DeleteWant(ctx, w.ID); err != nil {
				return fmt.Errorf("undo want: %w", err)
			}
		}
		for _, w := range saved.Cleared {
			if _, _, err := s.addWant(ctx, q, kind, itemID, w.Input()); err != nil {
				return err
			}
		}
		if !saved.Created {
			return nil
		}
		if err := deleteUnusedItem(ctx, tx, q, itemID); !errors.Is(err, ErrInUse) {
			return err
		}
		return nil
	})
}

// FormatSource is why StartFormat chose a format.
type FormatSource int

const (
	FormatUnset FormatSource = iota
	FormatWished
	FormatSameShow
	FormatLastUsed
)

// StartFormat is the most likely format for a new copy or wish: the one
// wished for on the item, else its newest copy's of a show with seasons, else
// the last used in the collection. itemID is 0 for a new item.
func (s *Service) StartFormat(ctx context.Context, collectionID, itemID int64) (string, FormatSource, error) {
	q := db.New(s.db)
	collection, err := s.collection(ctx, q, collectionID)
	if err != nil {
		return "", FormatUnset, err
	}
	if itemID != 0 {
		wants, err := q.ListWantsForItem(ctx, itemID)
		if err != nil {
			return "", FormatUnset, fmt.Errorf("list wants: %w", err)
		}
		for _, w := range slices.Backward(wants) {
			if w.Format != "" {
				return w.Format, FormatWished, nil
			}
		}
	}
	if k, err := s.kind(collection.Kind); err != nil {
		return "", FormatUnset, err
	} else if itemID != 0 && k.Seasonal() {
		copies, err := q.ListCopiesForItem(ctx, itemID)
		if err != nil {
			return "", FormatUnset, fmt.Errorf("list copies: %w", err)
		}
		for _, c := range slices.Backward(copies) {
			if c.Format != nil && *c.Format != "" {
				return *c.Format, FormatSameShow, nil
			}
		}
	}
	format, err := q.LastFormat(ctx, collectionID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", FormatUnset, fmt.Errorf("last format: %w", err)
	}
	if format == "" {
		return "", FormatUnset, nil
	}
	return format, FormatLastUsed, nil
}
