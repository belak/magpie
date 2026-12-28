package web

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/belak/magpie/internal/catalog"
)

const (
	ripNeededTitle = "Rip Needed"
	ripNeededPath  = "/rip-needed"
)

// ripCandidate is a copy to rip, or one just ripped that keeps its row.
type ripCandidate struct {
	Item     catalog.Item
	Meta     string
	CopyID   int64
	CopyText string
	Ripped   bool
	Saved    bool   // just edited, and still not ripped
	Edited   bool   // focus Edit, whose form just closed
	Focus    bool   // focus the row's main action
	Filter   string // the kind the list is filtered by
}

func (c ripCandidate) row() toolRow {
	row := toolRow{ID: ripRowID(c.CopyID), Item: c.Item, Meta: c.Meta, Text: c.CopyText}
	switch {
	case c.Ripped:
		row.Status = "✓ Ripped"
	case c.Saved:
		row.Status = "Saved"
	}
	return row
}

func (c ripCandidate) context() string { return c.Item.Title + ", " + c.CopyText }

func ripRowID(copyID int64) string { return "copy-" + strconv.FormatInt(copyID, 10) }

// ripURL is a copy's form, or its action at suffix. filter is the list's
// kind, to go back to.
func ripURL(copyID int64, suffix, filter string) string {
	path := ripNeededPath + "/" + strconv.FormatInt(copyID, 10) + suffix
	if filter != "" {
		path += "?" + url.Values{"kind": {filter}}.Encode()
	}
	return path
}

// ripListURL is the list, keeping the row of the copy done if it isn't 0.
func ripListURL(filter string, done int64) string {
	q := url.Values{}
	if filter != "" {
		q.Set("kind", filter)
	}
	if done != 0 {
		q.Set("done", strconv.FormatInt(done, 10))
	}
	if len(q) == 0 {
		return ripNeededPath
	}
	return ripNeededPath + "?" + q.Encode()
}

// ripCandidates lists a household's copies that aren't ripped, and the copy
// done even if it is.
func ripCandidates(view catalog.ItemView, kind catalog.Kind, householdID, done int64) []ripCandidate {
	var out []ripCandidate
	for _, g := range householdGroups(view, kind, householdID) {
		for _, c := range g.Copies {
			ripped, applies := kind.Ripped(c.Details)
			if !applies || (ripped && c.ID != done) {
				continue
			}
			text := formatText(c)
			if g.Season > 0 {
				text = "Season " + g.Label + " · " + text
			}
			out = append(out, ripCandidate{
				Item: view.Item, Meta: metaLine(view.Item, kind), CopyID: c.ID, CopyText: text, Ripped: ripped,
			})
		}
	}
	return out
}

func (s *server) ripNeededPage(w http.ResponseWriter, r *http.Request) {
	// Kinds that don't track ripping aren't in the filter.
	kinds := slices.DeleteFunc(slices.Clone(s.cfg.Kinds.All()), func(k catalog.Kind) bool {
		_, applies := k.Ripped(nil)
		return !applies
	})
	filter, done := s.kindFilter(r), parseID(r.URL.Query().Get("done"))
	if !slices.ContainsFunc(kinds, func(k catalog.Kind) bool { return k.Name() == filter }) {
		filter = ""
	}
	householdID := viewerFrom(r.Context()).Household.ID
	var candidates []ripCandidate
	err := s.eachItem(r, catalog.SearchQuery{Kind: filter, HouseholdID: householdID, Show: catalog.ShowOwned},
		func(view catalog.ItemView, kind catalog.Kind) {
			candidates = append(candidates, ripCandidates(view, kind, householdID, done)...)
		})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	for i := range candidates {
		c := &candidates[i]
		c.Filter = filter
		c.Saved = c.CopyID == done && !c.Ripped
	}
	s.render(w, r, http.StatusOK, s.page(r, ripNeededTitle, ripList(candidates, kinds, filter)))
}

// respondRip shows a copy's row as it is now. change marks what just
// happened to it.
func (s *server) respondRip(w http.ResponseWriter, r *http.Request, c catalog.Copy, next string, change func(*ripCandidate)) {
	view, err := s.cfg.Catalog.GetItem(r.Context(), c.ItemID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	kind, ok := s.cfg.Kinds.Get(view.Item.Kind)
	if !ok {
		s.fail(w, r, catalog.ErrNotFound)
		return
	}
	rows := ripCandidates(view, kind, c.HouseholdID, c.ID)
	i := slices.IndexFunc(rows, func(row ripCandidate) bool { return row.CopyID == c.ID })
	if i < 0 {
		s.fail(w, r, catalog.ErrNotFound)
		return
	}
	row := rows[i]
	row.Filter = s.kindFilter(r)
	change(&row)
	s.respondRow(w, r, ripRow(row), next+"#"+ripRowID(c.ID))
}

// markRipped marks a copy ripped, or not for Undo.
func (s *server) markRipped(w http.ResponseWriter, r *http.Request) {
	c, d, ok := s.loadCopy(w, r)
	if !ok {
		return
	}
	ripped, done := r.PostFormValue("ripped") != "", int64(0)
	if err := s.cfg.Catalog.SetRipped(r.Context(), c.ID, d.Household.ID, ripped); err != nil {
		s.fail(w, r, err)
		return
	}
	if ripped {
		done = c.ID
	}
	s.respondRip(w, r, c, ripListURL(s.kindFilter(r), done), func(row *ripCandidate) { row.Focus = true })
}

func (s *server) editRipCopy(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Vary", "HX-Request, HX-History-Restore-Request")
	c, d, ok := s.loadCopy(w, r)
	if !ok {
		return
	}
	filter := s.kindFilter(r)
	next := ripListURL(filter, c.ID)
	// The form may have been open since before the copy was ripped.
	if ripped, applies := d.Kind.Ripped(c.Details); !applies || ripped {
		s.respondRip(w, r, c, next, func(row *ripCandidate) { row.Focus = true })
		return
	}
	if r.Method == http.MethodGet && isFragment(r) && r.URL.Query().Has("close") {
		s.respondRip(w, r, c, next, func(row *ripCandidate) { row.Edited = true })
		return
	}

	draft := editCopyForm(d, c, ripURL(c.ID, "", filter))
	status := http.StatusOK
	if r.Method == http.MethodPost {
		in, err := readCopyForm(r, &draft)
		if err == nil {
			_, err = s.cfg.Catalog.UpdateCopy(r.Context(), c.ID, d.Household.ID, in)
		}
		if err == nil {
			s.respondRip(w, r, c, next, func(row *ripCandidate) { row.Saved, row.Focus = !row.Ripped, true })
			return
		}
		errs, ok := formErrorsFor(err)
		if !ok {
			s.fail(w, r, err)
			return
		}
		draft.Errors = errs
		status = http.StatusUnprocessableEntity
	}

	list := ripListURL(filter, 0)
	if isFragment(r) {
		s.render(w, r, http.StatusOK, inlineRipCopy(draft, ripRowID(c.ID), list))
		return
	}
	s.render(w, r, status, s.page(r, draft.heading(), ripCopyPage(draft, list)))
}
