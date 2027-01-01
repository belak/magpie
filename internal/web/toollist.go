package web

import (
	"net/http"

	"github.com/a-h/templ"

	"github.com/belak/magpie/internal/catalog"
)

// toolRow is one copy or suggestion in a tool's list. Acting on a row
// replaces only that row, so the rest of the list stays where it is.
type toolRow struct {
	ID     string // its element, unique to the page
	Item   catalog.Item
	Meta   string
	Text   string
	Status string // what became of it, beside its actions
	Focus  bool   // focus Status, when there's no action left to focus
}

// itemMeta is the metaLine of an item whose kind isn't at hand.
func (s *server) itemMeta(item catalog.Item) string {
	kind, ok := s.cfg.Kinds.Get(item.Kind)
	if !ok {
		return ""
	}
	return metaLine(item, kind)
}

// eachItem calls fn with every item matching q and its kind.
func (s *server) eachItem(r *http.Request, q catalog.SearchQuery, fn func(catalog.ItemView, catalog.Kind)) error {
	views, err := s.catalog(r).Search(r.Context(), q)
	if err != nil {
		return err
	}
	for _, view := range views {
		if kind, ok := s.cfg.Kinds.Get(view.Item.Kind); ok {
			fn(view, kind)
		}
	}
	return nil
}

// respondRow sends a row that changed, or without scripts goes back to the
// list at next.
func (s *server) respondRow(w http.ResponseWriter, r *http.Request, row templ.Component, next string) {
	if isFragment(r) {
		s.render(w, r, http.StatusOK, row)
		return
	}
	http.Redirect(w, r, next, http.StatusSeeOther)
}

// collectionFilter is the collection a list is filtered by, or 0. Only the
// viewer's own are choices.
func (s *server) collectionFilter(r *http.Request) int64 {
	c, _ := viewerFrom(r.Context()).member(parseID(r.URL.Query().Get("collection")))
	return c.ID
}

// isFragment reports whether htmx wants part of a page, not a full one.
func isFragment(r *http.Request) bool {
	return isHTMX(r) && r.Header.Get("HX-History-Restore-Request") != "true"
}
