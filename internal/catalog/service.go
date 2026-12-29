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
	db    db.DBTX
	kinds *Registry
}

// NewService builds a Service over an opened, migrated database.
func NewService(database *sql.DB, kinds *Registry) *Service {
	return &Service{db: database, kinds: kinds}
}

// WithTx uses the caller's transaction for catalog reads and writes.
func (s *Service) WithTx(tx *sql.Tx) *Service {
	return &Service{db: tx, kinds: s.kinds}
}

// ItemInput is what a person edits on an item.
type ItemInput struct {
	Kind      string
	Title     string
	SortTitle string // "" means derive from Title
	Year      *int64
	Notes     string
	Details   json.RawMessage
	External  *ExternalRef // stored on create, ignored on update
	// Relink replaces the item's match at its provider on update, or removes
	// it when the ID is empty. nil leaves it alone; create ignores it.
	Relink *ExternalRef
}

// CopyInput is what a person edits on a copy.
type CopyInput struct {
	HouseholdID int64 // used only when adding
	Format      string
	Notes       string
	Details     json.RawMessage
}

// WantInput is what a person edits on a want.
type WantInput struct {
	HouseholdID int64 // used only when adding
	Format      string
	Note        string
	Details     json.RawMessage
}

// SearchQuery filters Search. Zero values mean no filter.
type SearchQuery struct {
	Text        string
	Kind        string
	HouseholdID int64
	Show        string // "", ShowWishlist, ShowOwned, ShowUnowned, or ShowUpgrade
	Hidden      bool   // match Text among what the other filters leave out
	Limit       int    // 0 means no limit
}

// SearchQuery.Show values: what about the household (any household when
// HouseholdID is 0) an item must have. "" is a copy or a wishlist entry, or
// anything when there's no household.
const (
	ShowWishlist = store.ShowWishlist // a wishlist entry
	ShowOwned    = store.ShowOwned    // at least one copy
	ShowUnowned  = store.ShowUnowned  // no copy
	ShowUpgrade  = store.ShowUpgrade  // only copies worth upgrading
)

// Households lists every household by name.
func (s *Service) Households(ctx context.Context) ([]Household, error) {
	rows, err := db.New(s.db).ListHouseholds(ctx)
	if err != nil {
		return nil, fmt.Errorf("list households: %w", err)
	}
	out := make([]Household, len(rows))
	for i, r := range rows {
		out[i] = Household{ID: r.ID, Name: r.Name}
	}
	return out, nil
}

// Household gets one household by ID.
func (s *Service) Household(ctx context.Context, id int64) (Household, error) {
	row, err := db.New(s.db).GetHousehold(ctx, id)
	if err != nil {
		return Household{}, notFound(err, "get household")
	}
	return Household{ID: row.ID, Name: row.Name}, nil
}

// CreateHousehold adds a household with a unique name.
func (s *Service) CreateHousehold(ctx context.Context, name string) (Household, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Household{}, &ValidationError{Field: "name", Message: "a name is required"}
	}
	row, err := db.New(s.db).CreateHousehold(ctx, name)
	if store.IsUniqueViolation(err) {
		return Household{}, &ValidationError{Field: "name", Message: "that name is taken"}
	}
	if err != nil {
		return Household{}, fmt.Errorf("create household: %w", err)
	}
	return Household{ID: row.ID, Name: row.Name}, nil
}

// EnsureUser returns the user for an OIDC subject, creating it on first
// sight and refreshing email and name otherwise.
func (s *Service) EnsureUser(ctx context.Context, subject, email, name string) (User, error) {
	row, err := db.New(s.db).UpsertUser(ctx, db.UpsertUserParams{Subject: subject, Email: email, Name: name})
	if err != nil {
		return User{}, fmt.Errorf("ensure user: %w", err)
	}
	return userFromRow(row), nil
}

// Users lists local users and their assignments by user ID.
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

// SetUserHousehold moves an existing user into an existing household.
func (s *Service) SetUserHousehold(ctx context.Context, userID, householdID int64) error {
	q := db.New(s.db)
	if err := s.checkHousehold(ctx, q, householdID); err != nil {
		return err
	}
	n, err := q.SetUserHousehold(ctx, db.SetUserHouseholdParams{HouseholdID: &householdID, ID: userID})
	if err != nil {
		return fmt.Errorf("set user household: %w", err)
	}
	if n == 0 {
		return &ValidationError{Field: "user", Message: "unknown user"}
	}
	return nil
}

