package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/belak/x/slogx"

	"github.com/belak/magpie/internal/catalog"
)

// lookupData is the add page's lookup panel: a search, its matches, or
// the match that was picked.
type lookupData struct {
	Lookup   catalog.Lookup
	Kind     catalog.Kind
	Title    string // the add form's title, kept on every link
	Query    string
	Matches  []catalog.Match
	Picked   *catalog.Match
	Existing *catalog.Item
	Message  string
}

// lookupURL is the add page searching for query.
func lookupURL(kind, title, query string) templ.SafeURL {
	return templ.SafeURL(string(newItemURL(kind, title)) + "&lookup=" + url.QueryEscape(query))
}

// pickURL is the add page filled in from a match.
func pickURL(kind, title string, m catalog.Match) templ.SafeURL {
	return templ.SafeURL(string(newItemURL(kind, title)) + "&pick=" + url.QueryEscape(m.Provider+":"+m.ID))
}

// lookup runs the search or fetch the add page asked for. Provider trouble
// becomes a message in the panel, never an error page.
func (s *server) lookup(r *http.Request, kind catalog.Kind, title string) lookupData {
	l, ok := s.cfg.Lookups[kind.Name()]
	if !ok {
		return lookupData{}
	}
	d := lookupData{Lookup: l, Kind: kind, Title: title, Query: title}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	q := r.URL.Query()
	ref := q.Get("pick")
	if query := strings.TrimSpace(q.Get("lookup")); query != "" {
		d.Query = query
		if !l.IsRef(query) {
			matches, err := l.Search(ctx, query)
			if err != nil {
				d.Message = s.lookupMessage(l, kind, err)
			} else if len(matches) == 0 {
				d.Message = "No matches. Fill the form in below."
			}
			d.Matches = matches
			return d
		}
		ref = query
	}
	if ref == "" {
		return d
	}

	m, err := l.Fetch(ctx, ref)
	if err != nil {
		d.Message = s.lookupMessage(l, kind, err)
		return d
	}
	d.Picked = &m
	if item, err := s.cfg.Catalog.ItemByExternalID(r.Context(), m.Provider, m.ID); err == nil {
		d.Existing = &item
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
	return l.ProviderLabel() + " didn't answer. Fill the form in below."
}

// prefill fills the add form from a picked match.
func prefill(data *itemFormData, m catalog.Match) {
	data.Title = m.Values.Get("title")
	data.Year = m.Values.Get("year")
	data.SortTitle = m.Values.Get("sort_title")
	if details, err := data.Form.ParseDetails(m.Values); err == nil {
		data.Details = details
	}
	data.External = &catalog.ExternalRef{Provider: m.Provider, ID: m.ID}
}
