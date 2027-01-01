package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/belak/magpie/internal/store"
	"github.com/belak/magpie/internal/store/db"
)

// Service reads and writes the catalog, validating kind data through the
// registry.
type Service struct {
	db     db.DBTX
	kinds  *Registry
	viewer *int64 // the user to act as; nil has no limits
}

// NewService builds a Service over an opened, migrated database.
func NewService(database *sql.DB, kinds *Registry) *Service {
	return &Service{db: database, kinds: kinds}
}

// WithTx uses the caller's transaction for catalog reads and writes.
func (s *Service) WithTx(tx *sql.Tx) *Service {
	return &Service{db: tx, kinds: s.kinds, viewer: s.viewer}
}

// ItemInput is what a person edits on an item.
type ItemInput struct {
	CollectionID int64 // used only on create
	Title        string
	SortTitle    string // "" means derive from Title
	Year         *int64
	Notes        string
	Details      json.RawMessage
	External     *ExternalRef // stored on create, ignored on update
	// Relink replaces the item's match at its provider on update, or removes
	// it when the ID is empty. nil leaves it alone; create ignores it.
	Relink *ExternalRef
}

// CopyInput is what a person edits on a copy.
type CopyInput struct {
	Format  string
	Notes   string
	Details json.RawMessage
}

// WantInput is what a person edits on a want.
type WantInput struct {
	Format  string
	Note    string
	Details json.RawMessage
}

// SearchQuery filters Search. Zero values mean no filter.
type SearchQuery struct {
	Text         string
	CollectionID int64  // 0 for any
	Mine         bool   // only collections the user is a member of
	Show         string // "", ShowWishlist, ShowOwned, ShowUnowned, or ShowUpgrade
	Hidden       bool   // match Text among what the other filters leave out
	Limit        int    // 0 means no limit
}

// SearchQuery.Show values: what an item must have.
const (
	ShowWishlist = store.ShowWishlist // a wishlist entry
	ShowOwned    = store.ShowOwned    // at least one copy
	ShowUnowned  = store.ShowUnowned  // no copy
	ShowUpgrade  = store.ShowUpgrade  // only copies worth upgrading
)

// EnsureUser returns the user for an OIDC subject, creating it on first
// sight and refreshing email and name otherwise.
func (s *Service) EnsureUser(ctx context.Context, subject, email, name string) (User, error) {
	row, err := db.New(s.db).UpsertUser(ctx, db.UpsertUserParams{Subject: subject, Email: email, Name: name})
	if err != nil {
		return User{}, fmt.Errorf("ensure user: %w", err)
	}
	return userFromRow(row), nil
}

// Users lists local users by user ID.
func (s *Service) Users(ctx context.Context) ([]User, error) {
	rows, err := db.New(s.db).ListUsers(ctx)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	out := make([]User, len(rows))
	for i, row := range rows {
		out[i] = userFromRow(row)
	}
	return out, nil
}

func userFromRow(row db.User) User {
	return User{
		ID: row.ID, Subject: row.Subject, Email: row.Email, Name: row.Name,
	}
}

