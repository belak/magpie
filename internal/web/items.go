package web

import (
	"cmp"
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
	At   int   // the season whose row a new copy was opened from, or 0
}

// itemPageData is everything the item page shows.
type itemPageData struct {
	View   catalog.ItemView
	Kind   catalog.Kind
	Form   KindForm
	Groups []catalog.Group
	Lookup catalog.Lookup        // nil when the kind has no lookup
	Refs   []catalog.ExternalRef // matches at Lookup's provider; only the full page loads them
	Editor *collectionEditor     // nil when no form is open
	Focus  bool                  // move focus to the open form, or to the tables
}

// editsCopy reports whether c's row is showing its form.
func (d itemPageData) editsCopy(c catalog.Copy) bool {
	return d.Editor != nil && d.Editor.Copy != nil && d.Editor.ID == c.ID
}

func (d itemPageData) editsWish(w catalog.Want) bool {
	return d.Editor != nil && d.Editor.Wish != nil && d.Editor.ID == w.ID
}

// owns reports whether there's a copy in g.
func (d itemPageData) owns(g catalog.Group) bool { return len(g.Copies) > 0 }

// member reports whether the viewer can change the item.
func (d itemPageData) member() bool { return d.View.Collection.Member }

// inUse reports whether the item has a copy or wish.
func (d itemPageData) inUse() bool { return len(d.View.Copies)+len(d.View.Wants) > 0 }

// addsAt reports whether g is the season showing the form for a new copy.
func (d itemPageData) addsAt(g catalog.Group) bool {
	return d.Editor != nil && d.Editor.Copy != nil && d.Editor.ID == 0 && g.Season > 0 && g.Season == d.Editor.At && !d.owns(g)
}

// copyRun is one group in the copies table, or several seasons in a row without
// copies.
type copyRun struct {
	catalog.Group
	Last int // the last season of several, or 0
}

// copyRuns is Groups with unowned seasons folded together.
func (d itemPageData) copyRuns() []copyRun {
	var runs []copyRun
	end := 0 // the last season of a run that can still grow, or 0
	for _, g := range d.Groups {
		folds := g.Season > 0 && len(g.Copies) == 0 && !d.addsAt(g)
		switch {
		case folds && end > 0 && g.Season == end+1:
			runs[len(runs)-1].Last = g.Season
		default:
			runs = append(runs, copyRun{Group: g})
		}
		end = 0
		if folds {
			end = g.Season
		}
	}
	return runs
}

// addsUnderHeader reports whether a form is open for a new entry that
// isn't tied to a season's row.
func (d itemPageData) addsUnderHeader() bool {
	return d.Editor != nil && d.Editor.ID == 0 && !slices.ContainsFunc(d.Groups, d.addsAt)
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

// hasCopyRows reports whether the copies table has anything to list: a
// copy, or a season to add one for.
func (d itemPageData) hasCopyRows() bool {
	return len(d.View.Copies) > 0 || slices.ContainsFunc(d.Groups, func(g catalog.Group) bool { return g.Season > 0 })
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

// hasFormats reports whether a kind's copies come in formats. Those that
// don't have only a note.
func hasFormats(kind catalog.Kind) bool { return len(kind.Formats()) > 0 }

// copyLabel names a copy: its format, or its note for a kind without them.
func (d itemPageData) copyLabel(c catalog.Copy) string {
	if hasFormats(d.Kind) {
		return formatText(c)
	}
	return cmp.Or(c.Notes, "No note")
}

// wishLabel names a wish: its format and note, or only its note.
func (d itemPageData) wishLabel(w catalog.Want) string {
	if hasFormats(d.Kind) {
		return lookingFor(w)
	}
	return cmp.Or(w.Note, "No note")
}

// tracksRipped reports whether the copies table needs a Ripped column.
func (d itemPageData) tracksRipped() bool {
	_, applies := d.Kind.Ripped(nil)
	return applies
}

// copyColumns is how many columns the copies table has, for rows that span
// it.
func (d itemPageData) copyColumns() int {
	n := d.unownedSpan()
	if d.seasonal() {
		n++
	}
	if d.member() {
		n++ // actions
	}
	return n
}

// unownedSpan is how many columns say there's no copy of a season: all but
// the season and actions.
func (d itemPageData) unownedSpan() int {
	if d.tracksRipped() {
		return 2
	}
	return 1
}

// wishColumns is how many columns the wishlist table has when a form is
// open in it.
func (d itemPageData) wishColumns() int {
	n := 2 // looking for or note, and actions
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

// loadItem reads the {id} path value and the item, its kind, and its form,
// for showing it.
func (s *server) loadItem(w http.ResponseWriter, r *http.Request) (itemPageData, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.NotFound(w, r)
		return itemPageData{}, false
	}
	view, err := s.catalog(r).GetItem(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return itemPageData{}, false
	}
	return s.itemData(w, r, view)
}

// loadMemberItem is loadItem for changing the item: it's a 404 unless the
// viewer is a member of its collection.
func (s *server) loadMemberItem(w http.ResponseWriter, r *http.Request) (itemPageData, bool) {
	d, ok := s.loadItem(w, r)
	if ok && !d.member() {
		http.NotFound(w, r)
		return itemPageData{}, false
	}
	return d, ok
}

func (s *server) itemData(w http.ResponseWriter, r *http.Request, view catalog.ItemView) (itemPageData, bool) {
	kind, ok := s.cfg.Kinds.Get(view.Item.Kind)
	if !ok {
		s.fail(w, r, catalog.ErrNotFound)
		return itemPageData{}, false
	}
	lookup, _ := s.cfg.Catalog.Lookup(kind.Name())
	return itemPageData{
		View:   view,
		Kind:   kind,
		Form:   s.forms[kind.Name()],
		Groups: kind.Groups(view.Item, view.Copies, view.Wants),
		Lookup: lookup,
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
	var err error
	if data.Refs, err = s.lookupRefs(r, data); err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, s.page(r, data.View.Item.Title, itemPage(data)))
}

// lookupRefs returns the item's matches at its kind's provider.
func (s *server) lookupRefs(r *http.Request, d itemPageData) ([]catalog.ExternalRef, error) {
	if d.Lookup == nil {
		return nil, nil
	}
	refs, err := s.catalog(r).ExternalRefs(r.Context(), d.View.Item.ID)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(refs, func(ref catalog.ExternalRef) bool {
		return ref.Provider != d.Lookup.Provider()
	}), nil
}

// renderSavedCollection reloads both tables after a successful mutation.
func (s *server) renderSavedCollection(w http.ResponseWriter, r *http.Request, itemID int64) {
	view, err := s.catalog(r).GetItem(r.Context(), itemID)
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
