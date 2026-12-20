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
	// Keep is carried on every lookup link and search, so the add page
	// stays what it was: adding an import line, say.
	Keep url.Values
}

// addURL is the add page with q, plus the parameters d keeps.
func (d lookupData) addURL(q url.Values) templ.SafeURL {
	q.Set("kind", d.Kind.Name())
	for k, v := range d.Keep {
		q[k] = v
	}
	return templ.SafeURL("/items/new?" + q.Encode())
}

// searchURL is the add page searching for query.
func (d lookupData) searchURL(query string) templ.SafeURL {
	return d.addURL(url.Values{"lookup": {query}})
}

// pickURL is the add page filled in from a match.
func (d lookupData) pickURL(m catalog.Match) templ.SafeURL {
	return d.addURL(url.Values{"pick": {m.Provider + ":" + m.ID}})
}

// looksLikeLink reports whether search text is a link or path rather than
// words, so a link for the wrong provider isn't searched as text.
func looksLikeLink(s string) bool {
	return strings.Contains(s, "://") || (!strings.ContainsAny(s, " \t") && strings.Contains(s, ".") && strings.Contains(s, "/"))
}

// lookup runs the search or fetch the add page asked for. Provider trouble
// becomes a message in the panel, never an error page.
func (s *server) lookup(r *http.Request, kind catalog.Kind, title string, keep url.Values) lookupData {
	l, ok := s.cfg.Lookups[kind.Name()]
	if !ok {
		return lookupData{}
	}
	d := lookupData{Lookup: l, Kind: kind, Title: title, Query: title, Keep: keep}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	q := r.URL.Query()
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
				d.Message = "No matches. Fill the form in below."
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