// CreateItem adds an item, optionally with copies and wishlist entries. See
// Save.
func (s *Service) CreateItem(ctx context.Context, in ItemInput, copies []CopyInput, wants []WantInput) (Item, error) {
	saved, err := s.Save(ctx, SaveInput{Item: in, Copies: copies, Wants: wants})
	return saved.Item, err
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

// findExternal finds the item in a collection holding ref, if there is one.
func findExternal(ctx context.Context, q *db.Queries, collectionID int64, ref *ExternalRef) (Item, bool, error) {
	if !ref.valid() {
		return Item{}, false, nil
	}
	row, err := q.ItemByExternalID(ctx, db.ItemByExternalIDParams{
		CollectionID: collectionID, Provider: ref.Provider, ExternalID: ref.ID,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return Item{}, false, nil
	}
	if err != nil {
		return Item{}, false, fmt.Errorf("item by external id: %w", err)
	}
	return itemFromRow(row), true, nil
}

// insertItem saves a new item with its external ID and search text. in has
// been through itemParams.
func (s *Service) insertItem(ctx context.Context, tx *sql.Tx, q *db.Queries, kind Kind, in ItemInput) (Item, error) {
	row, err := q.CreateItem(ctx, db.CreateItemParams{
		CollectionID: in.CollectionID, Kind: kind.Name(), Title: in.Title, SortTitle: in.SortTitle,
		Year: in.Year, Notes: in.Notes, Details: string(in.Details),
	})
	if err != nil {
		return Item{}, fmt.Errorf("create item: %w", err)
	}
	item := itemFromRow(row)
	if ref := in.External; ref.valid() {
		if err := q.AddExternalID(ctx, db.AddExternalIDParams{
			ItemID: item.ID, CollectionID: item.CollectionID, Provider: ref.Provider, ExternalID: ref.ID,
		}); err != nil {
			return Item{}, fmt.Errorf("add external id: %w", err)
		}
	}
	return item, s.index(ctx, tx, kind, item)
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

// UpdateItem changes an item's fields, but not its collection.
func (s *Service) UpdateItem(ctx context.Context, id int64, in ItemInput) (Item, error) {
	var item Item
	err := s.tx(ctx, func(tx *sql.Tx, q *db.Queries) error {
		existing, err := s.editableItem(ctx, q, id)
		if err != nil {
			return err
		}
		kind, err := s.kind(existing.Kind)
		if err != nil {
			return err
		}
		params, err := itemParams(kind, in)
		if err != nil {
			return err
		}

		row, err := q.UpdateItem(ctx, db.UpdateItemParams{
			Title: params.Title, SortTitle: params.SortTitle, Year: params.Year,
			Notes: params.Notes, Details: string(params.Details), ID: id,
		})
		if err != nil {
			return fmt.Errorf("update item: %w", err)
		}
		item = itemFromRow(row)
		if in.Relink != nil {
			if err := relink(ctx, q, item, *in.Relink); err != nil {
				return err
			}
		}
		return s.index(ctx, tx, kind, item)
	})
	return item, err
}

// relink replaces an item's match at ref's provider, or removes it when the
// ID is empty. A match belongs to one item in a collection, so another item's is
// refused.
func relink(ctx context.Context, q *db.Queries, item Item, ref ExternalRef) error {
	holder, found, err := findExternal(ctx, q, item.CollectionID, &ref)
	if err != nil {
		return err
	}
	if found && holder.ID != item.ID {
		return &ValidationError{Field: "link", Message: holder.Title + " already has this link."}
	}
	if err := q.DeleteExternalIDs(ctx, db.DeleteExternalIDsParams{ItemID: item.ID, Provider: ref.Provider}); err != nil {
		return fmt.Errorf("delete external ids: %w", err)
	}
	if !ref.valid() {
		return nil
	}
	if err := q.AddExternalID(ctx, db.AddExternalIDParams{
		ItemID: item.ID, CollectionID: item.CollectionID, Provider: ref.Provider, ExternalID: ref.ID,
	}); err != nil {
		return fmt.Errorf("add external id: %w", err)
	}
	return nil
}

// DeleteUnusedItem removes an item, or returns ErrInUse if it has a
// copy or a wish.
func (s *Service) DeleteUnusedItem(ctx context.Context, id int64) error {
	return s.tx(ctx, func(tx *sql.Tx, q *db.Queries) error {
		if _, err := s.editableItem(ctx, q, id); err != nil {
			return err
		}
		return deleteUnusedItem(ctx, tx, q, id)
	})
}

func deleteUnusedItem(ctx context.Context, tx *sql.Tx, q *db.Queries, id int64) error {
	copies, err := q.ListCopiesForItem(ctx, id)
	if err != nil {
		return fmt.Errorf("list copies: %w", err)
	}
	wants, err := q.ListWantsForItem(ctx, id)
	if err != nil {
		return fmt.Errorf("list wants: %w", err)
	}
	if len(copies) > 0 || len(wants) > 0 {
		return ErrInUse
	}
	return deleteItem(ctx, tx, q, id)
}

// DeleteItem removes an item with its copies, wants, and search text. It is
// for local operators.
func (s *Service) DeleteItem(ctx context.Context, id int64) error {
	return s.tx(ctx, func(tx *sql.Tx, q *db.Queries) error {
		return deleteItem(ctx, tx, q, id)
	})
}

func deleteItem(ctx context.Context, tx *sql.Tx, q *db.Queries, id int64) error {
	n, err := q.DeleteItem(ctx, id)
	if err != nil {
		return fmt.Errorf("delete item: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return store.UnindexItem(ctx, tx, id)
}

// GetItem returns an item with its copies and wants.
func (s *Service) GetItem(ctx context.Context, id int64) (ItemView, error) {
	views, err := s.views(ctx, []int64{id})
	if err != nil {
		return ItemView{}, err
	}
	if len(views) == 0 {
		return ItemView{}, ErrNotFound
	}
	return views[0], nil
}

// views loads items with their copies and wants in three queries,
// returning them in the order of ids and skipping ones that are missing or
// that the user can't see.
func (s *Service) views(ctx context.Context, ids []int64) ([]ItemView, error) {
	if len(ids) == 0 {
		return []ItemView{}, nil
	}
	q := db.New(s.db)
	visible, err := s.visibleByID(ctx, q)
	if err != nil {
		return nil, err
	}
	itemRows, err := q.ListItemsByIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list items: %w", err)
	}
	copyRows, err := q.ListCopiesForItems(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list copies: %w", err)
	}
	wantRows, err := q.ListWantsForItems(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list wants: %w", err)
	}

	byID := make(map[int64]*ItemView, len(itemRows))
	for _, r := range itemRows {
		if c, ok := visible[r.CollectionID]; ok {
			byID[r.ID] = &ItemView{Item: itemFromRow(r), Collection: c}
		}
	}
	for _, r := range copyRows {
		if v, ok := byID[r.ItemID]; ok {
			v.Copies = append(v.Copies, copyFromRow(r))
		}
	}
	for _, r := range wantRows {
		if v, ok := byID[r.ItemID]; ok {
			v.Wants = append(v.Wants, wantFromRow(r))
		}
	}

	views := make([]ItemView, 0, len(byID))
	for _, id := range ids {
		if v, ok := byID[id]; ok {
			views = append(views, *v)
		}
	}
	return views, nil
}

// ItemByExternalID finds the item in a collection that a provider match was
// stored on.
func (s *Service) ItemByExternalID(ctx context.Context, collectionID int64, provider, id string) (Item, error) {
	q := db.New(s.db)
	if _, err := s.collection(ctx, q, collectionID); err != nil {
		return Item{}, err
	}
	item, found, err := findExternal(ctx, q, collectionID, &ExternalRef{Provider: provider, ID: id})
	if err == nil && !found {
		err = ErrNotFound
	}
	return item, err
}

// ItemsByExternalIDs finds the items in a collection holding a provider's
// matches, keyed by external ID. Matches no item holds are left out.
func (s *Service) ItemsByExternalIDs(ctx context.Context, collectionID int64, provider string, externalIDs []string) (map[string]ItemView, error) {
	rows, err := db.New(s.db).ItemIDsByExternalIDs(ctx, db.ItemIDsByExternalIDsParams{
		CollectionID: collectionID, Provider: provider, ExternalIds: externalIDs,
	})
	if err != nil {
		return nil, fmt.Errorf("item ids by external ids: %w", err)
	}
	ids := make([]int64, len(rows))
	for i, r := range rows {
		ids[i] = r.ItemID
	}
	views, err := s.views(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]ItemView, len(rows))
	for _, r := range rows {
		for _, v := range views {
			if v.Item.ID == r.ItemID {
				out[r.ExternalID] = v
			}
		}
	}
	return out, nil
}

// ExternalRefs returns the provider matches stored on an item.
func (s *Service) ExternalRefs(ctx context.Context, itemID int64) ([]ExternalRef, error) {
	q := db.New(s.db)
	if _, err := s.visibleItem(ctx, q, itemID); err != nil {
		return nil, err
	}
	rows, err := q.ExternalIDsByItem(ctx, itemID)
	if err != nil {
		return nil, fmt.Errorf("external refs: %w", err)
	}
	refs := make([]ExternalRef, 0, len(rows))
	for _, r := range rows {
		refs = append(refs, ExternalRef{Provider: r.Provider, ID: r.ExternalID})
	}
	return refs, nil
}

// GetCopy returns one copy.
func (s *Service) GetCopy(ctx context.Context, id int64) (Copy, error) {
	q := db.New(s.db)
	row, err := q.GetCopy(ctx, id)
	if err != nil {
		return Copy{}, notFound(err, "get copy")
	}
	if _, err := s.visibleItem(ctx, q, row.ItemID); err != nil {
		return Copy{}, err
	}
	return copyFromRow(row), nil
}

// AddCopy adds a copy of an item, clearing the wishes it fulfills.
func (s *Service) AddCopy(ctx context.Context, itemID int64, in CopyInput) (Copy, error) {
	if itemID == 0 {
		return Copy{}, ErrNotFound // Save would create an item
	}
	saved, err := s.Save(ctx, SaveInput{ItemID: itemID, Copies: []CopyInput{in}})
	if err != nil {
		return Copy{}, err
	}
	return saved.Copies[0], nil
}

// UpdateCopy edits a copy.
func (s *Service) UpdateCopy(ctx context.Context, id int64, in CopyInput) (Copy, error) {
	var out Copy
	err := s.tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		_, kind, err := s.editableCopy(ctx, q, id)
		if err != nil {
			return err
		}
		format, details, err := copyParams(kind, in)
		if err != nil {
			return err
		}
		row, err := q.UpdateCopy(ctx, db.UpdateCopyParams{
			Format: format, Notes: strings.TrimSpace(in.Notes), Details: string(details), ID: id,
		})
		if err != nil {
			return notFound(err, "update copy")
		}
		out = copyFromRow(row)
		return nil
	})
	return out, err
}

// editableCopy gets a copy the user can change, and its item's kind.
func (s *Service) editableCopy(ctx context.Context, q *db.Queries, id int64) (db.Copy, Kind, error) {
	row, err := q.GetCopy(ctx, id)
	if err != nil {
		return db.Copy{}, nil, notFound(err, "get copy")
	}
	item, err := s.editableItem(ctx, q, row.ItemID)
	if err != nil {
		return db.Copy{}, nil, err
	}
	kind, err := s.kind(item.Kind)
	return row, kind, err
}

// editableWant gets a wishlist entry the user can change, and its item's
// kind.
func (s *Service) editableWant(ctx context.Context, q *db.Queries, id int64) (db.Want, Kind, error) {
	row, err := q.GetWant(ctx, id)
	if err != nil {
		return db.Want{}, nil, notFound(err, "get want")
	}
	item, err := s.editableItem(ctx, q, row.ItemID)
	if err != nil {
		return db.Want{}, nil, err
	}
	kind, err := s.kind(item.Kind)
	return row, kind, err
}

// SetRipped changes only the ripped flag of a copy.
func (s *Service) SetRipped(ctx context.Context, id int64, ripped bool) error {
	return s.tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		c, kind, err := s.editableCopy(ctx, q, id)
		if err != nil {
			return err
		}
		details, err := kind.SetRipped(json.RawMessage(c.Details), ripped)
		if err != nil {
			return fmt.Errorf("set ripped: %w", err)
		}
		if _, err := q.UpdateCopy(ctx, db.UpdateCopyParams{
			Format: c.Format, Notes: c.Notes, Details: string(details), ID: id,
		}); err != nil {
			return notFound(err, "update copy")
		}
		return nil
	})
}

