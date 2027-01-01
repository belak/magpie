package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ErrWrongRef is returned when a pasted link or ID isn't for the kind
// being looked up.
var ErrWrongRef = errors.New("that link isn't for this kind")

// ErrNoLookup is returned for a kind that no provider is set up for.
var ErrNoLookup = errors.New("no lookup for this kind")

// lookupTimeout is how long a provider has to answer.
const lookupTimeout = 10 * time.Second

// Match is one provider result.
type Match struct {
	Provider string
	ID       string
	Title    string
	Meta     string // "1974 · 6 seasons", "1996 · Andrea Bocelli"
	Year     *int64
	Details  json.RawMessage // the new item's, as its kind stores them
}

// Lookup finds matches for a kind at a metadata provider.
type Lookup interface {
	Provider() string      // stored with the item: "tmdb", "musicbrainz"
	ProviderLabel() string // shown to people: "TMDB", "MusicBrainz"
	// IsRef reports whether search text is a link or ID to Fetch rather
	// than words to Search.
	IsRef(s string) bool
	Search(ctx context.Context, query string) ([]Match, error)
	Fetch(ctx context.Context, ref string) (Match, error)
	// PageURL is a match's page on the provider's site, for checking
	// which of several similar results is the right one.
	PageURL(id string) string
}

// Year is the first four characters of a provider date, or "".
func Year(date string) string {
	if len(date) < 4 {
		return ""
	}
	return date[:4]
}

// YearNumber is the year of a provider date, or nil.
func YearNumber(date string) *int64 {
	year, err := strconv.ParseInt(Year(date), 10, 64)
	if err != nil {
		return nil
	}
	return &year
}

// Found is a match, and the collection's item that already holds it.
type Found struct {
	Match Match
	Item  *ItemView
}

// ProviderError means a provider didn't answer.
type ProviderError struct {
	Provider string // its label
	Err      error
}

func (e *ProviderError) Error() string { return fmt.Sprintf("%s didn't answer: %v", e.Provider, e.Err) }

func (e *ProviderError) Unwrap() error { return e.Err }

// WithLookups sets where to find matches, by kind.
func (s *Service) WithLookups(lookups map[string]Lookup) *Service {
	c := *s
	c.lookups = lookups
	return &c
}

// Lookup is where matches for a kind come from, if anywhere.
func (s *Service) Lookup(kind string) (Lookup, bool) {
	l, ok := s.lookups[kind]
	return l, ok
}

// FindMatches searches the provider for a collection's kind. A link or ID
// finds its one match, or returns ErrNotFound or ErrWrongRef.
func (s *Service) FindMatches(ctx context.Context, collectionID int64, text string) ([]Found, error) {
	l, err := s.collectionLookup(ctx, collectionID)
	if err != nil {
		return nil, err
	}
	text = strings.TrimSpace(text)
	switch {
	case text == "":
		return nil, nil
	case l.IsRef(text):
		found, err := s.FetchMatch(ctx, collectionID, text)
		if err != nil {
			return nil, err
		}
		return []Found{found}, nil
	case LooksLikeLink(text):
		return nil, ErrWrongRef
	}
	matches, err := askProvider(ctx, l, text, l.Search)
	if err != nil {
		return nil, err
	}
	return s.markFound(ctx, collectionID, l, matches)
}

// FetchMatch gets the match that a link or ID is for. It returns ErrNotFound
// if the provider has nothing there, and ErrWrongRef if it's not for the
// collection's kind.
func (s *Service) FetchMatch(ctx context.Context, collectionID int64, ref string) (Found, error) {
	l, err := s.collectionLookup(ctx, collectionID)
	if err != nil {
		return Found{}, err
	}
	m, err := askProvider(ctx, l, ref, l.Fetch)
	if err != nil {
		return Found{}, err
	}
	found, err := s.markFound(ctx, collectionID, l, []Match{m})
	if err != nil {
		return Found{}, err
	}
	return found[0], nil
}

func (s *Service) collectionLookup(ctx context.Context, collectionID int64) (Lookup, error) {
	c, err := s.Collection(ctx, collectionID)
	if err != nil {
		return nil, err
	}
	l, ok := s.Lookup(c.Kind)
	if !ok {
		return nil, ErrNoLookup
	}
	return l, nil
}

// askProvider calls a Lookup's Search or Fetch. Any error that isn't an
// answer becomes a ProviderError.
func askProvider[T any](ctx context.Context, l Lookup, text string, ask func(context.Context, string) (T, error)) (T, error) {
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	out, err := ask(ctx, text)
	if err != nil && !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrWrongRef) {
		err = &ProviderError{Provider: l.ProviderLabel(), Err: err}
	}
	return out, err
}

// markFound pairs matches with the collection's items that hold them.
func (s *Service) markFound(ctx context.Context, collectionID int64, l Lookup, matches []Match) ([]Found, error) {
	if len(matches) == 0 {
		return nil, nil
	}
	ids := make([]string, len(matches))
	for i, m := range matches {
		ids[i] = m.ID
	}
	existing, err := s.ItemsByExternalIDs(ctx, collectionID, l.Provider(), ids)
	if err != nil {
		return nil, err
	}
	found := make([]Found, len(matches))
	for i, m := range matches {
		found[i].Match = m
		if view, ok := existing[m.ID]; ok {
			found[i].Item = &view
		}
	}
	return found, nil
}

// LooksLikeLink reports whether search text is a link or path rather than
// words, so a link for the wrong provider isn't searched as text.
func LooksLikeLink(s string) bool {
	return strings.Contains(s, "://") || (!strings.ContainsAny(s, " \t") && strings.Contains(s, ".") && strings.Contains(s, "/"))
}
