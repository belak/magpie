package web

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/belak/magpie/internal/catalog"
)

func (s *server) editItemPage(w http.ResponseWriter, r *http.Request) {
	d, ok := s.loadEditableItem(w, r)
	if !ok {
		return
	}
	link, err := s.itemLink(r, d)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	item := d.View.Item
	data := itemFormData{
		Action:     itemPath(item.ID, ""),
		Collection: d.View.Collection,
		Kind:       d.Kind,
		Form:       d.Form,
		Title:      item.Title,
		SortTitle:  item.SortTitle,
		Year:       yearText(item),
		Notes:      item.Notes,
		Details:    item.Details,
		Deletable:  !d.inUse(),
		Lookup:     d.Lookup,
		Link:       link,
	}
	s.render(w, r, http.StatusOK, s.page(r, "Edit "+item.Title, editItemForm(data)))
}

func (s *server) updateItem(w http.ResponseWriter, r *http.Request) {
	d, ok := s.loadEditableItem(w, r)
	if !ok {
		return
	}
	item := d.View.Item
	data := itemFormData{Action: itemPath(item.ID, ""), Collection: d.View.Collection, Kind: d.Kind, Form: d.Form, Deletable: !d.inUse(), Lookup: d.Lookup}
	in, errs := readItemForm(r.PostForm, &data)
	link, err := s.itemLink(r, d)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	data.Link = link
	if d.Lookup != nil && r.PostForm.Has("link") {
		data.Link = strings.TrimSpace(r.PostForm.Get("link"))
		if data.Link != link {
			in.Relink, err = s.readLink(r, d, data.Link)
			if _, ok := formErrorsFor(err); err != nil && !ok {
				s.fail(w, r, err)
				return
			}
			errs.add(err)
		}
	}
	if len(errs) > 0 {
		data.Errors = errs
		s.render(w, r, http.StatusUnprocessableEntity, s.page(r, d.Kind.Label(), editItemForm(data)))
		return
	}
	if _, err := s.catalog(r).UpdateItem(r.Context(), item.ID, in); err != nil {
		s.itemFormError(w, r, data, err)
		return
	}
	http.Redirect(w, r, data.Action, http.StatusSeeOther)
}

// itemLink is the page of the item's match at its kind's provider, or "".
func (s *server) itemLink(r *http.Request, d itemPageData) (string, error) {
	refs, err := s.lookupRefs(r, d)
	if err != nil || len(refs) == 0 {
		return "", err
	}
	return d.Lookup.PageURL(refs[0].ID), nil
}

// readLink looks up a changed link, so only one that leads somewhere is
// saved. An empty link removes the match.
func (s *server) readLink(r *http.Request, d itemPageData, link string) (*catalog.ExternalRef, error) {
	if link == "" {
		return &catalog.ExternalRef{Provider: d.Lookup.Provider()}, nil
	}
	found, err := s.catalog(r).FetchMatch(r.Context(), d.View.Collection.ID, link)
	if err != nil {
		if msg, ok := s.lookupMessage(d.Lookup, d.Kind, err, "Try again later."); ok {
			err = &catalog.ValidationError{Field: "link", Message: msg}
		}
		return nil, err
	}
	return &catalog.ExternalRef{Provider: found.Match.Provider, ID: found.Match.ID}, nil
}

// readItemForm fills data from the request and returns the item input
// along with any parse errors.
func readItemForm(form url.Values, data *itemFormData) (catalog.ItemInput, formErrors) {
	data.Title = form.Get("title")
	data.SortTitle = form.Get("sort_title")
	data.Year = form.Get("year")
	data.Notes = form.Get("notes")

	in := catalog.ItemInput{
		CollectionID: data.Collection.ID, Title: data.Title, SortTitle: data.SortTitle, Notes: data.Notes,
	}
	errs := formErrors{}
	year, err := parseYear(data.Year)
	errs.add(err)
	in.Year = year
	data.SubmittedDetails = form
	data.Details, err = data.Form.ParseDetails(form)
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
