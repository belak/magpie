// Package catalog is the domain core: items, the copies households own,
// and what households want. Kind-specific data is validated by Kind
// implementations in internal/kind.
package catalog

import (
	"encoding/json"
	"errors"
)

// Item is a thing in the world: a movie, a show, an album, a gadget.
type Item struct {
	ID        int64
	Kind      string
	Title     string
	SortTitle string
	Year      *int64
	Notes     string
	Details   json.RawMessage
}

// Copy is a specific physical thing a household owns.
type Copy struct {
	ID          int64
	ItemID      int64
	HouseholdID int64
	Format      string // "" when unset
	Notes       string
	Details     json.RawMessage
}

// Want records that a household is looking for an item, or a better copy
// of one.
type Want struct {
	ID          int64
	ItemID      int64
	HouseholdID int64
	Format      string // "" means any format
	Note        string
	Details     json.RawMessage
}

// Input is what a person entered for w, for adding it again.
func (w Want) Input() WantInput {
	return WantInput{HouseholdID: w.HouseholdID, Format: w.Format, Note: w.Note, Details: w.Details}
}

// FormatFulfills reports whether c is in the format w asks for.
func FormatFulfills(w Want, c Copy) bool {
	return w.Format == "" || w.Format == c.Format
}

// Household owns copies and wants. Several users can share one.
type Household struct {
	ID   int64
	Name string
}

// User is a login, keyed by its OIDC subject.
type User struct {
	ID          int64
	Subject     string
	Email       string
	Name        string
	HouseholdID *int64
}

// ExternalRef is the provider match an item came from.
type ExternalRef struct {
	Provider string // "tmdb", "musicbrainz"
	ID       string
}

func (r *ExternalRef) valid() bool {
	return r != nil && r.Provider != "" && r.ID != ""
}

// ItemView is an item with its copies and wants.
type ItemView struct {
	Item   Item
	Copies []Copy
	Wants  []Want
	Exact  bool // from Search: the search text is the whole title
}

// ErrNotFound is returned when a requested row doesn't exist.
var ErrNotFound = errors.New("not found")

// ErrInUse is returned when deleting an item that someone has a copy of or
// a wish for.
var ErrInUse = errors.New("item is in use")

// ValidationError reports a problem with one input field.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return e.Field + ": " + e.Message
}

// Retag moves a kind's "details" error to field, so a form holding item,
// copy, and want fields can tell them apart. Other errors pass through.
func Retag(err error, field string) error {
	var verr *ValidationError
	if errors.As(err, &verr) && verr.Field == "details" {
		return &ValidationError{Field: field, Message: verr.Message}
	}
	return err
}
