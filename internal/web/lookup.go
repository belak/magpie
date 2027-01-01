package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/belak/x/slogx"

	"github.com/belak/magpie/internal/catalog"
)

const (
	lookupTimeout = 10 * time.Second
	enterByHand   = "Enter it by hand instead."
)

// lookupData is what a provider has: a search's matches, or the match that
// was picked.
type lookupData struct {
	Lookup   catalog.Lookup
	Query    string
	Matches  []catalog.Match
	Picked   *catalog.Match
	Existing *catalog.Item
	Message  string
}

// looksLikeLink reports whether search text is a link or path rather than
// words, so a link for the wrong provider isn't searched as text.
func looksLikeLink(s string) bool {
	return strings.Contains(s, "://") || (!strings.ContainsAny(s, " \t") && strings.Contains(s, ".") && strings.Contains(s, "/"))
}

// lookup runs the search or fetch the add page asked for, checking a picked
// match against a collection. Provider trouble becomes a message on the
// page, never an error page.
func (s *server) lookup(r *http.Request, kind catalog.Kind, collectionID int64, q url.Values) lookupData {
	l, ok := s.cfg.Lookups[kind.Name()]
	if !ok {
		return lookupData{}
	}
	d := lookupData{Lookup: l}

	ctx, cancel := context.WithTimeout(r.Context(), lookupTimeout)
	defer cancel()

	ref := q.Get("pick")
	if q.Has("lookup") {
		query := strings.TrimSpace(q.Get("lookup"))
		d.Query = query
		switch {
		case query == "":
			return d
		case l.IsRef(query):
			ref = query
		case looksLikeLink(query):
			d.Message = s.lookupMessage(l, kind, catalog.ErrWrongRef, enterByHand)
			return d
		default:
			matches, err := l.Search(ctx, query)
			if err != nil {
				d.Message = s.lookupMessage(l, kind, err, enterByHand)
			} else if len(matches) == 0 {
				d.Message = "No matches. Enter it by hand instead."
			}
			d.Matches = matches
			return d
		}
	}
	if ref == "" {
		return d
	}

	m, err := l.Fetch(ctx, ref)
	if err != nil {
		d.Message = s.lookupMessage(l, kind, err, enterByHand)
		return d
	}
	if q.Has("lookup") {
		d.Matches = []catalog.Match{m}
		return d
	}
	d.Picked = &m
	item, err := s.catalog(r).ItemByExternalID(r.Context(), collectionID, m.Provider, m.ID)
	switch {
	case err == nil:
		d.Existing = &item
	case !errors.Is(err, catalog.ErrNotFound):
		s.cfg.Logger.Error("duplicate check failed", slogx.Err(err))
	}
	return d
}

// lookupMessage explains a failed lookup. instead is what to do when the
// provider didn't answer.
func (s *server) lookupMessage(l catalog.Lookup, kind catalog.Kind, err error, instead string) string {
	switch {
	case errors.Is(err, catalog.ErrWrongRef):
		return "That link isn't for a " + kind.Label() + " item."
	case errors.Is(err, catalog.ErrNotFound):
		return l.ProviderLabel() + " has nothing for that link."
	}
	s.cfg.Logger.Warn("lookup failed", slogx.String("provider", l.Provider()), slogx.Err(err))
	return l.ProviderLabel() + " didn't answer. " + instead
}