// EnsureHousehold gives a user without a household one of their own, named
// after them. A user who already has one keeps it.
func (s *Service) EnsureHousehold(ctx context.Context, userID int64) (Household, error) {
	var out Household
	err := s.tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		user, err := q.GetUser(ctx, userID)
		if err != nil {
			return notFound(err, "get user")
		}
		if user.HouseholdID != nil {
			row, err := q.GetHousehold(ctx, *user.HouseholdID)
			if err != nil {
				return notFound(err, "get household")
			}
			out = Household{ID: row.ID, Name: row.Name}
			return nil
		}

		base := defaultHouseholdName(user)
		row, err := q.CreateHousehold(ctx, base)
		for n := 2; store.IsUniqueViolation(err); n++ {
			row, err = q.CreateHousehold(ctx, fmt.Sprintf("%s %d", base, n))
		}
		if err != nil {
			return fmt.Errorf("create household: %w", err)
		}
		if _, err := q.SetUserHousehold(ctx, db.SetUserHouseholdParams{HouseholdID: &row.ID, ID: userID}); err != nil {
			return fmt.Errorf("set user household: %w", err)
		}
		out = Household{ID: row.ID, Name: row.Name}
		return nil
	})
	return out, err
}

// defaultHouseholdName is the user's name, or the part of their email
// before the @, since every member can see it.
func defaultHouseholdName(user db.User) string {
	if name := strings.TrimSpace(user.Name); name != "" {
		return name
	}
	local, _, _ := strings.Cut(user.Email, "@")
	if local = strings.TrimSpace(local); local != "" {
		return local
	}
	return "Household"
}

// RenameHousehold changes a household's name. It is for local operators.
func (s *Service) RenameHousehold(ctx context.Context, id int64, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return &ValidationError{Field: "name", Message: "a name is required"}
	}
	n, err := db.New(s.db).RenameHousehold(ctx, db.RenameHouseholdParams{Name: name, ID: id})
	if store.IsUniqueViolation(err) {
		return &ValidationError{Field: "name", Message: "that name is taken"}
	}
	if err != nil {
		return fmt.Errorf("rename household: %w", err)
	}
	if n == 0 {
		return &ValidationError{Field: "household", Message: "unknown household"}
	}
	return nil
}

// MergeHouseholds moves everything from one household into another, then
// deletes the first. It is for local operators.
func (s *Service) MergeHouseholds(ctx context.Context, from, to int64) error {
	if from == to {
		return &ValidationError{Field: "household", Message: "pick two different households"}
	}
	return s.tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		for _, id := range []int64{from, to} {
			if err := s.checkHousehold(ctx, q, id); err != nil {
				return err
			}
		}
		if err := q.MoveUsers(ctx, db.MoveUsersParams{ToID: &to, FromID: &from}); err != nil {
			return fmt.Errorf("move users: %w", err)
		}
		if err := q.MoveCopies(ctx, db.MoveCopiesParams{ToID: to, FromID: from}); err != nil {
			return fmt.Errorf("move copies: %w", err)
		}
		if err := q.MoveWants(ctx, db.MoveWantsParams{ToID: to, FromID: from}); err != nil {
			return fmt.Errorf("move wants: %w", err)
		}
		if err := q.MoveDismissedUpgrades(ctx, db.MoveDismissedUpgradesParams{ToID: to, FromID: from}); err != nil {
			return fmt.Errorf("move dismissed upgrades: %w", err)
		}
		if err := q.DeleteDismissedUpgrades(ctx, from); err != nil {
			return fmt.Errorf("delete duplicate dismissed upgrades: %w", err)
		}
		if _, err := q.DeleteHousehold(ctx, from); err != nil {
			return fmt.Errorf("delete household: %w", err)
		}
		return nil
	})
}

