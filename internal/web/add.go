package web

import (
	"encoding/json"
	"net/http"

	"github.com/belak/magpie/internal/catalog"
)

// itemFormData backs the add form and the edit item form. To is
// "collection" or "wishlist" on the add form and empty when editing.
type itemFormData struct {
	Action    string
	To        string
	Kind      catalog.Kind
	Kinds     []catalog.Kind
	Form      KindForm
	Title     string
	SortTitle string
	Year      string
	Notes     string
	Details   json.RawMessage

	Format      string
	CopyNotes   string
	CopyDetails json.RawMessage
	WantNote    string
	WantDetails json.RawMessage

	Errors formErrors
}

func destination(raw string) string {
	if raw == "wishlist" {
		return "wishlist"
	}
	return "collection"
}

// addForm builds the add form's data from a kind name, defaulting to the
// first registered kind.
func (s *server) addForm(name, to string) (itemFormData, bool) {
	kinds := s.cfg.Kinds.All()
	if name == "" && len(kinds) > 0 {
		name = kinds[0].Name()
	}
	kind, ok := s.cfg.Kinds.Get(name)
	form, formOK := s.cfg.Forms[name]
	if !ok || !formOK {
		return itemFormData{}, false
	}
	return itemFormData{
		Action: "/items",
		To:     destination(to),
		Kind:   kind,
		Kinds:  kinds,
		Form:   form,
	}, true
}

func (s *server) newItemPage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	data, ok := s.addForm(q.Get("kind"), q.Get("to"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	data.Title = q.Get("title")
	s.render(w, r, http.StatusOK, s.page(r, addHeading(data.To), addItemForm(data)))
}

// createItem adds an item with either a copy for the viewer's household or
// wishlist entries for it.
func (s *server) createItem(w http.ResponseWriter, r *http.Request) {
	data, ok := s.addForm(r.PostFormValue("kind"), r.PostFormValue("to"))
	if !ok {
		http.Error(w, "Unknown kind.", http.StatusBadRequest)
		return
	}
	in, errs := readItemForm(r, &data)
	householdID := viewerFrom(r.Context()).Household.ID

	// Every field is parsed even after an error, so the form comes back
	// with everything the person typed that was valid.
	var first *catalog.CopyInput
	var wants []catalog.WantInput
	if data.To == "collection" {
		data.Format = r.PostFormValue("format")
		data.CopyNotes = r.PostFormValue("copy_notes")
		details, err := data.Form.ParseCopy(catalog.Item{}, r.PostForm)
		errs.add(catalog.Retag(err, "copy_details"))
		data.CopyDetails = details
		first = &catalog.CopyInput{
			HouseholdID: householdID, Format: data.Format,
			Notes: data.CopyNotes, Details: details,
		}
	} else {
		data.WantNote = r.PostFormValue("want_note")
		parsed, err := data.Form.ParseWants(catalog.Item{}, r.PostForm)
		errs.add(catalog.Retag(err, "want_details"))
		for _, details := range parsed {
			wants = append(wants, catalog.WantInput{HouseholdID: householdID, Note: data.WantNote, Details: details})
		}
		if len(parsed) == 1 {
			data.WantDetails = parsed[0]
		}
	}
	if len(errs) > 0 {
		data.Errors = errs
		s.render(w, r, http.StatusUnprocessableEntity, s.page(r, addHeading(data.To), addItemForm(data)))
		return
	}

	item, err := s.cfg.Catalog.CreateItem(r.Context(), in, first, wants)
	if err != nil {
		errs, ok := formErrorsFor(err)
		if !ok {
			s.fail(w, r, err)
			return
		}
		data.Errors = errs
		s.render(w, r, http.StatusUnprocessableEntity, s.page(r, addHeading(data.To), addItemForm(data)))
		return
	}
	http.Redirect(w, r, itemPath(item.ID, ""), http.StatusSeeOther)
}

func addHeading(to string) string {
	if to == "wishlist" {
		return "Add to wishlist"
	}
	return "Add to collection"
}
