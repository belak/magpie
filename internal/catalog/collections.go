package catalog

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/belak/magpie/internal/store/db"
)

// Collection holds items of one kind, which only its members can see and
// change. Names can repeat, so Label is what to show people.
type Collection struct {
	ID     int64
	Name   string
	Label  string // Name, and who else is in it if the user sees another like it
	Kind   string
	Member bool // whether the service's user is one
}

// For acts as a user, who sees and changes only collections they're a member
// of. A Service without For has no limits, for local operators and imports.
// For(0) is a member of nothing.
func (s *Service) For(userID int64) *Service {
	c := *s
	c.viewer = &userID
	return &c
}

// visible is the one place that decides which collections the user can see.
func (s *Service) visible(ctx context.Context, q *db.Queries) ([]Collection, error) {
	var rows []db.Collection
	var err error
	if s.viewer == nil {
		rows, err = q.ListCollections(ctx)
	} else {
		rows, err = q.ListCollectionsOf(ctx, *s.viewer)
	}
	if err != nil {
		return nil, fmt.Errorf("list collections: %w", err)
	}
	out := make([]Collection, len(rows))
	for i, r := range rows {
		out[i] = Collection{ID: r.ID, Name: r.Name, Label: r.Name, Kind: r.Kind, Member: s.viewer != nil}
	}
	if s.viewer != nil {
		err = labelNamesakes(ctx, q, *s.viewer, out)
	}
	return out, err
}

// labelNamesakes tells apart collections with the same name by who else is in
// them, "Movies (Dan)", and then by ID if that's the same too.
func labelNamesakes(ctx context.Context, q *db.Queries, userID int64, collections []Collection) error {
	names, labels := map[string]int{}, map[string]int{}
	for _, c := range collections {
		names[strings.ToLower(c.Name)]++
	}
	for i := range collections {
		c := &collections[i]
		if names[strings.ToLower(c.Name)] > 1 {
			members, err := q.ListMembers(ctx, c.ID)
			if err != nil {
				return fmt.Errorf("list members: %w", err)
			}
			var others []string
			for _, m := range members {
				if m.ID != userID {
					others = append(others, userFromRow(m).DisplayName())
				}
			}
			c.Label += " (" + cmp.Or(strings.Join(others, ", "), "only you") + ")"
		}
		labels[strings.ToLower(c.Label)]++
	}
	for i := range collections {
		if c := &collections[i]; labels[strings.ToLower(c.Label)] > 1 {
			c.Label += fmt.Sprintf(" #%d", c.ID)
		}
	}
	return nil
}

func (s *Service) visibleByID(ctx context.Context, q *db.Queries) (map[int64]Collection, error) {
	collections, err := s.visible(ctx, q)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]Collection, len(collections))
	for _, c := range collections {
		out[c.ID] = c
	}
	return out, nil
}

// collection finds a collection the user can see.
func (s *Service) collection(ctx context.Context, q *db.Queries, id int64) (Collection, error) {
	visible, err := s.visibleByID(ctx, q)
	if err != nil {
		return Collection{}, err
	}
	c, ok := visible[id]
	if !ok {
		return Collection{}, ErrNotFound
	}
	return c, nil
}

// editable returns ErrNotFound unless the user can change the collection.
func (s *Service) editable(ctx context.Context, q *db.Queries, collectionID int64) error {
	c, err := s.collection(ctx, q, collectionID)
	if err != nil {
		return err
	}
	if s.viewer != nil && !c.Member {
		return ErrNotFound
	}
	return nil
}

// visibleItem gets an item the user can see.
func (s *Service) visibleItem(ctx context.Context, q *db.Queries, id int64) (db.Item, error) {
	row, err := q.GetItem(ctx, id)
	if err != nil {
		return db.Item{}, notFound(err, "get item")
	}
	if _, err := s.collection(ctx, q, row.CollectionID); err != nil {
		return db.Item{}, err
	}
	return row, nil
}

// editableItem gets an item the user can change.
func (s *Service) editableItem(ctx context.Context, q *db.Queries, id int64) (db.Item, error) {
	row, err := q.GetItem(ctx, id)
	if err != nil {
		return db.Item{}, notFound(err, "get item")
	}
	if err := s.editable(ctx, q, row.CollectionID); err != nil {
		return db.Item{}, err
	}
	return row, nil
}

// Collections lists the collections the user can see, by name.
func (s *Service) Collections(ctx context.Context) ([]Collection, error) {
	return s.visible(ctx, db.New(s.db))
}

