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

// lookupData is the add page's lookup panel: a search, its matches, or
// the match that was picked.
type lookupData struct {
	Lookup   catalog.Lookup
	Kind     catalog.Kind
	Query    string
	Matches  []catalog.Match
	Picked   *catalog.Match
	Existing *catalog.Item
	Message  string
	// Keep is carried on every lookup link and search, so the add page
	// stays what it was: adding an import line, say.
	Keep url.Values
}

// looksLikeLink reports whether search text is a link or path rather than
// words, so a link for the wrong provider isn't searched as text.
func looksLikeLink(s string) bool {
	return strings.Contains(s, "://") || (!strings.ContainsAny(s, " \t") && strings.Contains(s, ".") && strings.Contains(s, "/"))
}

// lookup runs the search or fetch the add page asked for. Provider trouble
// becomes a message in the panel, never an error page.
func (s *server) lookup(r *http.Request, kind catalog.Kind, title string, keep, q url.Values) lookupData {
	l, ok := s.cfg.Lookups[kind.Name()]
	if !ok {
		return lookupData{}
	}
	d := lookupData{Lookup: l, Kind: kind, Query: title, Keep: keep}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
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
			d.Message = s.lookupMessage(l, kind, catalog.ErrWrongRef)
			return d
		default:
			matches, err := l.Search(ctx, query)
			if err != nil {
				d.Message = s.lookupMessage(l, kind, err)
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
		d.Message = s.lookupMessage(l, kind, err)
		return d
	}
	if q.Has("lookup") {
		d.Matches = []catalog.Match{m}
		return d
	}
	d.Picked = &m
	item, err := s.cfg.Catalog.ItemByExternalID(r.Context(), m.Provider, m.ID)
	switch {
	case err == nil:
		d.Existing = &item
	case !errors.Is(err, catalog.ErrNotFound):
		s.cfg.Logger.Error("duplicate check failed", slogx.Err(err))
	}
	return d
}

func (s *server) lookupMessage(l catalog.Lookup, kind catalog.Kind, err error) string {
	switch {
	case errors.Is(err, catalog.ErrWrongRef):
		return "That link isn't for a " + kind.Label() + " item."
	case errors.Is(err, catalog.ErrNotFound):
		return l.ProviderLabel() + " has nothing for that link."
	}
	s.cfg.Logger.Warn("lookup failed", slogx.String("provider", l.Provider()), slogx.Err(err))
	return l.ProviderLabel() + " didn't answer. Enter it by hand instead."
}

// matchFields are the add form's fields a match can fill in.
var matchFields = []string{"title", "year", "sort_title", "artist", "season_count"}

// filledField names the hidden field holding what was filled into field.
func filledField(field string) string { return "filled." + field }

// readFilled reads what was filled into each of fields.
func readFilled(form url.Values, fields ...string) url.Values {
	filled := url.Values{}
	for _, field := range fields {
		filled.Set(field, form.Get(filledField(field)))
	}
	return filled
}

// fillFromMatch puts m's details in a submitted add form, replacing blank
// fields and ones that weren't typed. A detail m doesn't have is cleared.
func fillFromMatch(form url.Values, m catalog.Match) {
	for _, field := range matchFields {
		current := strings.TrimSpace(form.Get(field))
		if current != "" && current != strings.TrimSpace(form.Get(filledField(field))) {
			form.Del(filledField(field))
			continue
		}
		value := m.Values.Get(field)
		form.Set(field, value)
		form.Set(filledField(field), value)
	}
}

// prefill fills the add form from a picked match.
func prefill(data *itemFormData, m catalog.Match) {
	data.Title = m.Values.Get("title")
	data.Year = m.Values.Get("year")
	data.SortTitle = m.Values.Get("sort_title")
	data.Filled = m.Values
	if details, err := data.Form.ParseDetails(m.Values); err == nil {
		data.Details = details
	}
	data.External = &catalog.ExternalRef{Provider: m.Provider, ID: m.ID}
}
