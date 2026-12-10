package web

import (
	"encoding/json"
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
	Columns     int // copies table columns, for the inline editor's colspan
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
		Action:      action,
		Item:        d.View.Item,
		Kind:        d.Kind,
		Form:        d.Form,
		Households:  d.Households,
		HouseholdID: d.ViewerID,
		Columns:     d.copyColumns(),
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

// addCopyPage shows the add-copy form, pre-filling the kind's fields from
// the query (the season, for TV).
func (s *server) addCopyPage(w http.ResponseWriter, r *http.Request) {
	d, ok := s.loadItem(w, r)
	if !ok {
		return
	}
	data := newCopyForm(d, itemPath(d.View.Item.ID, "/copies"))
	data.Details, _ = d.Form.ParseCopy(d.View.Item, r.URL.Query())
	if isHTMX(r) {
		s.render(w, r, http.StatusOK, copyEditRow(data))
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
		s.copyFormError(w, r, data, err)
		return
	}
	if isHTMX(r) {
		s.renderPanel(w, r, d.View.Item.ID, "copies")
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
	s.render(w, r, http.StatusOK, s.page(r, data.heading(), copyPage(data)))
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
		s.renderPanel(w, r, c.ItemID, "copies")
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
	if err := s.cfg.Catalog.DeleteCopy(r.Context(), c.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, itemPath(c.ItemID, ""), http.StatusSeeOther)
}

// copyFormError re-renders a copy form with the problem. htmx only swaps
// successful responses, so the inline row comes back as 200, retargeted
// from the panel back to the row.
func (s *server) copyFormError(w http.ResponseWriter, r *http.Request, data copyFormData, err error) {
	errs, ok := formErrorsFor(err)
	if !ok {
		s.fail(w, r, err)
		return
	}
	data.Errors = errs
	if isHTMX(r) {
		// The form targets the whole panel; put the errors back in the row.
		w.Header().Set("HX-Retarget", "closest tr")
		w.Header().Set("HX-Reswap", "outerHTML")
		s.render(w, r, http.StatusOK, copyEditRow(data))
		return
	}
	s.render(w, r, http.StatusUnprocessableEntity, s.page(r, data.heading(), copyPage(data)))
}

func itemPath(id int64, suffix string) string {
	return "/items/" + strconv.FormatInt(id, 10) + suffix
}

// renderPanel reloads an item and renders one of its panels, for htmx
// saves that change the table's shape.
func (s *server) renderPanel(w http.ResponseWriter, r *http.Request, itemID int64, panel string) {
	view, err := s.cfg.Catalog.GetItem(r.Context(), itemID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	d, ok := s.itemData(w, r, view)
	if !ok {
		return
	}
	if panel == "wishlist" {
		s.render(w, r, http.StatusOK, wishlistPanel(d))
		return
	}
	s.render(w, r, http.StatusOK, copiesPanel(d))
}