// Collection gets one collection the user can see.
func (s *Service) Collection(ctx context.Context, id int64) (Collection, error) {
	return s.collection(ctx, db.New(s.db), id)
}

// CreateCollection adds a collection, with the user as its first member.
func (s *Service) CreateCollection(ctx context.Context, name, kind string) (Collection, error) {
	name, err := collectionName(name)
	if err != nil {
		return Collection{}, err
	}
	if _, err := s.kind(kind); err != nil {
		return Collection{}, err
	}
	var out Collection
	err = s.tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if err := s.checkName(ctx, q, 0, name); err != nil {
			return err
		}
		row, err := q.CreateCollection(ctx, db.CreateCollectionParams{Name: name, Kind: kind})
		if err != nil {
			return fmt.Errorf("create collection: %w", err)
		}
		out = Collection{ID: row.ID, Name: row.Name, Label: row.Name, Kind: row.Kind}
		if s.viewer == nil {
			return nil
		}
		out.Member = true
		if err := q.AddMember(ctx, db.AddMemberParams{CollectionID: row.ID, UserID: *s.viewer}); err != nil {
			return fmt.Errorf("add member: %w", err)
		}
		return nil
	})
	return out, err
}

// UpdateCollection changes a collection's name, and its kind if it has no
// items. An empty kind leaves it as it is.
func (s *Service) UpdateCollection(ctx context.Context, id int64, name, kind string) error {
	return s.tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		c, err := s.managedCollection(ctx, q, id)
		if err != nil {
			return err
		}
		if name, err = collectionName(name); err != nil {
			return err
		}
		if err := s.checkName(ctx, q, id, name); err != nil {
			return err
		}
		if kind == "" {
			kind = c.Kind
		}
		if kind != c.Kind {
			if _, err := s.kind(kind); err != nil {
				return err
			}
			used, err := q.CollectionHasItems(ctx, id)
			if err != nil {
				return fmt.Errorf("check for items: %w", err)
			}
			if used {
				return &ValidationError{Field: "kind", Message: "only an empty collection can change kind"}
			}
		}
		if err := q.UpdateCollection(ctx, db.UpdateCollectionParams{Name: name, Kind: kind, ID: id}); err != nil {
			return fmt.Errorf("update collection: %w", err)
		}
		return nil
	})
}

// DeleteCollection removes a collection, or returns ErrInUse if it has items.
func (s *Service) DeleteCollection(ctx context.Context, id int64) error {
	return s.tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if _, err := s.managedCollection(ctx, q, id); err != nil {
			return err
		}
		used, err := q.CollectionHasItems(ctx, id)
		if err != nil {
			return fmt.Errorf("check for items: %w", err)
		}
		if used {
			return ErrInUse
		}
		if err := q.DeleteCollection(ctx, id); err != nil {
			return fmt.Errorf("delete collection: %w", err)
		}
		return nil
	})
}

// CollectionInUse reports whether a collection the user can see has items.
func (s *Service) CollectionInUse(ctx context.Context, id int64) (bool, error) {
	q := db.New(s.db)
	if _, err := s.collection(ctx, q, id); err != nil {
		return false, err
	}
	used, err := q.CollectionHasItems(ctx, id)
	if err != nil {
		return false, fmt.Errorf("check for items: %w", err)
	}
	return used, nil
}

// managedCollection gets a collection the user can change. Local operators
// get a ValidationError for one that doesn't exist.
func (s *Service) managedCollection(ctx context.Context, q *db.Queries, id int64) (db.Collection, error) {
	if s.viewer != nil {
		if err := s.editable(ctx, q, id); err != nil {
			return db.Collection{}, err
		}
	}
	return checkCollection(ctx, q, id)
}

func collectionName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", &ValidationError{Field: "name", Message: "a name is required"}
	}
	return name, nil
}

// checkName returns a ValidationError if the user is in another collection
// with the name. Someone else's isn't mentioned, since that would reveal it.
// Local operators can use any name. id is the collection being named, or 0.
func (s *Service) checkName(ctx context.Context, q *db.Queries, id int64, name string) error {
	if s.viewer == nil {
		return nil
	}
	visible, err := s.visible(ctx, q)
	if err != nil {
		return err
	}
	for _, c := range visible {
		if c.ID != id && strings.EqualFold(c.Name, name) {
			return &ValidationError{Field: "name", Message: "you're already in a collection with that name"}
		}
	}
	return nil
}

