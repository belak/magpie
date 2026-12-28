package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/importer"
)

// itemFormData backs the add form and the edit item form.
type itemFormData struct {
	Action           string
	Kind             catalog.Kind
	Kinds            []catalog.Kind
	Form             KindForm
	Title            string
	SortTitle        string
	Year             string
	Notes            string
	Details          json.RawMessage
	SubmittedDetails url.Values
	Errors           formErrors
	Deletable        bool                 // edit page only: nobody has a copy or wish
	External         *catalog.ExternalRef // the picked match, carried in hidden fields
	// Add page only: what the search text or a match put in each field. A
	// field that still holds it wasn't typed, so another match replaces it.
	Filled url.Values
	Lookup lookupData
	// Add page only: the copies and wishlist entries to save with the
	// item, and the item "add another" just saved.
	Household catalog.Household
	Draft     addDraft
	Added     *catalog.Item
	Import    *importer.Entry // the import line being added, if any
}

// provisional is the item the form describes, for laying out its copies
// before it's saved.
func (d itemFormData) provisional() catalog.Item {
	return catalog.Item{Kind: d.Kind.Name(), Details: d.Details}
}

// addForm builds the add form's data from a kind name, defaulting to the
// first registered kind.
func (s *server) addForm(r *http.Request, name string) (itemFormData, bool) {
	kinds := s.cfg.Kinds.All()
	if name == "" && len(kinds) > 0 {
		name = kinds[0].Name()
	}
	kind, ok := s.cfg.Kinds.Get(name)
	if !ok {
		return itemFormData{}, false
	}
	return itemFormData{
		Action: "/items", Kind: kind, Kinds: kinds, Form: s.forms[name],
		Household: viewerFrom(r.Context()).Household,
	}, true
}

// searchedTitle is the title an add page starts with: the one given, or the
// lookup text when switching from another kind's match list.
func searchedTitle(q url.Values) string {
	title := q.Get("title")
	if text := q.Get("lookup"); title == "" && !q.Has("import") && !looksLikeLink(text) {
		title = text
	}
	return strings.TrimSpace(title)
}

