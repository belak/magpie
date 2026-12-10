package web

import (
	"encoding/json"
	"net/http"
	"strconv"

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

	Error string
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
	data := itemFormData{Action: "/items", New: true, Kind: kind, Form: s.cfg.Forms[name], Own: true}
	s.render(w, r, http.StatusOK, s.page(r, "Add "+kind.Label(), itemForm(data)))
}

func (s *server) createItem(w http.ResponseWriter, r *http.Request) {
	kind, ok := s.cfg.Kinds.Get(r.PostFormValue("kind"))
	if !ok {
		http.Error(w, "Unknown kind.", http.StatusBadRequest)
		return
	}
	data := itemFormData{Action: "/items", New: true, Kind: kind, Form: s.cfg.Forms[kind.Name()]}
	in, err := readItemForm(r, &data)

	var first *catalog.CopyInput
	var want *catalog.WantInput
	householdID := viewerFrom(r.Context()).Household.ID
	data.Own = r.PostFormValue("own") != ""
	data.Format = r.PostFormValue("format")
	data.CopyNotes = r.PostFormValue("copy_notes")
	if data.Own && err == nil {
		data.CopyDetails, err = data.Form.ParseCopy(catalog.Item{}, r.PostForm)
		first = &catalog.CopyInput{
			HouseholdID: householdID, Format: data.Format,
			Notes: data.CopyNotes, Details: data.CopyDetails,
		}
	}
	data.Want = r.PostFormValue("want") != ""
	data.WantNote = r.PostFormValue("want_note")
	if data.Want && err == nil {
		data.WantDetails, err = data.Form.ParseWant(catalog.Item{}, r.PostForm)
		want = &catalog.WantInput{HouseholdID: householdID, Note: data.WantNote, Details: data.WantDetails}
	}

	var item catalog.Item
	if err == nil {
		item, err = s.cfg.Catalog.CreateItem(r.Context(), in, first, want)
	}
	if err != nil {
		s.itemFormError(w, r, data, err)
		return
	}
	http.Redirect(w, r, "/items/"+strconv.FormatInt(item.ID, 10), http.StatusSeeOther)
}

func (s *server) editItemPage(w http.ResponseWriter, r *http.Request) {
	d, ok := s.loadItem(w, r)
	if !ok {
		return
	}
	item := d.View.Item
	data := itemFormData{
		Action:    "/items/" + strconv.FormatInt(item.ID, 10),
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
	data := itemFormData{Action: "/items/" + strconv.FormatInt(item.ID, 10), Kind: d.Kind, Form: d.Form}
	in, err := readItemForm(r, &data)
	if err == nil {
		_, err = s.cfg.Catalog.UpdateItem(r.Context(), item.ID, in)
	}
	if err != nil {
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

// readItemForm fills data from the request and returns the item input.
func readItemForm(r *http.Request, data *itemFormData) (catalog.ItemInput, error) {
	data.Title = r.PostFormValue("title")
	data.SortTitle = r.PostFormValue("sort_title")
	data.Year = r.PostFormValue("year")
	data.Notes = r.PostFormValue("notes")

	in := catalog.ItemInput{
		Kind: data.Kind.Name(), Title: data.Title, SortTitle: data.SortTitle, Notes: data.Notes,
	}
	year, err := parseYear(data.Year)
	if err != nil {
		return in, err
	}
	in.Year = year
	data.Details, err = data.Form.ParseDetails(r.PostForm)
	in.Details = data.Details
	return in, err
}

func (s *server) itemFormError(w http.ResponseWriter, r *http.Request, data itemFormData, err error) {
	msg := errorMessage(err)
	if msg == "" {
		s.fail(w, r, err)
		return
	}
	data.Error = msg
	s.render(w, r, http.StatusUnprocessableEntity, s.page(r, data.Kind.Label(), itemForm(data)))
}