func userFromRow(row db.User) User {
	return User{
		ID: row.ID, Subject: row.Subject, Email: row.Email, Name: row.Name,
		HouseholdID: row.HouseholdID,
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
	Wants   []Want // without entries the household already had
	Cleared []Want // removed because a copy fulfilled them
}

// Save adds copies and wishlist entries in one transaction, creating the
// item if needed. If an item already holds in.Item.External, they go there
// instead, and that item isn't changed. Each copy clears its household's
// wishes that it fulfills, but not ones saved with it.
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
		row, err := q.GetItem(ctx, in.ItemID)
		if err != nil {
			return Item{}, false, notFound(err, "get item")
		}
		return itemFromRow(row), false, nil
	}
	kind, err := s.kind(in.Item.Kind)
	if err != nil {
		return Item{}, false, err
	}
	params, err := itemParams(kind, in.Item)
	if err != nil {
		return Item{}, false, err
	}
	item, found, err := findExternal(ctx, q, in.Item.External)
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
	var owned []Copy
	for _, c := range copies {
		if c.HouseholdID == added.HouseholdID {
			owned = append(owned, copyFromRow(c))
		}
	}
	var cleared []Want
	for _, row := range wants {
		w := wantFromRow(row)
		if w.HouseholdID != added.HouseholdID || !kind.Fulfills(item, w, added, owned) {
			continue
		}
		if _, err := q.DeleteWant(ctx, db.DeleteWantParams{ID: w.ID, HouseholdID: w.HouseholdID}); err != nil {
			return nil, fmt.Errorf("clear want: %w", err)
		}
		cleared = append(cleared, w)
	}
	return cleared, nil
}

// findExternal finds the item holding ref, if there is one.
func findExternal(ctx context.Context, q *db.Queries, ref *ExternalRef) (Item, bool, error) {
	if !ref.valid() {
		return Item{}, false, nil
	}
	row, err := q.ItemByExternalID(ctx, db.ItemByExternalIDParams{Provider: ref.Provider, ExternalID: ref.ID})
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
		Kind: kind.Name(), Title: in.Title, SortTitle: in.SortTitle,
		Year: in.Year, Notes: in.Notes, Details: string(in.Details),
	})
	if err != nil {
		return Item{}, fmt.Errorf("create item: %w", err)
	}
	item := itemFromRow(row)
	if ref := in.External; ref.valid() {
		if err := q.AddExternalID(ctx, db.AddExternalIDParams{
			ItemID: item.ID, Provider: ref.Provider, ExternalID: ref.ID,
		}); err != nil {
			return Item{}, fmt.Errorf("add external id: %w", err)
		}
	}
	return item, s.index(ctx, tx, kind, item)
}

