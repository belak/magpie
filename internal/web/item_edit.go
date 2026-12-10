package web

import (
	"net/http"

	"github.com/belak/magpie/internal/catalog"
)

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
	s.render(w, r, http.StatusOK, s.page(r, "Edit "+item.Title, editItemForm(data)))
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
		s.render(w, r, http.StatusUnprocessableEntity, s.page(r, d.Kind.Label(), editItemForm(data)))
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
	s.render(w, r, http.StatusUnprocessableEntity, s.page(r, data.Kind.Label(), editItemForm(data)))
}