// newItemPage is the match list, or the add form for an import line.
func (s *server) newItemPage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	data, ok := s.addForm(r, q.Get("kind"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	if !q.Has("import") {
		s.matchPage(w, r, data.Kind)
		return
	}
	if err := s.loadAddImport(r, q, &data); err != nil {
		s.fail(w, r, err)
		return
	}
	data.Title = searchedTitle(q)
	// Keep the import line and its copy settings through lookups.
	keep := url.Values{}
	if data.Import != nil {
		keep.Set("import", strconv.FormatInt(data.Import.ID, 10))
		for _, k := range []string{"format", "ripped"} {
			if q.Has(k) {
				keep.Set(k, q.Get(k))
			}
		}
	}
	data.Lookup = s.lookup(r, data.Kind, data.Title, keep, q)
	w.Header().Add("Vary", "HX-Request, HX-History-Restore-Request")
	if isHTMX(r) && r.Header.Get("HX-History-Restore-Request") != "true" && data.Lookup.Lookup != nil {
		s.render(w, r, http.StatusOK, lookupResults(data.Lookup))
		return
	}
	if m := data.Lookup.Picked; m != nil {
		prefill(&data, *m)
	} else {
		if data.Import != nil {
			data.Year = q.Get("year")
		}
		data.Filled = url.Values{"title": {data.Title}, "year": {data.Year}}
	}
	if id := parseID(q.Get("added")); id != 0 {
		// The item may have been deleted since; then there's nothing to show.
		if view, err := s.cfg.Catalog.GetItem(r.Context(), id); err == nil {
			data.Added = &view.Item
		}
	}
	data.Draft = addDraft{
		CopyDefaults: copyDefaults{Format: q.Get("format"), Ripped: q.Get("ripped") != ""},
		WishFormat:   q.Get("wish_format"),
		NoWishlist:   data.Import != nil,
	}
	// An import line starts with its copy.
	if data.Import != nil && !data.Kind.Seasonal() {
		data.Draft.addCopy("")
	}
	s.render(w, r, http.StatusOK, s.page(r, "Add an item", addItemForm(data)))
}

// createItem saves the item and any copies and wishlist entries added on
// the page, for the viewer's household. "Save and add another" returns to a
// fresh add page for the same kind.
func (s *server) createItem(w http.ResponseWriter, r *http.Request) {
	data, ok := s.addForm(r, r.PostFormValue("kind"))
	if !ok {
		http.Error(w, "Unknown kind.", http.StatusBadRequest)
		return
	}
	if err := s.loadAddImport(r, r.Form, &data); err != nil {
		s.fail(w, r, err)
		return
	}
	in, errs := s.readAddItem(r, &data)
	// A form still open counts as added.
	draftOK := data.Draft.closeEditor(data.Form, data.provisional())
	var copies []catalog.CopyInput
	var wants []catalog.WantInput
	if draftOK {
		copies, wants, draftOK = data.Draft.inputs(data.Form, data.provisional(), data.Household.ID)
	}
	if len(errs) > 0 || !draftOK {
		data.Errors = errs
		s.render(w, r, http.StatusUnprocessableEntity, s.page(r, "Add an item", addItemForm(data)))
		return
	}

	var item catalog.Item
	var err error
	if data.Import != nil {
		err = s.cfg.Import.AddManual(r.Context(), data.Household.ID, data.Import.ID, in, copies)
	} else {
		item, err = s.cfg.Catalog.CreateItem(r.Context(), in, copies, wants)
	}
	if errors.Is(err, importer.ErrFinished) {
		// A repeated submit: the first one already added the line.
		http.Redirect(w, r, "/import", http.StatusSeeOther)
		return
	}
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
	if data.Import != nil {
		http.Redirect(w, r, "/import", http.StatusSeeOther)
		return
	}
	if r.PostFormValue("then") == "another" {
		http.Redirect(w, r, addAnotherURL(data.Kind.Name(), item.ID, lastDefaults(data.Draft.Copies), lastWishFormat(data.Draft.Wishes)), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, itemPath(item.ID, ""), http.StatusSeeOther)
}

// applyItemMatch previews an explicit selection using the current draft.
func (s *server) applyItemMatch(w http.ResponseWriter, r *http.Request) {
	if kind := r.PostFormValue("switch_kind"); kind != "" {
		s.switchItemKind(w, r, kind)
		return
	}
	data, ok := s.addForm(r, r.PostFormValue("kind"))
	if !ok || s.cfg.Lookups[data.Kind.Name()] == nil {
		http.NotFound(w, r)
		return
	}
	if err := s.loadAddImport(r, r.Form, &data); err != nil {
		s.fail(w, r, err)
		return
	}
	ref := r.PostFormValue("pick")
	match := s.lookup(r, data.Kind, "", nil, url.Values{"pick": {ref}})
	if m := match.Picked; m != nil {
		fillFromMatch(r.PostForm, *m)
	}
	_, data.Errors = s.readAddItem(r, &data)
	data.Lookup.Message = match.Message
	if m := match.Picked; m != nil {
		data.Lookup.Picked = m
		data.Lookup.Existing = match.Existing
		data.External = &catalog.ExternalRef{Provider: m.Provider, ID: m.ID}
	}
	s.render(w, r, http.StatusOK, s.page(r, "Add an item", addItemForm(data)))
}

// switchItemKind opens the add page for another kind. Only the title fits
// every kind's page.
func (s *server) switchItemKind(w http.ResponseWriter, r *http.Request, kind string) {
	if _, ok := s.cfg.Kinds.Get(kind); !ok || r.Form.Has("import") {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, string(newItemURL(kind, r.PostFormValue("title"))), http.StatusSeeOther)
}

// loadAddImport distinguishes a plain add from a stale or foreign import.
func (s *server) loadAddImport(r *http.Request, form url.Values, data *itemFormData) error {
	ids, present := form["import"]
	if !present {
		return nil
	}
	if len(ids) != 1 {
		return catalog.ErrNotFound
	}
	e, err := s.importLine(r, parseID(ids[0]))
	if err != nil {
		return err
	}
	if e.Kind != data.Kind.Name() {
		return catalog.ErrNotFound
	}
	data.Import = &e
	return nil
}

// readAddItem fills data from the add form and returns the item input
// along with any parse errors.
func (s *server) readAddItem(r *http.Request, data *itemFormData) (catalog.ItemInput, formErrors) {
	in, errs := readItemForm(r.PostForm, data)
	data.Filled = readFilled(r.PostForm, matchFields...)
	keep := url.Values{}
	if data.Import != nil {
		keep.Set("import", strconv.FormatInt(data.Import.ID, 10))
		for _, field := range []string{"format", "ripped"} {
			if value := r.PostFormValue("default_" + field); value != "" {
				keep.Set(field, value)
			}
		}
	}
	// Keep the picked match only if it's a well-formed ref for this kind's
	// provider.
	provider, externalID := r.PostFormValue("provider"), r.PostFormValue("external_id")
	if l, ok := s.cfg.Lookups[data.Kind.Name()]; ok {
		data.Lookup = lookupData{Lookup: l, Kind: data.Kind, Query: data.Title, Keep: keep}
		if provider == l.Provider() && externalID != "" && l.IsRef(provider+":"+externalID) {
			data.External = &catalog.ExternalRef{Provider: provider, ID: externalID}
			in.External = data.External
			data.Lookup.Picked = &catalog.Match{Provider: provider, ID: externalID, Title: data.Title}
		}
	}
	data.Draft = readAddDraft(r.PostForm, data.Import != nil)
	return in, errs
}

// addAnotherURL is the add page after an "add another", noting what was
// added and starting new copies and wishlist entries like the last ones.
func addAnotherURL(kind string, added int64, defaults copyDefaults, wishFormat string) string {
	q := url.Values{"kind": {kind}, "added": {strconv.FormatInt(added, 10)}}
	if defaults.Format != "" {
		q.Set("format", defaults.Format)
	}
	if defaults.Ripped {
		q.Set("ripped", "on")
	}
	if wishFormat != "" {
		q.Set("wish_format", wishFormat)
	}
	return "/items/new?" + q.Encode()
}