// DeleteCopy removes a copy. The item stays.
func (s *Service) DeleteCopy(ctx context.Context, id int64) error {
	return s.tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if _, _, err := s.editableCopy(ctx, q, id); err != nil {
			return err
		}
		if _, err := q.DeleteCopy(ctx, id); err != nil {
			return fmt.Errorf("delete copy: %w", err)
		}
		return nil
	})
}

// AddWant puts an item on the wishlist. If it already has an identical
// entry, that one is returned.
func (s *Service) AddWant(ctx context.Context, itemID int64, in WantInput) (Want, error) {
	var want Want
	err := s.tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		item, err := s.editableItem(ctx, q, itemID)
		if err != nil {
			return err
		}
		kind, err := s.kind(item.Kind)
		if err != nil {
			return err
		}
		want, _, err = s.addWant(ctx, q, kind, itemID, in)
		return err
	})
	if err != nil {
		return Want{}, err
	}
	return want, nil
}

// GetWant returns one wishlist entry.
func (s *Service) GetWant(ctx context.Context, id int64) (Want, error) {
	q := db.New(s.db)
	row, err := q.GetWant(ctx, id)
	if err != nil {
		return Want{}, notFound(err, "get want")
	}
	if _, err := s.visibleItem(ctx, q, row.ItemID); err != nil {
		return Want{}, err
	}
	return wantFromRow(row), nil
}

