package web

import (
	"net/http"
	"strconv"

	"github.com/belak/magpie/internal/catalog"
)

// itemPageData is everything the item page shows.
type itemPageData struct {
	View       catalog.ItemView
	Kind       catalog.Kind
	Form       KindForm
	Households []catalog.Household
	Household  catalog.Household
	WantErrors formErrors
	Groups     []catalog.Group
	Lookup     catalog.Lookup        // nil when the kind has no lookup
	Refs       []catalog.ExternalRef // matches at Lookup's provider; only the full page loads them
}

// seasonal reports whether the tables need a season column.
func (d itemPageData) seasonal() bool {
	for _, g := range d.Groups {
		if g.Label != "" {
			return true
		}
	}
	return false
}

// hasSeasonRows reports whether the copies table lists seasons, which then
// show their own gap rows.
func (d itemPageData) hasSeasonRows() bool {
	for _, g := range d.Groups {
		if g.Season > 0 {
			return true
		}
	}
	return false
}

// groupOfWant finds the group holding a wishlist entry.
func (d itemPageData) groupOfWant(w catalog.Want) catalog.Group {
	for _, g := range d.Groups {
		for _, gw := range g.Wants {
			if gw.ID == w.ID {
				return g
			}
		}
	}
	return catalog.Group{}
}

// tracksRipped reports whether the copies table needs a Ripped column.
func (d itemPageData) tracksRipped() bool {
	_, applies := d.Kind.Ripped(nil)
	return applies
}

// copyColumns is how many columns the copies table has, for rows that span
// it.
func (d itemPageData) copyColumns() int {
	n := 3 // format, owner, actions
	if d.seasonal() {
		n++
	}
	if d.tracksRipped() {
		n++
	}
	return n
}

// wishColumns is how many columns the wishlist table has.
func (d itemPageData) wishColumns() int {
	if d.seasonal() {
		return 4
	}
	return 3
}

// groupOf finds the group holding a copy.
func (d itemPageData) groupOf(c catalog.Copy) catalog.Group {
	for _, g := range d.Groups {
		for _, gc := range g.Copies {
			if gc.ID == c.ID {
				return g
			}
		}
	}
	return catalog.Group{}
}

func (d itemPageData) ripped(c catalog.Copy) bool {
	ripped, _ := d.Kind.Ripped(c.Details)
	return ripped
}

func (d itemPageData) householdName(id int64) string {
	for _, h := range d.Households {
		if h.ID == id {
			if h.ID == d.Household.ID {
				return "Yours"
			}
			return h.Name
		}
	}
	return ""
}

// loadItem reads the {id} path value and the item, its kind, and its form.
func (s *server) loadItem(w http.ResponseWriter, r *http.Request) (itemPageData, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return itemPageData{}, false
	}
	view, err := s.cfg.Catalog.GetItem(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return itemPageData{}, false
	}
	return s.itemData(w, r, view)
}

func (s *server) itemData(w http.ResponseWriter, r *http.Request, view catalog.ItemView) (itemPageData, bool) {
	households, err := s.cfg.Catalog.Households(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return itemPageData{}, false
	}
	kind, ok := s.cfg.Kinds.Get(view.Item.Kind)
	if !ok {
		s.fail(w, r, catalog.ErrNotFound)
		return itemPageData{}, false
	}
	return itemPageData{
		View:       view,
		Kind:       kind,
		Form:       s.forms[kind.Name()],
		Households: households,
		Household:  viewerFrom(r.Context()).Household,
		Groups:     kind.Groups(view.Item, view.Copies, view.Wants),
		Lookup:     s.cfg.Lookups[kind.Name()],
	}, true
}

func (s *server) itemPage(w http.ResponseWriter, r *http.Request) {
	data, ok := s.loadItem(w, r)
	if !ok {
		return
	}
	w.Header().Add("Vary", "HX-Request, HX-History-Restore-Request")
	if isHTMX(r) && r.Header.Get("HX-History-Restore-Request") != "true" {
		s.render(w, r, http.StatusOK, itemCollection(data, nil, nil, true))
		return
	}
	if data.Lookup != nil {
		refs, err := s.cfg.Catalog.ExternalRefs(r.Context(), data.View.Item.ID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		for _, ref := range refs {
			if ref.Provider == data.Lookup.Provider() {
				data.Refs = append(data.Refs, ref)
			}
		}
	}
	s.render(w, r, http.StatusOK, s.page(r, data.View.Item.Title, itemPage(data)))
}

// renderSavedCollection reloads both tables after a successful mutation.
func (s *server) renderSavedCollection(w http.ResponseWriter, r *http.Request, itemID int64) {
	view, err := s.cfg.Catalog.GetItem(r.Context(), itemID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	data, ok := s.itemData(w, r, view)
	if !ok {
		return
	}
	s.render(w, r, http.StatusOK, itemCollection(data, nil, nil, true))
}