// Undo reverses a Save for the household: its copies and wants go, and the
// wishes it cleared come back. An item it created goes too, unless someone
// has a copy or wish on it by now.
func (s *Service) Undo(ctx context.Context, householdID int64, saved Saved) error {
	return s.tx(ctx, func(tx *sql.Tx, q *db.Queries) error {
		itemID := saved.Item.ID
		kind, err := s.itemKind(ctx, q, itemID)
		if err != nil {
			return err
		}
		for _, c := range saved.Copies {
			if _, err := q.DeleteCopy(ctx, db.DeleteCopyParams{ID: c.ID, HouseholdID: householdID}); err != nil {
				return fmt.Errorf("undo copy: %w", err)
			}
		}
		for _, w := range saved.Wants {
			if _, err := q.DeleteWant(ctx, db.DeleteWantParams{ID: w.ID, HouseholdID: householdID}); err != nil {
				return fmt.Errorf("undo want: %w", err)
			}
		}
		for _, w := range saved.Cleared {
			if w.HouseholdID != householdID {
				continue
			}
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

// StartFormat is the format a household most likely wants for a new copy or
// wish: the one it wished for on the item, else its newest copy's of a show
// with seasons, else the last it used for the kind. itemID is 0 for a new
// item.
func (s *Service) StartFormat(ctx context.Context, householdID int64, kind string, itemID int64) (string, FormatSource, error) {
	q := db.New(s.db)
	if itemID != 0 {
		wants, err := q.ListWantsForItem(ctx, itemID)
		if err != nil {
			return "", FormatUnset, fmt.Errorf("list wants: %w", err)
		}
		for _, w := range slices.Backward(wants) {
			if w.HouseholdID == householdID && w.Format != "" {
				return w.Format, FormatWished, nil
			}
		}
	}
	if k, err := s.kind(kind); err != nil {
		return "", FormatUnset, err
	} else if itemID != 0 && k.Seasonal() {
		copies, err := q.ListCopiesForItem(ctx, itemID)
		if err != nil {
			return "", FormatUnset, fmt.Errorf("list copies: %w", err)
		}
		for _, c := range slices.Backward(copies) {
			if c.HouseholdID == householdID && c.Format != nil && *c.Format != "" {
				return *c.Format, FormatSameShow, nil
			}
		}
	}
	format, err := q.LastFormat(ctx, db.LastFormatParams{HouseholdID: householdID, Kind: kind})
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", FormatUnset, fmt.Errorf("last format: %w", err)
	}
	if format == "" {
		return "", FormatUnset, nil
	}
	return format, FormatLastUsed, nil
}

// UpdateItem changes an item's fields. Its kind can't change.
func (s *Service) UpdateItem(ctx context.Context, id int64, in ItemInput) (Item, error) {
	var item Item
	err := s.tx(ctx, func(tx *sql.Tx, q *db.Queries) error {
		existing, err := q.GetItem(ctx, id)
		if err != nil {
			return notFound(err, "get item")
		}
		if in.Kind != existing.Kind {
			return &ValidationError{Field: "kind", Message: "the kind of an item can't change"}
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
			if err := relink(ctx, q, id, *in.Relink); err != nil {
				return err
			}
		}
		return s.index(ctx, tx, kind, item)
	})
	return item, err
}

// relink replaces an item's match at ref's provider, or removes it when the
// ID is empty. A match belongs to one item, so another item's is refused.
func relink(ctx context.Context, q *db.Queries, itemID int64, ref ExternalRef) error {
	holder, found, err := findExternal(ctx, q, &ref)
	if err != nil {
		return err
	}
	if found && holder.ID != itemID {
		return &ValidationError{Field: "link", Message: holder.Title + " already has this link."}
	}
	if err := q.DeleteExternalIDs(ctx, db.DeleteExternalIDsParams{ItemID: itemID, Provider: ref.Provider}); err != nil {
		return fmt.Errorf("delete external ids: %w", err)
	}
	if !ref.valid() {
		return nil
	}
	if err := q.AddExternalID(ctx, db.AddExternalIDParams{
		ItemID: itemID, Provider: ref.Provider, ExternalID: ref.ID,
	}); err != nil {
		return fmt.Errorf("add external id: %w", err)
	}
	return nil
}

// DeleteUnusedItem removes an item, or returns ErrInUse if any household has
// a copy or wish on it.
func (s *Service) DeleteUnusedItem(ctx context.Context, id int64) error {
	return s.tx(ctx, func(tx *sql.Tx, q *db.Queries) error {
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
// returning them in the order of ids and skipping missing ones.
func (s *Service) views(ctx context.Context, ids []int64) ([]ItemView, error) {
	if len(ids) == 0 {
		return []ItemView{}, nil
	}
	q := db.New(s.db)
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
		byID[r.ID] = &ItemView{Item: itemFromRow(r)}
	}
	for _, r := range copyRows {
		v := byID[r.ItemID]
		v.Copies = append(v.Copies, copyFromRow(r))
	}
	for _, r := range wantRows {
		v := byID[r.ItemID]
		v.Wants = append(v.Wants, wantFromRow(r))
	}

	views := make([]ItemView, 0, len(byID))
	for _, id := range ids {
		if v, ok := byID[id]; ok {
			views = append(views, *v)
		}
	}
	return views, nil
}

// ItemByExternalID finds the item a provider match was stored on.
func (s *Service) ItemByExternalID(ctx context.Context, provider, id string) (Item, error) {
	row, err := db.New(s.db).ItemByExternalID(ctx, db.ItemByExternalIDParams{Provider: provider, ExternalID: id})
	if err != nil {
		return Item{}, notFound(err, "item by external id")
	}
	return itemFromRow(row), nil
}

// ItemsByExternalIDs finds the items holding a provider's matches, keyed by
// external ID. Matches no item holds are left out.
func (s *Service) ItemsByExternalIDs(ctx context.Context, provider string, externalIDs []string) (map[string]ItemView, error) {
	rows, err := db.New(s.db).ItemIDsByExternalIDs(ctx, db.ItemIDsByExternalIDsParams{
		Provider: provider, ExternalIds: externalIDs,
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
	rows, err := db.New(s.db).ExternalIDsByItem(ctx, itemID)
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
	row, err := db.New(s.db).GetCopy(ctx, id)
	if err != nil {
		return Copy{}, notFound(err, "get copy")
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

// UpdateCopy edits a copy in the given household without changing its owner.
func (s *Service) UpdateCopy(ctx context.Context, id, householdID int64, in CopyInput) (Copy, error) {
	q := db.New(s.db)
	existing, err := q.GetCopy(ctx, id)
	if err != nil {
		return Copy{}, notFound(err, "get copy")
	}
	if existing.HouseholdID != householdID {
		return Copy{}, ErrNotFound
	}
	kind, err := s.itemKind(ctx, q, existing.ItemID)
	if err != nil {
		return Copy{}, err
	}
	format, details, err := copyParams(kind, in)
	if err != nil {
		return Copy{}, err
	}
	row, err := q.UpdateCopy(ctx, db.UpdateCopyParams{
		Format: format, Notes: strings.TrimSpace(in.Notes), Details: string(details),
		ID: id, HouseholdID: householdID,
	})
	if err != nil {
		return Copy{}, notFound(err, "update copy")
	}
	return copyFromRow(row), nil
}

// SetRipped changes only the ripped flag of a copy in the given household.
func (s *Service) SetRipped(ctx context.Context, id, householdID int64, ripped bool) error {
	return s.tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		c, err := q.GetCopy(ctx, id)
		if err != nil {
			return notFound(err, "get copy")
		}
		if c.HouseholdID != householdID {
			return ErrNotFound
		}
		kind, err := s.itemKind(ctx, q, c.ItemID)
		if err != nil {
			return err
		}
		details, err := kind.SetRipped(json.RawMessage(c.Details), ripped)
		if err != nil {
			return fmt.Errorf("set ripped: %w", err)
		}
		if _, err := q.UpdateCopy(ctx, db.UpdateCopyParams{
			Format: c.Format, Notes: c.Notes, Details: string(details), ID: id, HouseholdID: householdID,
		}); err != nil {
			return notFound(err, "update copy")
		}
		return nil
	})
}

// DeleteCopy removes a copy from the given household. The item stays.
func (s *Service) DeleteCopy(ctx context.Context, id, householdID int64) error {
	n, err := db.New(s.db).DeleteCopy(ctx, db.DeleteCopyParams{ID: id, HouseholdID: householdID})
	if err != nil {
		return fmt.Errorf("delete copy: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// TransferCopy changes only the owner of a copy. It is for local operators.
func (s *Service) TransferCopy(ctx context.Context, id, householdID int64) error {
	q := db.New(s.db)
	if err := s.checkHousehold(ctx, q, householdID); err != nil {
		return err
	}
	n, err := q.TransferCopy(ctx, db.TransferCopyParams{ID: id, HouseholdID: householdID})
	if err != nil {
		return fmt.Errorf("transfer copy: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// AddWant puts an item on a household's wishlist. If the household already
// has an identical entry, it returns that one.
func (s *Service) AddWant(ctx context.Context, itemID int64, in WantInput) (Want, error) {
	var want Want
	err := s.tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		kind, err := s.itemKind(ctx, q, itemID)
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
	row, err := db.New(s.db).GetWant(ctx, id)
	if err != nil {
		return Want{}, notFound(err, "get want")
	}
	return wantFromRow(row), nil
}

// TransferWant changes only the owner of a wishlist entry. It is for local
// operators.
func (s *Service) TransferWant(ctx context.Context, id, householdID int64) error {
	q := db.New(s.db)
	if err := s.checkHousehold(ctx, q, householdID); err != nil {
		return err
	}
	n, err := q.TransferWant(ctx, db.TransferWantParams{ID: id, HouseholdID: householdID})
	if err != nil {
		return fmt.Errorf("transfer want: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateWant edits a wishlist entry in the given household without moving it.
func (s *Service) UpdateWant(ctx context.Context, id, householdID int64, in WantInput) (Want, error) {
	q := db.New(s.db)
	existing, err := q.GetWant(ctx, id)
	if err != nil {
		return Want{}, notFound(err, "get want")
	}
	if existing.HouseholdID != householdID {
		return Want{}, ErrNotFound
	}
	kind, err := s.itemKind(ctx, q, existing.ItemID)
	if err != nil {
		return Want{}, err
	}
	details, err := wantParams(kind, in)
	if err != nil {
		return Want{}, err
	}
	row, err := q.UpdateWant(ctx, db.UpdateWantParams{
		Format: in.Format, Note: strings.TrimSpace(in.Note), Details: string(details),
		ID: id, HouseholdID: householdID,
	})
	if err != nil {
		return Want{}, notFound(err, "update want")
	}
	return wantFromRow(row), nil
}

// DeleteWant removes a wishlist entry from the given household.
func (s *Service) DeleteWant(ctx context.Context, id, householdID int64) error {
	n, err := db.New(s.db).DeleteWant(ctx, db.DeleteWantParams{ID: id, HouseholdID: householdID})
	if err != nil {
		return fmt.Errorf("delete want: %w", err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// Search finds items by text, kind, and household. With text, exact titles
// come first, then the best matches.
func (s *Service) Search(ctx context.Context, sq SearchQuery) ([]ItemView, error) {
	if sq.Limit == 0 {
		sq.Limit = -1 // SQLite: no limit
	}
	ids, exact, err := store.SearchItemIDs(ctx, s.db, store.SearchFilter{
		Text: sq.Text, Kind: sq.Kind, HouseholdID: sq.HouseholdID, Show: sq.Show, Hidden: sq.Hidden, Limit: sq.Limit,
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

func (s *Service) itemKind(ctx context.Context, q *db.Queries, itemID int64) (Kind, error) {
	row, err := q.GetItem(ctx, itemID)
	if err != nil {
		return nil, notFound(err, "get item")
	}
	return s.kind(row.Kind)
}

func (s *Service) checkHousehold(ctx context.Context, q *db.Queries, id int64) error {
	if _, err := q.GetHousehold(ctx, id); errors.Is(err, sql.ErrNoRows) {
		return &ValidationError{Field: "household", Message: "unknown household"}
	} else if err != nil {
		return fmt.Errorf("get household: %w", err)
	}
	return nil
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
	if err := s.checkHousehold(ctx, q, in.HouseholdID); err != nil {
		return Copy{}, err
	}
	format, details, err := copyParams(kind, in)
	if err != nil {
		return Copy{}, err
	}
	row, err := q.CreateCopy(ctx, db.CreateCopyParams{
		ItemID: itemID, HouseholdID: in.HouseholdID, Format: format,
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

// addWant returns the household's identical entry if it has one, and whether
// it added a new one. It needs q to be in a transaction, so an identical
// entry can't be added between the check and the insert.
func (s *Service) addWant(ctx context.Context, q *db.Queries, kind Kind, itemID int64, in WantInput) (want Want, added bool, err error) {
	if err := s.checkHousehold(ctx, q, in.HouseholdID); err != nil {
		return Want{}, false, err
	}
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
		if w.HouseholdID == in.HouseholdID && w.Format == in.Format && w.Note == note && w.Details == string(details) {
			return wantFromRow(w), false, nil
		}
	}
	row, err := q.CreateWant(ctx, db.CreateWantParams{
		ItemID: itemID, HouseholdID: in.HouseholdID, Format: in.Format,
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
		ID: r.ID, Kind: r.Kind, Title: r.Title, SortTitle: r.SortTitle,
		Year: r.Year, Notes: r.Notes, Details: json.RawMessage(r.Details),
	}
}

func copyFromRow(r db.Copy) Copy {
	c := Copy{
		ID: r.ID, ItemID: r.ItemID, HouseholdID: r.HouseholdID,
		Notes: r.Notes, Details: json.RawMessage(r.Details),
	}
	if r.Format != nil {
		c.Format = *r.Format
	}
	return c
}

func wantFromRow(r db.Want) Want {
	return Want{
		ID: r.ID, ItemID: r.ItemID, HouseholdID: r.HouseholdID,
		Format: r.Format, Note: r.Note, Details: json.RawMessage(r.Details),
	}
}