// UpdateWant edits a wishlist entry.
func (s *Service) UpdateWant(ctx context.Context, id int64, in WantInput) (Want, error) {
	var out Want
	err := s.tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		_, kind, err := s.editableWant(ctx, q, id)
		if err != nil {
			return err
		}
		details, err := wantParams(kind, in)
		if err != nil {
			return err
		}
		row, err := q.UpdateWant(ctx, db.UpdateWantParams{
			Format: in.Format, Note: strings.TrimSpace(in.Note), Details: string(details), ID: id,
		})
		if err != nil {
			return notFound(err, "update want")
		}
		out = wantFromRow(row)
		return nil
	})
	return out, err
}

// DeleteWant removes a wishlist entry.
func (s *Service) DeleteWant(ctx context.Context, id int64) error {
	return s.tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if _, _, err := s.editableWant(ctx, q, id); err != nil {
			return err
		}
		if _, err := q.DeleteWant(ctx, id); err != nil {
			return fmt.Errorf("delete want: %w", err)
		}
		return nil
	})
}

// Search finds items by text, collection, and what they have. With text,
// exact titles come first, then the best matches.
func (s *Service) Search(ctx context.Context, sq SearchQuery) ([]ItemView, error) {
	if sq.Limit == 0 {
		sq.Limit = -1 // SQLite: no limit
	}
	collections, err := s.Collections(ctx)
	if err != nil {
		return nil, err
	}
	var visible, in []int64
	for _, c := range collections {
		visible = append(visible, c.ID)
		if (sq.CollectionID == 0 || c.ID == sq.CollectionID) && (!sq.Mine || c.Member) {
			in = append(in, c.ID)
		}
	}
	ids, exact, err := store.SearchItemIDs(ctx, s.db, store.SearchFilter{
		Text: sq.Text, Visible: visible, In: in, Show: sq.Show, Hidden: sq.Hidden, Limit: sq.Limit,
		Upgrades: s.upgrades(),
	})
	if err != nil {
		return nil, err
	}
	views, err := s.views(ctx, ids)
	for i := range views {
		views[i].Exact = slices.Contains(ids[:exact], views[i].Item.ID)
	}
	return views, err
}

