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
	ViewerID   int64
	WantErrors formErrors
	Groups     []catalog.Group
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
			if h.ID == d.ViewerID {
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
	form, formOK := s.cfg.Forms[view.Item.Kind]
	if !ok || !formOK {
		s.fail(w, r, catalog.ErrNotFound)
		return itemPageData{}, false
	}
	return itemPageData{
		View:       view,
		Kind:       kind,
		Form:       form,
		Households: households,
		ViewerID:   viewerFrom(r.Context()).Household.ID,
		Groups:     kind.Groups(view.Item, view.Copies, view.Wants),
	}, true
}

func (s *server) itemPage(w http.ResponseWriter, r *http.Request) {
	data, ok := s.loadItem(w, r)
	if !ok {
		return
	}
	// An htmx Cancel asks for one panel back.
	if isHTMX(r) {
		switch r.URL.Query().Get("panel") {
		case "copies":
			s.render(w, r, http.StatusOK, copiesPanel(data))
			return
		case "wishlist":
			s.render(w, r, http.StatusOK, wishlistPanel(data))
			return
		}
	}
	s.render(w, r, http.StatusOK, s.page(r, data.View.Item.Title, itemPage(data)))
}
