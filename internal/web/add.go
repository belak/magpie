package web

import (
	"encoding/json"
	"net/http"

	"github.com/belak/magpie/internal/catalog"
)

// itemFormData backs the add form and the edit item form.
type itemFormData struct {
	Action    string
	Kind      catalog.Kind
	Kinds     []catalog.Kind
	Form      KindForm
	Title     string
	SortTitle string
	Year      string
	Notes     string
	Details   json.RawMessage
	Errors    formErrors
	External  *catalog.ExternalRef // the picked match, carried in hidden fields
	Lookup    lookupData
}

// addForm builds the add form's data from a kind name, defaulting to the
// first registered kind.
func (s *server) addForm(name string) (itemFormData, bool) {
	kinds := s.cfg.Kinds.All()
	if name == "" && len(kinds) > 0 {
		name = kinds[0].Name()
	}
	kind, ok := s.cfg.Kinds.Get(name)
	form, formOK := s.cfg.Forms[name]
	if !ok || !formOK {
		return itemFormData{}, false
	}
	return itemFormData{Action: "/items", Kind: kind, Kinds: kinds, Form: form}, true
}

func (s *server) newItemPage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	data, ok := s.addForm(q.Get("kind"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	data.Title = q.Get("title")
	data.Lookup = s.lookup(r, data.Kind, data.Title)
	if isHTMX(r) && data.Lookup.Lookup != nil {
		// A pasted link was fetched: load the page filled in from it.
		if m := data.Lookup.Picked; m != nil {
			w.Header().Set("HX-Redirect", string(pickURL(data.Kind.Name(), *m)))
			return
		}
		s.render(w, r, http.StatusOK, lookupResults(data.Lookup))
		return
	}
	if m := data.Lookup.Picked; m != nil {
		prefill(&data, *m)
	}
	s.render(w, r, http.StatusOK, s.page(r, "Add an item", addItemForm(data)))
}

// createItem saves just the item; copies and wishlist entries are added on
// the item page.
func (s *server) createItem(w http.ResponseWriter, r *http.Request) {
	data, ok := s.addForm(r.PostFormValue("kind"))
	if !ok {
		http.Error(w, "Unknown kind.", http.StatusBadRequest)
		return
	}
	in, errs := readItemForm(r, &data)
	// Keep the picked match only if it's a well-formed ref for this kind's
	// provider.
	provider, externalID := r.PostFormValue("provider"), r.PostFormValue("external_id")
	if l, ok := s.cfg.Lookups[data.Kind.Name()]; ok {
		data.Lookup = lookupData{Lookup: l, Kind: data.Kind, Title: data.Title, Query: data.Title}
		if provider == l.Provider() && externalID != "" && l.IsRef(provider+":"+externalID) {
			data.External = &catalog.ExternalRef{Provider: provider, ID: externalID}
			in.External = data.External
			data.Lookup.Picked = &catalog.Match{Provider: provider, ID: externalID, Title: data.Title}
		}
	}
	if len(errs) > 0 {
		data.Errors = errs
		s.render(w, r, http.StatusUnprocessableEntity, s.page(r, "Add an item", addItemForm(data)))
		return
	}

	item, err := s.cfg.Catalog.CreateItem(r.Context(), in, nil, nil)
	if err != nil {
		errs, ok := formErrorsFor(err)
		if !ok {
			s.fail(w, r, err)
			return
		}
		data.Errors = errs
		s.render(w, r, http.StatusUnprocessableEntity, s.page(r, "Add an item", addItemForm(data)))
		return
	}
	http.Redirect(w, r, itemPath(item.ID, ""), http.StatusSeeOther)
}