// upgrades lists each kind's formats worth upgrading.
func (s *Service) upgrades() map[string][]string {
	out := map[string][]string{}
	for _, k := range s.kinds.All() {
		for _, f := range k.Formats() {
			if k.WorthUpgrading(f) {
				out[k.Name()] = append(out[k.Name()], f)
			}
		}
	}
	return out
}

func (s *Service) kind(name string) (Kind, error) {
	k, ok := s.kinds.Get(name)
	if !ok {
		return nil, &ValidationError{Field: "kind", Message: fmt.Sprintf("unknown kind %q", name)}
	}
	return k, nil
}

func copyParams(kind Kind, in CopyInput) (*string, json.RawMessage, error) {
	var format *string
	if err := validateFormat(kind, in.Format); err != nil {
		return nil, nil, err
	}
	if in.Format != "" {
		format = &in.Format
	}
	details, err := kind.ValidateCopy(in.Details)
	if err != nil {
		return nil, nil, Retag(err, "copy_details")
	}
	return format, details, nil
}

func (s *Service) addCopy(ctx context.Context, q *db.Queries, kind Kind, itemID int64, in CopyInput) (Copy, error) {
	format, details, err := copyParams(kind, in)
	if err != nil {
		return Copy{}, err
	}
	row, err := q.CreateCopy(ctx, db.CreateCopyParams{
		ItemID: itemID, Format: format,
		Notes: strings.TrimSpace(in.Notes), Details: string(details),
	})
	if err != nil {
		return Copy{}, fmt.Errorf("create copy: %w", err)
	}
	return copyFromRow(row), nil
}

func validateFormat(kind Kind, format string) error {
	if format != "" && !slices.Contains(kind.Formats(), format) {
		return &ValidationError{Field: "format", Message: fmt.Sprintf("%q isn't a %s format", format, kind.Label())}
	}
	return nil
}

func wantParams(kind Kind, in WantInput) (json.RawMessage, error) {
	if err := validateFormat(kind, in.Format); err != nil {
		return nil, err
	}
	details, err := kind.ValidateWant(in.Details)
	if err != nil {
		return nil, Retag(err, "want_details")
	}
	return details, nil
}

