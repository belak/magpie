package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/belak/magpie/internal/catalog"
)

// copyFormData backs the add and edit copy forms.
type copyFormData struct {
	Action      string
	Item        catalog.Item
	Kind        catalog.Kind
	Form        KindForm
	Households  []catalog.Household
	HouseholdID int64
	Format      string
	Notes       string
	Details     json.RawMessage
	Errors      formErrors
}

func newCopyForm(d itemPageData, action string) copyFormData {
	return copyFormData{
		Action:      action,
		Item:        d.View.Item,
		Kind:        d.Kind,
		Form:        d.Form,
		Households:  d.Households,
		HouseholdID: d.ViewerID,
	}
}

// readCopyForm fills data from the request and returns the copy input.
func readCopyForm(r *http.Request, data *copyFormData) (catalog.CopyInput, error) {
	data.HouseholdID = parseID(r.PostFormValue("household_id"))
	data.Format = r.PostFormValue("format")
	data.Notes = r.PostFormValue("copy_notes")
	var err error
	data.Details, err = data.Form.ParseCopy(data.Item, r.PostForm)
	err = catalog.Retag(err, "copy_details")
	return catalog.CopyInput{
		HouseholdID: data.HouseholdID, Format: data.Format, Notes: data.Notes, Details: data.Details,
	}, err
}

func (s *server) addCopy(w http.ResponseWriter, r *http.Request) {
	d, ok := s.loadItem(w, r)
	if !ok {
		return
	}
	data := newCopyForm(d, itemPath(d.View.Item.ID, "/copies"))
	in, err := readCopyForm(r, &data)
	if err == nil {
		_, err = s.cfg.Catalog.AddCopy(r.Context(), d.View.Item.ID, in)
	}
	if err != nil {
		s.copyFormError(w, r, data, err)
		return
	}
	http.Redirect(w, r, itemPath(d.View.Item.ID, ""), http.StatusSeeOther)
}

// loadCopy reads the {id} path value and the copy with its item.
func (s *server) loadCopy(w http.ResponseWriter, r *http.Request) (catalog.Copy, itemPageData, bool) {
	c, err := s.cfg.Catalog.GetCopy(r.Context(), parseID(r.PathValue("id")))
	if err != nil {
		s.fail(w, r, err)
		return catalog.Copy{}, itemPageData{}, false
	}
	view, err := s.cfg.Catalog.GetItem(r.Context(), c.ItemID)
	if err != nil {
		s.fail(w, r, err)
		return catalog.Copy{}, itemPageData{}, false
	}
	d, ok := s.itemData(w, r, view)
	return c, d, ok
}

func (s *server) editCopyPage(w http.ResponseWriter, r *http.Request) {
	c, d, ok := s.loadCopy(w, r)
	if !ok {
		return
	}
	data := newCopyForm(d, copyURL(c.ID, ""))
	data.HouseholdID, data.Format, data.Notes, data.Details = c.HouseholdID, c.Format, c.Notes, c.Details
	if isHTMX(r) {
		s.render(w, r, http.StatusOK, copyEditRow(data))
		return
	}
	s.render(w, r, http.StatusOK, s.page(r, "Edit copy", copyEditPage(data)))
}

func (s *server) updateCopy(w http.ResponseWriter, r *http.Request) {
	c, d, ok := s.loadCopy(w, r)
	if !ok {
		return
	}
	data := newCopyForm(d, copyURL(c.ID, ""))
	in, err := readCopyForm(r, &data)
	if err == nil {
		c, err = s.cfg.Catalog.UpdateCopy(r.Context(), c.ID, in)
	}
	if err != nil {
		s.copyFormError(w, r, data, err)
		return
	}
	if isHTMX(r) {
		view, err := s.cfg.Catalog.GetItem(r.Context(), c.ItemID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		d.View = view
		s.render(w, r, http.StatusOK, copySaved(d, c))
		return
	}
	http.Redirect(w, r, itemPath(c.ItemID, ""), http.StatusSeeOther)
}

func (s *server) deleteCopy(w http.ResponseWriter, r *http.Request) {
	c, d, ok := s.loadCopy(w, r)
	if !ok {
		return
	}
	if r.PostFormValue("confirm") != "yes" {
		s.render(w, r, http.StatusOK, s.page(r, "Delete copy",
			confirmPage("Delete this copy of "+d.View.Item.Title+"?", copyURL(c.ID, "/delete"), itemPath(c.ItemID, ""))))
		return
	}
	if err := s.cfg.Catalog.DeleteCopy(r.Context(), c.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, itemPath(c.ItemID, ""), http.StatusSeeOther)
}

// copyFormError re-renders a copy form with the problem. htmx only swaps
// successful responses, so the inline row comes back as 200.
func (s *server) copyFormError(w http.ResponseWriter, r *http.Request, data copyFormData, err error) {
	errs, ok := formErrorsFor(err)
	if !ok {
		s.fail(w, r, err)
		return
	}
	data.Errors = errs
	if isHTMX(r) {
		s.render(w, r, http.StatusOK, copyEditRow(data))
		return
	}
	s.render(w, r, http.StatusUnprocessableEntity, s.page(r, "Copy", copyEditPage(data)))
}

func (s *server) setWant(w http.ResponseWriter, r *http.Request) {
	d, ok := s.loadItem(w, r)
	if !ok {
		return
	}
	details, err := d.Form.ParseWant(d.View.Item, r.PostForm)
	err = catalog.Retag(err, "want_details")
	if err == nil {
		_, err = s.cfg.Catalog.SetWant(r.Context(), d.View.Item.ID, catalog.WantInput{
			HouseholdID: d.ViewerID, Note: r.PostFormValue("want_note"), Details: details,
		})
	}
	if err != nil {
		errs, ok := formErrorsFor(err)
		if !ok {
			s.fail(w, r, err)
			return
		}
		d.WantErrors = errs
		s.render(w, r, http.StatusUnprocessableEntity, s.page(r, d.View.Item.Title, itemPage(d)))
		return
	}
	http.Redirect(w, r, itemPath(d.View.Item.ID, ""), http.StatusSeeOther)
}

func (s *server) deleteWant(w http.ResponseWriter, r *http.Request) {
	d, ok := s.loadItem(w, r)
	if !ok {
		return
	}
	err := s.cfg.Catalog.DeleteWant(r.Context(), d.View.Item.ID, d.ViewerID)
	if err != nil && !errors.Is(err, catalog.ErrNotFound) {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, itemPath(d.View.Item.ID, ""), http.StatusSeeOther)
}

func itemPath(id int64, suffix string) string {
	return "/items/" + strconv.FormatInt(id, 10) + suffix
}
