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
}

// viewerWant is the viewer's household's want, if any.
func (d itemPageData) viewerWant() (catalog.Want, bool) {
	for _, w := range d.View.Wants {
		if w.HouseholdID == d.ViewerID {
			return w, true
		}
	}
	return catalog.Want{}, false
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
	}, true
}

func (s *server) itemPage(w http.ResponseWriter, r *http.Request) {
	data, ok := s.loadItem(w, r)
	if !ok {
		return
	}
	s.render(w, r, http.StatusOK, s.page(r, data.View.Item.Title, itemPage(data)))
}
