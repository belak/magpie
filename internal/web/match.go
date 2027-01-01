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
	Kind        catalog.Kind
	Collection  catalog.Collection
	Collections []catalog.Collection // the viewer's, to switch between
	Lookup      catalog.Lookup
	Query       string
	Pending     bool // the page loads the matches itself
	Message     string
	Rows        []matchRow
}

// matchRow is one match, and the item already holding it, if any.
type matchRow struct {
	Match catalog.Match
	Item  *resultRow
}

func (m matchRow) url(collectionID int64) templ.SafeURL {
	if m.Item != nil {
		return existingURL(m.Item.Item.ID)
	}
	return setupURL(url.Values{
		"collection": {idText(collectionID)}, "pick": {m.Match.Provider + ":" + m.Match.ID},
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
func byHandURL(collectionID int64, title string) templ.SafeURL {
	q := url.Values{"collection": {idText(collectionID)}}
	if title != "" {
		q.Set("title", title)
	}
	return setupURL(q)
}

// handTitle is the search text as a title, unless it's a link.
func (d matchPageData) handTitle() string {
	if catalog.LooksLikeLink(d.Query) {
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
	form, ok := s.chooseCollection(w, r)
	if !ok {
		return
	}
	kind := form.Kind
	lookup, ok := s.cfg.Catalog.Lookup(kind.Name())
	if !ok {
		http.Redirect(w, r, string(byHandURL(form.Collection.ID, searchedTitle(q))), http.StatusSeeOther)
		return
	}
	if pick := q.Get("pick"); pick != "" && !q.Has("lookup") {
		http.Redirect(w, r, string(setupURL(url.Values{"collection": {idText(form.Collection.ID)}, "pick": {pick}})), http.StatusSeeOther)
		return
	}

	data := matchPageData{
		Kind: kind, Collection: form.Collection, Collections: form.Collections,
		Lookup: lookup, Query: strings.TrimSpace(q.Get("title")),
	}
	if q.Has("lookup") {
		data.Query = strings.TrimSpace(q.Get("lookup"))
		found, err := s.catalog(r).FindMatches(r.Context(), form.Collection.ID, data.Query)
		if err != nil {
			if data.Message, ok = s.lookupMessage(lookup, kind, err, enterByHand); !ok {
				s.fail(w, r, err)
				return
			}
		} else if len(found) == 0 && data.Query != "" {
			data.Message = "No matches. " + enterByHand
		}
		for _, f := range found {
			row := matchRow{Match: f.Match}
			if f.Item != nil {
				item := newResultRow(*f.Item, kind)
				row.Item = &item
			}
			data.Rows = append(data.Rows, row)
		}
	} else {
		data.Pending = data.Query != ""
	}

	w.Header().Set("Vary", "HX-Request, HX-History-Restore-Request")
	if isFragment(r) {
		s.render(w, r, http.StatusOK, matchFragment(data))
		return
	}
	s.render(w, r, http.StatusOK, s.page(r, "Add an item", matchPageView(data)))
}
