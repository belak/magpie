package web

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"

	"github.com/belak/magpie/internal/catalog"
)

// copyFormData backs the add and edit copy forms.
type copyFormData struct {
	Action         string
	Item           catalog.Item
	Kind           catalog.Kind
	Form           KindForm
	Household      catalog.Household
	Format         string
	Notes          string
	Details        json.RawMessage
	Errors         formErrors
	InvalidDetails url.Values // Original fields when parsing fails.
}

// adding reports whether the form adds a copy rather than editing one.
func (d copyFormData) adding() bool {
	return d.Action == itemPath(d.Item.ID, "/copies")
}

func (d copyFormData) heading() string {
	if d.adding() {
		return "Add a copy of " + d.Item.Title
	}
	return "Edit a copy of " + d.Item.Title
}

func newCopyForm(d itemPageData, action string) copyFormData {
	return copyFormData{
		Action:    action,
		Item:      d.View.Item,
		Kind:      d.Kind,
		Form:      d.Form,
		Household: d.Household,
	}
}

func editCopyForm(d itemPageData, c catalog.Copy, action string) copyFormData {
	data := newCopyForm(d, action)
	data.Format, data.Notes, data.Details = c.Format, c.Notes, c.Details
	return data
}

// readCopyForm fills data from the request and returns the copy input.
func readCopyForm(r *http.Request, data *copyFormData) (catalog.CopyInput, error) {
	data.Format = r.PostFormValue("format")
	data.Notes = r.PostFormValue("copy_notes")
	var err error
	data.Details, err = data.Form.ParseCopy(data.Item, r.PostForm)
	if err != nil {
		data.InvalidDetails = r.PostForm
		err = catalog.Retag(err, "copy_details")
	}
	return catalog.CopyInput{
		HouseholdID: data.Household.ID, Format: data.Format, Notes: data.Notes, Details: data.Details,
	}, err
}

// addCopyPage shows the add-copy form, pre-filling the kind's fields from
// the query (the season, for TV).
func (s *server) addCopyPage(w http.ResponseWriter, r *http.Request) {
	d, ok := s.loadItem(w, r)
	if !ok {
		return
	}
	data := newCopyForm(d, itemPath(d.View.Item.ID, "/copies"))
	data.Details, _ = d.Form.ParseCopy(d.View.Item, r.URL.Query())
	w.Header().Add("Vary", "HX-Request")
	if isHTMX(r) {
		s.renderEditor(w, r, d, collectionEditor{Copy: &data, At: int(parseID(r.URL.Query().Get("season")))})
		return
	}
	s.render(w, r, http.StatusOK, s.page(r, data.heading(), copyPage(data)))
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
		s.copyFormError(w, r, d, data, 0, err)
		return
	}
	if isHTMX(r) {
		s.renderSavedCollection(w, r, d.View.Item.ID)
		return
	}
	http.Redirect(w, r, itemPath(d.View.Item.ID, ""), http.StatusSeeOther)
}

// loadCopy reads the viewer's copy and its item for copy-management routes.
func (s *server) loadCopy(w http.ResponseWriter, r *http.Request) (catalog.Copy, itemPageData, bool) {
	c, err := s.cfg.Catalog.GetCopy(r.Context(), parseID(r.PathValue("id")))
	if err != nil {
		s.fail(w, r, err)
		return catalog.Copy{}, itemPageData{}, false
	}
	if c.HouseholdID != viewerFrom(r.Context()).Household.ID {
		http.NotFound(w, r)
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
	data := editCopyForm(d, c, copyURL(c.ID, ""))
	w.Header().Add("Vary", "HX-Request")
	if isHTMX(r) {
		s.renderEditor(w, r, d, collectionEditor{Copy: &data, ID: c.ID})
		return
	}
	s.render(w, r, http.StatusOK, s.page(r, data.heading(), copyPage(data)))
}

func (s *server) updateCopy(w http.ResponseWriter, r *http.Request) {
	c, d, ok := s.loadCopy(w, r)
	if !ok {
		return
	}
	data := editCopyForm(d, c, copyURL(c.ID, ""))
	in, err := readCopyForm(r, &data)
	if err == nil {
		_, err = s.cfg.Catalog.UpdateCopy(r.Context(), c.ID, d.Household.ID, in)
	}
	if err != nil {
		s.copyFormError(w, r, d, data, c.ID, err)
		return
	}
	if isHTMX(r) {
		s.renderSavedCollection(w, r, c.ItemID)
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
		s.render(w, r, http.StatusOK, s.page(r, "Delete copy", deletePage(deleteData{
			Question: "Delete this copy of " + d.View.Item.Title + "?",
			Lines:    []string{d.copyText(c)},
			Action:   copyURL(c.ID, "/delete"),
			Button:   "Delete this copy",
			Cancel:   itemPath(c.ItemID, ""),
		})))
		return
	}
	if err := s.cfg.Catalog.DeleteCopy(r.Context(), c.ID, d.Household.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, itemPath(c.ItemID, ""), http.StatusSeeOther)
}

// copyFormError returns the collection with validation feedback as a 200
// so htmx swaps it using the same target as a successful save. copyID is 0
// when adding.
func (s *server) copyFormError(w http.ResponseWriter, r *http.Request, d itemPageData, data copyFormData, copyID int64, err error) {
	errs, ok := formErrorsFor(err)
	if !ok {
		s.fail(w, r, err)
		return
	}
	data.Errors = errs
	if isHTMX(r) {
		s.renderEditor(w, r, d, collectionEditor{Copy: &data, ID: copyID, At: int(parseID(r.PostFormValue("at")))})
		return
	}
	s.render(w, r, http.StatusUnprocessableEntity, s.page(r, data.heading(), copyPage(data)))
}

func itemPath(id int64, suffix string) string {
	return "/items/" + strconv.FormatInt(id, 10) + suffix
}
