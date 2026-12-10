package web

import (
	"encoding/json"
	"net/http"

	"github.com/belak/magpie/internal/catalog"
)

// itemFormData backs the new and edit item forms. Copy and want fields
// only show on the new form.
type itemFormData struct {
	Action    string
	New       bool
	Kind      catalog.Kind
	Form      KindForm
	Title     string
	SortTitle string
	Year      string
	Notes     string
	Details   json.RawMessage

	Own         bool
	Format      string
	CopyNotes   string
	CopyDetails json.RawMessage
	Want        bool
	WantNote    string
	WantDetails json.RawMessage

	Errors formErrors
}

func (s *server) newItemPage(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("kind")
	if name == "" {
		s.render(w, r, http.StatusOK, s.page(r, "Add", kindPicker(s.cfg.Kinds.All())))
		return
	}
	kind, ok := s.cfg.Kinds.Get(name)
	if !ok {
		http.NotFound(w, r)
		return
	}
	form, ok := s.cfg.Forms[name]
	if !ok {
		http.NotFound(w, r)
		return
	}
	data := itemFormData{Action: "/items", New: true, Kind: kind, Form: form, Own: true}
	s.render(w, r, http.StatusOK, s.page(r, "Add "+kind.Label(), itemForm(data)))
}

func (s *server) createItem(w http.ResponseWriter, r *http.Request) {
	name := r.PostFormValue("kind")
	kind, ok := s.cfg.Kinds.Get(name)
	form, formOK := s.cfg.Forms[name]
	if !ok || !formOK {
		http.Error(w, "Unknown kind.", http.StatusBadRequest)
		return
	}
	data := itemFormData{Action: "/items", New: true, Kind: kind, Form: form}
	in, errs := readItemForm(r, &data)

	// Every field is parsed even after an error, so the form comes back
	// with everything the person typed that was valid.
	var err error
	householdID := viewerFrom(r.Context()).Household.ID
	data.Own = r.PostFormValue("own") != ""
	data.Format = r.PostFormValue("format")
	data.CopyNotes = r.PostFormValue("copy_notes")
	var first *catalog.CopyInput
	if data.Own {
		data.CopyDetails, err = form.ParseCopy(catalog.Item{}, r.PostForm)
		errs.add(catalog.Retag(err, "copy_details"))
		first = &catalog.CopyInput{
			HouseholdID: householdID, Format: data.Format,
			Notes: data.CopyNotes, Details: data.CopyDetails,
		}
	}
	data.Want = r.PostFormValue("want") != ""
	data.WantNote = r.PostFormValue("want_note")
	var wants []catalog.WantInput
	if data.Want {
		parsed, err := form.ParseWants(catalog.Item{}, r.PostForm)
		errs.add(catalog.Retag(err, "want_details"))
		for _, details := range parsed {
			wants = append(wants, catalog.WantInput{HouseholdID: householdID, Note: data.WantNote, Details: details})
		}
		if len(parsed) > 0 {
			data.WantDetails = parsed[0]
		}
	}
	if len(errs) > 0 {
		data.Errors = errs
		s.render(w, r, http.StatusUnprocessableEntity, s.page(r, kind.Label(), itemForm(data)))
		return
	}

	item, err := s.cfg.Catalog.CreateItem(r.Context(), in, first, wants)
	if err != nil {
		s.itemFormError(w, r, data, err)
		return
	}
	http.Redirect(w, r, itemPath(item.ID, ""), http.StatusSeeOther)
}

func (s *server) editItemPage(w http.ResponseWriter, r *http.Request) {
	d, ok := s.loadItem(w, r)
	if !ok {
		return
	}
	item := d.View.Item
	data := itemFormData{
		Action:    itemPath(item.ID, ""),
		Kind:      d.Kind,
		Form:      d.Form,
		Title:     item.Title,
		SortTitle: item.SortTitle,
		Year:      yearText(item),
		Notes:     item.Notes,
		Details:   item.Details,
	}
	s.render(w, r, http.StatusOK, s.page(r, "Edit "+item.Title, itemForm(data)))
}

func (s *server) updateItem(w http.ResponseWriter, r *http.Request) {
	d, ok := s.loadItem(w, r)
	if !ok {
		return
	}
	item := d.View.Item
	data := itemFormData{Action: itemPath(item.ID, ""), Kind: d.Kind, Form: d.Form}
	in, errs := readItemForm(r, &data)
	if len(errs) > 0 {
		data.Errors = errs
		s.render(w, r, http.StatusUnprocessableEntity, s.page(r, d.Kind.Label(), itemForm(data)))
		return
	}
	if _, err := s.cfg.Catalog.UpdateItem(r.Context(), item.ID, in); err != nil {
		s.itemFormError(w, r, data, err)
		return
	}
	http.Redirect(w, r, data.Action, http.StatusSeeOther)
}

func (s *server) deleteItem(w http.ResponseWriter, r *http.Request) {
	d, ok := s.loadItem(w, r)
	if !ok {
		return
	}
	item := d.View.Item
	if r.PostFormValue("confirm") != "yes" {
		s.render(w, r, http.StatusOK, s.page(r, "Delete "+item.Title,
			confirmPage("Delete "+item.Title+" and its copies?", itemPath(item.ID, "/delete"), itemPath(item.ID, ""))))
		return
	}
	if err := s.cfg.Catalog.DeleteItem(r.Context(), item.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// readItemForm fills data from the request and returns the item input
// along with any parse errors.
func readItemForm(r *http.Request, data *itemFormData) (catalog.ItemInput, formErrors) {
	data.Title = r.PostFormValue("title")
	data.SortTitle = r.PostFormValue("sort_title")
	data.Year = r.PostFormValue("year")
	data.Notes = r.PostFormValue("notes")

	in := catalog.ItemInput{
		Kind: data.Kind.Name(), Title: data.Title, SortTitle: data.SortTitle, Notes: data.Notes,
	}
	errs := formErrors{}
	year, err := parseYear(data.Year)
	errs.add(err)
	in.Year = year
	data.Details, err = data.Form.ParseDetails(r.PostForm)
	errs.add(err)
	in.Details = data.Details
	return in, errs
}

func (s *server) itemFormError(w http.ResponseWriter, r *http.Request, data itemFormData, err error) {
	errs, ok := formErrorsFor(err)
	if !ok {
		s.fail(w, r, err)
		return
	}
	data.Errors = errs
	s.render(w, r, http.StatusUnprocessableEntity, s.page(r, data.Kind.Label(), itemForm(data)))
}
