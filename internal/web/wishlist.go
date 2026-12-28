package web

import (
	"encoding/json"
	"net/http"
	"net/url"

	"github.com/belak/magpie/internal/catalog"
)

// wishFormData backs the add and edit wishlist forms. WishID is 0 when
// adding.
type wishFormData struct {
	Action         string
	WishID         int64
	Item           catalog.Item
	Form           KindForm
	Household      catalog.Household
	Formats        []string
	Format         string
	Note           string
	Details        json.RawMessage
	Errors         formErrors
	InvalidDetails url.Values // Original fields when parsing fails.
}

func newWishForm(d itemPageData) wishFormData {
	return wishFormData{
		Action:    itemPath(d.View.Item.ID, "/wishlist"),
		Item:      d.View.Item,
		Form:      d.Form,
		Household: d.Household,
		Formats:   d.Kind.Formats(),
	}
}

func (d wishFormData) heading() string {
	if d.WishID == 0 {
		return "Add " + d.Item.Title + " to the wishlist"
	}
	return "Wishlist: " + d.Item.Title
}

// readWishForm fills data from the request and returns one input per
// parsed entry.
func readWishForm(r *http.Request, data *wishFormData) ([]catalog.WantInput, error) {
	data.Format = r.PostFormValue("want_format")
	data.Note = r.PostFormValue("want_note")
	parsed, err := data.Form.ParseWants(data.Item, r.PostForm)
	if err != nil {
		data.InvalidDetails = r.PostForm
		return nil, catalog.Retag(err, "want_details")
	}
	if len(parsed) == 1 {
		data.Details = parsed[0]
	}
	ins := make([]catalog.WantInput, 0, len(parsed))
	for _, details := range parsed {
		ins = append(ins, catalog.WantInput{
			HouseholdID: data.Household.ID, Format: data.Format, Note: data.Note, Details: details,
		})
	}
	return ins, nil
}

// addWishPage shows the add-to-wishlist form, pre-filling the kind's
// fields from the query (the season, for TV).
func (s *server) addWishPage(w http.ResponseWriter, r *http.Request) {
	d, ok := s.loadItem(w, r)
	if !ok {
		return
	}
	data := newWishForm(d)
	q := r.URL.Query()
	if season := q.Get("season"); season != "" {
		q.Set("want_seasons", season)
	}
	if parsed, err := d.Form.ParseWants(d.View.Item, q); err == nil && len(parsed) == 1 {
		data.Details = parsed[0]
	}
	w.Header().Add("Vary", "HX-Request")
	if isHTMX(r) {
		s.renderEditor(w, r, d, collectionEditor{Wish: &data, At: int(parseID(q.Get("season")))})
		return
	}
	s.render(w, r, http.StatusOK, s.page(r, data.heading(), wishPage(data)))
}

func (s *server) addWish(w http.ResponseWriter, r *http.Request) {
	d, ok := s.loadItem(w, r)
	if !ok {
		return
	}
	data := newWishForm(d)
	ins, err := readWishForm(r, &data)
	for _, in := range ins {
		if err != nil {
			break
		}
		_, err = s.cfg.Catalog.AddWant(r.Context(), d.View.Item.ID, in)
	}
	if err != nil {
		s.wishFormError(w, r, d, data, err)
		return
	}
	if isHTMX(r) {
		s.renderSavedCollection(w, r, d.View.Item.ID)
		return
	}
	http.Redirect(w, r, itemPath(d.View.Item.ID, ""), http.StatusSeeOther)
}

// loadWish reads the viewer's wishlist entry and its item for edit and delete.
func (s *server) loadWish(w http.ResponseWriter, r *http.Request) (catalog.Want, itemPageData, bool) {
	wish, err := s.cfg.Catalog.GetWant(r.Context(), parseID(r.PathValue("id")))
	if err != nil {
		s.fail(w, r, err)
		return catalog.Want{}, itemPageData{}, false
	}
	if wish.HouseholdID != viewerFrom(r.Context()).Household.ID {
		http.NotFound(w, r)
		return catalog.Want{}, itemPageData{}, false
	}
	view, err := s.cfg.Catalog.GetItem(r.Context(), wish.ItemID)
	if err != nil {
		s.fail(w, r, err)
		return catalog.Want{}, itemPageData{}, false
	}
	d, ok := s.itemData(w, r, view)
	return wish, d, ok
}

func editWishForm(d itemPageData, wish catalog.Want) wishFormData {
	data := newWishForm(d)
	data.Action = wishURL(wish.ID, "")
	data.WishID = wish.ID
	data.Format = wish.Format
	data.Note = wish.Note
	data.Details = wish.Details
	return data
}

func (s *server) editWishPage(w http.ResponseWriter, r *http.Request) {
	wish, d, ok := s.loadWish(w, r)
	if !ok {
		return
	}
	data := editWishForm(d, wish)
	w.Header().Add("Vary", "HX-Request")
	if isHTMX(r) {
		s.renderEditor(w, r, d, collectionEditor{Wish: &data, ID: wish.ID})
		return
	}
	s.render(w, r, http.StatusOK, s.page(r, data.heading(), wishPage(data)))
}

func (s *server) updateWish(w http.ResponseWriter, r *http.Request) {
	wish, d, ok := s.loadWish(w, r)
	if !ok {
		return
	}
	data := editWishForm(d, wish)
	ins, err := readWishForm(r, &data)
	if err == nil && len(ins) != 1 {
		err = &catalog.ValidationError{Field: "want_details", Message: "edit one season at a time"}
	}
	if err == nil {
		_, err = s.cfg.Catalog.UpdateWant(r.Context(), wish.ID, d.Household.ID, ins[0])
	}
	if err != nil {
		s.wishFormError(w, r, d, data, err)
		return
	}
	if isHTMX(r) {
		s.renderSavedCollection(w, r, wish.ItemID)
		return
	}
	http.Redirect(w, r, itemPath(wish.ItemID, ""), http.StatusSeeOther)
}

func (s *server) deleteWish(w http.ResponseWriter, r *http.Request) {
	wish, d, ok := s.loadWish(w, r)
	if !ok {
		return
	}
	if r.PostFormValue("confirm") != "yes" {
		s.render(w, r, http.StatusOK, s.page(r, "Remove from wishlist", deletePage(deleteData{
			Question: "Remove " + d.View.Item.Title + " from the wishlist?",
			Lines:    []string{d.wishText(wish)},
			Action:   wishURL(wish.ID, "/delete"),
			Button:   "Remove from wishlist",
			Cancel:   itemPath(wish.ItemID, ""),
		})))
		return
	}
	if err := s.cfg.Catalog.DeleteWant(r.Context(), wish.ID, d.Household.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, itemPath(wish.ItemID, ""), http.StatusSeeOther)
}

func (s *server) wishFormError(w http.ResponseWriter, r *http.Request, d itemPageData, data wishFormData, err error) {
	errs, ok := formErrorsFor(err)
	if !ok {
		s.fail(w, r, err)
		return
	}
	data.Errors = errs
	if isHTMX(r) {
		s.renderEditor(w, r, d, collectionEditor{Wish: &data, ID: data.WishID, At: int(parseID(r.PostFormValue("at")))})
		return
	}
	s.render(w, r, http.StatusUnprocessableEntity, s.page(r, data.heading(), wishPage(data)))
}