// addWant returns the item's identical entry if it has one, and whether
// it added a new one. It needs q to be in a transaction, so an identical
// entry can't be added between the check and the insert.
func (s *Service) addWant(ctx context.Context, q *db.Queries, kind Kind, itemID int64, in WantInput) (want Want, added bool, err error) {
	details, err := wantParams(kind, in)
	if err != nil {
		return Want{}, false, err
	}
	note := strings.TrimSpace(in.Note)
	existing, err := q.ListWantsForItem(ctx, itemID)
	if err != nil {
		return Want{}, false, fmt.Errorf("list wants: %w", err)
	}
	for _, w := range existing {
		if w.Format == in.Format && w.Note == note && w.Details == string(details) {
			return wantFromRow(w), false, nil
		}
	}
	row, err := q.CreateWant(ctx, db.CreateWantParams{
		ItemID: itemID, Format: in.Format,
		Note: note, Details: string(details),
	})
	if err != nil {
		return Want{}, false, fmt.Errorf("add want: %w", err)
	}
	return wantFromRow(row), true, nil
}

func (s *Service) index(ctx context.Context, tx *sql.Tx, kind Kind, item Item) error {
	text := store.SearchText{
		Titles: []string{item.Title, item.SortTitle},
		Other:  append([]string{item.Notes}, kind.SearchText(item.Details)...),
	}
	if item.Year != nil {
		text.Year = strconv.FormatInt(*item.Year, 10)
	}
	return store.IndexItem(ctx, tx, item.ID, text)
}

// IndexMissing adds search text for items without any, as after a migration
// that resets the index, and returns how many it added. Items of an unknown
// kind are left alone.
func (s *Service) IndexMissing(ctx context.Context) (int, error) {
	n := 0
	err := s.tx(ctx, func(tx *sql.Tx, q *db.Queries) error {
		ids, err := store.UnindexedItemIDs(ctx, tx)
		if err != nil {
			return err
		}
		for _, id := range ids {
			row, err := q.GetItem(ctx, id)
			if err != nil {
				return fmt.Errorf("get item: %w", err)
			}
			kind, ok := s.kinds.Get(row.Kind)
			if !ok {
				continue
			}
			if err := s.index(ctx, tx, kind, itemFromRow(row)); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return n, nil
}

func (s *Service) tx(ctx context.Context, fn func(*sql.Tx, *db.Queries) error) error {
	if tx, ok := s.db.(*sql.Tx); ok {
		return fn(tx, db.New(tx))
	}
	tx, err := s.db.(*sql.DB).BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := fn(tx, db.New(tx)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

// itemParams validates and normalizes an ItemInput for kind.
func itemParams(kind Kind, in ItemInput) (ItemInput, error) {
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		return in, &ValidationError{Field: "title", Message: "a title is required"}
	}
	in.SortTitle = strings.TrimSpace(in.SortTitle)
	if in.SortTitle == "" {
		in.SortTitle = SortTitle(in.Title)
	}
	if in.Year != nil && (*in.Year < 1000 || *in.Year > 9999) {
		return in, &ValidationError{Field: "year", Message: "use a four-digit year"}
	}
	in.Notes = strings.TrimSpace(in.Notes)

	details, err := kind.ValidateDetails(in.Details)
	if err != nil {
		return in, err
	}
	in.Details = details
	return in, nil
}

func notFound(err error, op string) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return fmt.Errorf("%s: %w", op, err)
}

func itemFromRow(r db.Item) Item {
	return Item{
		ID: r.ID, CollectionID: r.CollectionID, Kind: r.Kind, Title: r.Title, SortTitle: r.SortTitle,
		Year: r.Year, Notes: r.Notes, Details: json.RawMessage(r.Details),
	}
}

func copyFromRow(r db.Copy) Copy {
	c := Copy{
		ID: r.ID, ItemID: r.ItemID,
		Notes: r.Notes, Details: json.RawMessage(r.Details),
	}
	if r.Format != nil {
		c.Format = *r.Format
	}
	return c
}

func wantFromRow(r db.Want) Want {
	return Want{
		ID: r.ID, ItemID: r.ItemID,
		Format: r.Format, Note: r.Note, Details: json.RawMessage(r.Details),
	}
}
