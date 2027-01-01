package catalog

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Kind validates and describes the kind-specific JSON of items, copies,
// and wants. Validate methods return normalized JSON or a
// *ValidationError.
type Kind interface {
	Name() string  // stored in items.kind
	Label() string // shown to people
	Formats() []string
	ValidateDetails(raw json.RawMessage) (json.RawMessage, error)
	ValidateCopy(raw json.RawMessage) (json.RawMessage, error)
	ValidateWant(raw json.RawMessage) (json.RawMessage, error)
	// CopyDetails is a new copy's details. season is 0 when not seasonal.
	CopyDetails(season int, ripped bool) (json.RawMessage, error)
	// WantDetails is a new wish's details. Season 0 is the whole item.
	WantDetails(season int) (json.RawMessage, error)
	SearchText(details json.RawMessage) []string
	// Summary describes an item's copies and wants: a part per
	// format owned, then one per format wanted.
	Summary(item Item, copies []Copy, wants []Want) []SummaryPart
	// WorthUpgrading reports whether a copy in format is one to replace
	// with a better one, like a DVD of a movie.
	WorthUpgrading(format string) bool
	// Fulfills reports whether adding a copy satisfies a wish for item.
	// owned is all its copies, including added.
	Fulfills(item Item, want Want, added Copy, owned []Copy) bool
	// Seasonal reports whether each copy is one season, as for TV.
	Seasonal() bool
	// Groups splits copies and wishlist entries into table rows: one group
	// per season for TV, a single unlabeled group otherwise.
	Groups(item Item, copies []Copy, wants []Want) []Group
	// Ripped reports a copy's ripped flag, and whether the kind tracks one.
	Ripped(copyDetails json.RawMessage) (ripped, applies bool)
	// SetRipped returns a copy's details with its ripped flag changed.
	SetRipped(copyDetails json.RawMessage, ripped bool) (json.RawMessage, error)
	// Byline is extra detail for an item's meta line, like a music artist.
	Byline(details json.RawMessage) string
}

// SummaryPart is one piece of an item's summary: copies in one format, with what
// still needs doing, or a format that's wanted.
type SummaryPart struct {
	Text      string // "DVD", "Blu-ray S1-3", "Any format, all seasons"
	Format    bool   // Text names copies in one format
	Upgrade   bool   // the format is worth upgrading
	NotRipped string // what of those copies isn't ripped: "not ripped", "not ripped: S3"
}

// Group is one labeled slot in an item's tables: a TV season, or the whole
// item for kinds without seasons.
type Group struct {
	Label  string // "1", "2", "All"; "" for the single group
	Season int    // for pre-filling add links; 0 when not seasonal
	Copies []Copy
	Wants  []Want
}

// Seasons lists the seasons an item's details give it, or nil.
func Seasons(kind Kind, item Item) []int {
	var seasons []int
	for _, g := range kind.Groups(item, nil, nil) {
		if g.Season > 0 {
			seasons = append(seasons, g.Season)
		}
	}
	return seasons
}

// Registry holds the known kinds in registration order.
type Registry struct {
	kinds  []Kind
	byName map[string]Kind
}

// NewRegistry builds a registry from kinds.
func NewRegistry(kinds ...Kind) *Registry {
	r := &Registry{kinds: kinds, byName: make(map[string]Kind, len(kinds))}
	for _, k := range kinds {
		r.byName[k.Name()] = k
	}
	return r
}

// Get looks up a kind by name.
func (r *Registry) Get(name string) (Kind, bool) {
	k, ok := r.byName[name]
	return k, ok
}

// All returns every kind in registration order.
func (r *Registry) All() []Kind {
	return r.kinds
}

// SortTitle drops a leading article so "The Firm" sorts under F.
func SortTitle(title string) string {
	title = strings.TrimSpace(title)
	for _, article := range []string{"the ", "a ", "an "} {
		if len(title) <= len(article) || !strings.EqualFold(title[:len(article)], article) {
			continue
		}
		if rest := strings.TrimSpace(title[len(article):]); rest != "" {
			return rest
		}
	}
	return title
}

// DecodeStrict decodes kind JSON into v, rejecting unknown fields. Empty
// input and null decode as {}.
func DecodeStrict(raw json.RawMessage, v any) error {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		raw = []byte("{}")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return &ValidationError{Field: "details", Message: err.Error()}
	}
	return nil
}

// SeasonRanges formats season numbers as "S1-3, S5-6".
func SeasonRanges(seasons []int) string {
	sorted := slices.Clone(seasons)
	slices.Sort(sorted)
	sorted = slices.Compact(sorted)

	var parts []string
	for i := 0; i < len(sorted); {
		j := i
		for j+1 < len(sorted) && sorted[j+1] == sorted[j]+1 {
			j++
		}
		if i == j {
			parts = append(parts, fmt.Sprintf("S%d", sorted[i]))
		} else {
			parts = append(parts, fmt.Sprintf("S%d-%d", sorted[i], sorted[j]))
		}
		i = j + 1
	}
	return strings.Join(parts, ", ")
}
