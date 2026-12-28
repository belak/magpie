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
	External         *catalog.ExternalRef // the picked match, carried in hidden fields
	Lookup           lookupData
	// Add page only: the copies to save with the item, what new ones
	// start as, and the item "add another" just saved.
	Household    catalog.Household
	Copies       []newCopy
	CopyDefaults copyDefaults
	Added        *catalog.Item
	Import       *importer.Entry // the import line being added, if any
}

// provisional is the item the form describes, for laying out copy rows
// before it's saved.
func (d itemFormData) provisional() catalog.Item {
	return catalog.Item{Kind: d.Kind.Name(), Details: d.Details}
}

// copyGroups lays out the add page's copies table.
func (d itemFormData) copyGroups() []newCopyGroup {
	return groupCopies(d.Kind, d.provisional(), d.Copies)
}

// hasSeasonRows reports whether the add page's copies table lists seasons,
// which then show their own gap rows.
func (d itemFormData) hasSeasonRows() bool {
	for _, g := range d.copyGroups() {
		if g.Season > 0 {
			return true
		}
	}
	return false
}

// copyColumns is how many columns the add page's copies table has.
func (d itemFormData) copyColumns() int {
	n := 2 // format and actions
	if d.Kind.Seasonal() {
		n++
	}
	if d.tracksRipped() {
		n++
	}
	return n
}

// tracksRipped reports whether the copies table needs a Ripped column.
func (d itemFormData) tracksRipped() bool {
	_, applies := d.Kind.Ripped(nil)
	return applies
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

func (s *server) newItemPage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	data, ok := s.addForm(r, q.Get("kind"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := s.loadAddImport(r, q, &data); err != nil {
		s.fail(w, r, err)
		return
	}
	data.Title = q.Get("title")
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
	} else if data.Import != nil {
		data.Year = q.Get("year")
	}
	if id := parseID(q.Get("added")); id != 0 {
		// The item may have been deleted since; then there's nothing to show.
		if view, err := s.cfg.Catalog.GetItem(r.Context(), id); err == nil {
			data.Added = &view.Item
		}
	}
	data.CopyDefaults = copyDefaults{Format: q.Get("format"), Ripped: q.Get("ripped") != ""}
	// An import line starts with its copy.
	if data.Import != nil && !data.Kind.Seasonal() {
		data.Copies = addCopy(nil, "", data.CopyDefaults)
	}
	s.render(w, r, http.StatusOK, s.page(r, "Add an item", addItemForm(data)))
}

// createItem saves the item and any copies added on the page, for the
// viewer's household. Wishlist entries are added on the item page. "Add and add
// another" returns to a fresh add page for the same kind.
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
	in, errs := s.readAddDraft(r, &data)
	copies, copiesOK := parseCopies(data.Form, data.provisional(), data.Household.ID, data.Copies)
	if len(errs) > 0 || !copiesOK {
		data.Errors = errs
		s.render(w, r, http.StatusUnprocessableEntity, s.page(r, "Add an item", addItemForm(data)))
		return
	}

	var item catalog.Item
	var err error
	if data.Import != nil {
		err = s.cfg.Import.AddManual(r.Context(), data.Household.ID, data.Import.ID, in, copies)
	} else {
		item, err = s.cfg.Catalog.CreateItem(r.Context(), in, copies, nil)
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
		http.Redirect(w, r, addAnotherURL(data.Kind.Name(), item.ID, lastDefaults(data.Copies)), http.StatusSeeOther)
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
		for _, field := range []string{"title", "year", "sort_title", "artist", "season_count"} {
			if value := m.Values.Get(field); value != "" && strings.TrimSpace(r.PostForm.Get(field)) == "" {
				r.PostForm.Set(field, value)
			}
		}
	}
	_, data.Errors = s.readAddDraft(r, &data)
	data.Lookup.Message = match.Message
	if m := match.Picked; m != nil {
		data.Lookup.Picked = m
		data.Lookup.Existing = match.Existing
		data.External = &catalog.ExternalRef{Provider: m.Provider, ID: m.ID}
	}
	s.render(w, r, http.StatusOK, s.page(r, "Add an item", addItemForm(data)))
}

// switchItemKind carries only fields shared by every kind.
func (s *server) switchItemKind(w http.ResponseWriter, r *http.Request, kind string) {
	data, ok := s.addForm(r, kind)
	if !ok || r.Form.Has("import") {
		http.NotFound(w, r)
		return
	}
	data.Title = r.PostFormValue("title")
	data.Year = r.PostFormValue("year")
	data.SortTitle = r.PostFormValue("sort_title")
	data.Notes = r.PostFormValue("notes")
	if l, ok := s.cfg.Lookups[kind]; ok {
		data.Lookup = lookupData{Lookup: l, Kind: data.Kind, Query: data.Title}
	}
	s.render(w, r, http.StatusOK, s.page(r, "Add an item", addItemForm(data)))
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

func (s *server) readAddDraft(r *http.Request, data *itemFormData) (catalog.ItemInput, formErrors) {
	in, errs := readItemForm(r.PostForm, data)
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
	data.CopyDefaults = copyDefaults{
		Format: r.PostFormValue("default_format"), Ripped: r.PostFormValue("default_ripped") != "",
	}
	data.Copies = readCopies(r.PostForm)
	return in, errs
}

// addAnotherURL is the add page after an "add another", noting what was
// added and starting new copies like the last ones.
func addAnotherURL(kind string, added int64, defaults copyDefaults) string {
	q := url.Values{"kind": {kind}, "added": {strconv.FormatInt(added, 10)}}
	if defaults.Format != "" {
		q.Set("format", defaults.Format)
	}
	if defaults.Ripped {
		q.Set("ripped", "on")
	}
	return "/items/new?" + q.Encode()
}
