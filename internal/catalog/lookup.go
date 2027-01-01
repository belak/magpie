package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
)

// ErrWrongRef is returned when a pasted link or ID isn't for the kind
// being looked up.
var ErrWrongRef = errors.New("that link isn't for this kind")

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
