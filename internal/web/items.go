package web

import (
	"net/http"
	"slices"
	"strconv"

	"github.com/belak/magpie/internal/catalog"
)

// collectionEditor is the open copy or wishlist form. Exactly one of Copy
// and Wish is set.
type collectionEditor struct {
	Copy *copyFormData
	Wish *wishFormData
	ID   int64 // the entry being edited, or 0 when adding
	At   int   // the unowned season it was opened from, or 0
}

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
	Editor     *collectionEditor     // nil when no form is open
	Focus      bool                  // move focus to the open form, or to the tables
	Draft      *addDraft             // set on the add page, where nothing is saved yet
}

// editsCopy reports whether c's row is showing its form.
func (d itemPageData) editsCopy(c catalog.Copy) bool {
	return d.Editor != nil && d.Editor.Copy != nil && d.Editor.ID == c.ID
}

func (d itemPageData) editsWish(w catalog.Want) bool {
	return d.Editor != nil && d.Editor.Wish != nil && d.Editor.ID == w.ID
}

// addsAt reports whether g is the unowned season whose row is showing a
// form.
func (d itemPageData) addsAt(g catalog.Group) bool {
	return d.Editor != nil && d.Editor.ID == 0 && g.Season > 0 && g.Season == d.Editor.At && len(g.Copies) == 0
}

// addsUnderHeader reports whether a form is open for a new entry that
// isn't tied to a season's row.
func (d itemPageData) addsUnderHeader() bool {
	return d.Editor != nil && d.Editor.ID == 0 && !slices.ContainsFunc(d.Groups, d.addsAt)
}

// onWishlist reports whether the viewer's household wants g's season, on
// its own or as part of the whole show.
func (d itemPageData) onWishlist(g catalog.Group) bool {
	return slices.ContainsFunc(d.Groups, func(o catalog.Group) bool {
		return (o.Season == g.Season || o.Season == 0) &&
			slices.ContainsFunc(o.Wants, func(w catalog.Want) bool { return w.HouseholdID == d.Household.ID })
	})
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
	n := 2 // format and actions
	if d.Draft == nil {
		n++ // owner
	}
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
	n := 2 // looking for and actions
	if d.Draft == nil {
		n++ // for
	}
	if d.seasonal() {
		n++
	}
	return n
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
		data.Focus = true
		s.render(w, r, http.StatusOK, itemCollection(data))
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
	data.Focus = true
	s.render(w, r, http.StatusOK, itemCollection(data))
}

// renderEditor shows both tables with a form open in them.
func (s *server) renderEditor(w http.ResponseWriter, r *http.Request, d itemPageData, editor collectionEditor) {
	d.Editor, d.Focus = &editor, true
	s.render(w, r, http.StatusOK, itemCollection(d))
}
