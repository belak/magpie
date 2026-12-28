package web

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/belak/magpie/internal/catalog"
)

// matchPageData is the match list: what a provider has for the search text.
type matchPageData struct {
	Kind    catalog.Kind
	Kinds   []catalog.Kind
	Lookup  catalog.Lookup
	Query   string
	Pending bool // the page loads the matches itself
	Message string
	Rows    []matchRow
}

// matchRow is one match, and the item already holding it, if any.
type matchRow struct {
	Match catalog.Match
	Item  *resultRow
}

func (m matchRow) url(kind string) templ.SafeURL {
	if m.Item != nil {
		return existingURL(m.Item.Item.ID)
	}
	return setupURL(url.Values{
		"kind": {kind}, "pick": {m.Match.Provider + ":" + m.Match.ID},
		// In case the provider doesn't answer the second time.
		"title": {m.Match.Title},
	})
}

func setupURL(q url.Values) templ.SafeURL {
	return templ.SafeURL("/items/new/setup?" + q.Encode())
}

// existingURL opens the setup page for an item already in the catalog.
func existingURL(itemID int64) templ.SafeURL {
	return setupURL(url.Values{"item": {strconv.FormatInt(itemID, 10)}})
}

// byHandURL opens the setup page for a title without a match.
func byHandURL(kind, title string) templ.SafeURL {
	q := url.Values{"kind": {kind}}
	if title != "" {
		q.Set("title", title)
	}
	return setupURL(q)
}

// handTitle is the search text as a title, unless it's a link.
func (d matchPageData) handTitle() string {
	if looksLikeLink(d.Query) {
		return ""
	}
	return d.Query
}

// countText is what to announce once the matches are in.
func (d matchPageData) countText() string {
	switch {
	case d.Message != "":
		return d.Message
	case len(d.Rows) == 1:
		return "1 match"
	case len(d.Rows) > 0:
		return strconv.Itoa(len(d.Rows)) + " matches"
	}
	return ""
}

// matchPage lists a provider's matches for the search text. Kinds without a
// provider go straight to entering the title by hand.
func (s *server) matchPage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	form, ok := s.addForm(r, q.Get("kind"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	kind := form.Kind
	lookup, ok := s.cfg.Lookups[kind.Name()]
	if !ok {
		http.Redirect(w, r, string(byHandURL(kind.Name(), searchedTitle(q))), http.StatusSeeOther)
		return
	}
	if pick := q.Get("pick"); pick != "" && !q.Has("lookup") {
		http.Redirect(w, r, string(setupURL(url.Values{"kind": {kind.Name()}, "pick": {pick}})), http.StatusSeeOther)
		return
	}

	data := matchPageData{Kind: kind, Kinds: form.Kinds, Lookup: lookup, Query: strings.TrimSpace(q.Get("title"))}
	if q.Has("lookup") {
		found := s.lookup(r, kind, q)
		data.Query, data.Message = found.Query, found.Message
		rows, err := s.matchRows(r, kind, lookup, found.Matches)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		data.Rows = rows
	} else {
		data.Pending = data.Query != ""
	}

	w.Header().Set("Vary", "HX-Request, HX-History-Restore-Request")
	if isHTMX(r) && r.Header.Get("HX-History-Restore-Request") != "true" {
		s.render(w, r, http.StatusOK, matchFragment(data))
		return
	}
	s.render(w, r, http.StatusOK, s.page(r, "Add an item", matchPageView(data)))
}

// matchRows marks the matches that are already in the catalog.
func (s *server) matchRows(r *http.Request, kind catalog.Kind, lookup catalog.Lookup, matches []catalog.Match) ([]matchRow, error) {
	if len(matches) == 0 {
		return nil, nil
	}
	ids := make([]string, len(matches))
	for i, m := range matches {
		ids[i] = m.ID
	}
	existing, err := s.cfg.Catalog.ItemsByExternalIDs(r.Context(), lookup.Provider(), ids)
	if err != nil {
		return nil, err
	}
	households, err := s.cfg.Catalog.Households(r.Context())
	if err != nil {
		return nil, err
	}
	rows := make([]matchRow, len(matches))
	for i, m := range matches {
		rows[i].Match = m
		if view, ok := existing[m.ID]; ok {
			row := newResultRow(view, kind, searchForm{Households: households}, viewerFrom(r.Context()).Household.ID)
			rows[i].Item = &row
		}
	}
	return rows, nil
}