func errUnknownCollection() error {
	return &ValidationError{Field: "collection", Message: "unknown collection"}
}

// checkCollection returns a ValidationError unless a collection exists.
func checkCollection(ctx context.Context, q *db.Queries, id int64) (db.Collection, error) {
	row, err := q.GetCollection(ctx, id)
	if err != nil {
		if err := notFound(err, "get collection"); !errors.Is(err, ErrNotFound) {
			return db.Collection{}, err
		}
		return db.Collection{}, errUnknownCollection()
	}
	return row, nil
}

// Members lists the members of a collection the user can change, by user ID.
func (s *Service) Members(ctx context.Context, collectionID int64) ([]User, error) {
	q := db.New(s.db)
	if _, err := s.managedCollection(ctx, q, collectionID); err != nil {
		return nil, err
	}
	rows, err := q.ListMembers(ctx, collectionID)
	if err != nil {
		return nil, fmt.Errorf("list members: %w", err)
	}
	out := make([]User, len(rows))
	for i, row := range rows {
		out[i] = userFromRow(row)
	}
	return out, nil
}

// AddMember lets another user see and change a collection the user can change.
// Adding a member again does nothing.
func (s *Service) AddMember(ctx context.Context, collectionID, userID int64) error {
	return s.tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if _, err := s.managedCollection(ctx, q, collectionID); err != nil {
			return err
		}
		if _, err := q.GetUser(ctx, userID); err != nil {
			if err := notFound(err, "get user"); !errors.Is(err, ErrNotFound) {
				return err
			}
			return &ValidationError{Field: "user", Message: "unknown user"}
		}
		if err := q.AddMember(ctx, db.AddMemberParams{CollectionID: collectionID, UserID: userID}); err != nil {
			return fmt.Errorf("add member: %w", err)
		}
		return nil
	})
}

// RemoveMember stops a user from seeing or changing a collection. Only local operators
// can remove the last member, since nobody left could add another.
func (s *Service) RemoveMember(ctx context.Context, collectionID, userID int64) error {
	return s.tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if _, err := s.managedCollection(ctx, q, collectionID); err != nil {
			return err
		}
		if s.viewer != nil {
			members, err := q.ListMembers(ctx, collectionID)
			if err != nil {
				return fmt.Errorf("list members: %w", err)
			}
			if len(members) == 1 && members[0].ID == userID {
				return &ValidationError{Field: "user", Message: "a collection needs at least one member"}
			}
		}
		n, err := q.RemoveMember(ctx, db.RemoveMemberParams{CollectionID: collectionID, UserID: userID})
		if err != nil {
			return fmt.Errorf("remove member: %w", err)
		}
		if n == 0 {
			return &ValidationError{Field: "user", Message: "that user isn't a member"}
		}
		return nil
	})
}

// MoveItems moves items to another collection of their kind, with their
// copies, wishes, and provider matches. It moves all of them or none. It is
// for local operators.
func (s *Service) MoveItems(ctx context.Context, collectionID int64, itemIDs []int64) error {
	return s.tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		to, err := checkCollection(ctx, q, collectionID)
		if err != nil {
			return err
		}
		for _, id := range itemIDs {
			if err := moveItem(ctx, q, to, id); err != nil {
				return err
			}
		}
		return nil
	})
}

func moveItem(ctx context.Context, q *db.Queries, to db.Collection, id int64) error {
	item, err := q.GetItem(ctx, id)
	if err != nil {
		return fmt.Errorf("item %d: %w", id, notFound(err, "get item"))
	}
	if item.Kind != to.Kind {
		return &ValidationError{Field: "kind", Message: fmt.Sprintf(
			"%q is a %s item, and %s holds only %s items", item.Title, item.Kind, to.Name, to.Kind)}
	}
	refs, err := q.ExternalIDsByItem(ctx, id)
	if err != nil {
		return fmt.Errorf("external refs: %w", err)
	}
	for _, r := range refs {
		holder, found, err := findExternal(ctx, q, to.ID, &ExternalRef{Provider: r.Provider, ID: r.ExternalID})
		if err != nil {
			return err
		}
		if found && holder.ID != id {
			return &ValidationError{Field: "item", Message: fmt.Sprintf("%q is already in %s", item.Title, to.Name)}
		}
	}
	if _, err := q.MoveItem(ctx, db.MoveItemParams{CollectionID: to.ID, ID: id}); err != nil {
		return fmt.Errorf("move item: %w", err)
	}
	return nil
}
