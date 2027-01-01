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
	Saved    bool  // just edited, and still not ripped
	Edited   bool  // focus Edit, whose form just closed
	Focus    bool  // focus the row's main action
	Filter   int64 // the collection the list is filtered by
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
// collection, to go back to.
func ripURL(copyID int64, suffix string, filter int64) string {
	path := ripNeededPath + "/" + strconv.FormatInt(copyID, 10) + suffix
	if filter != 0 {
		path += "?" + url.Values{"collection": {idText(filter)}}.Encode()
	}
	return path
}

// ripListURL is the list, keeping the row of the copy done if it isn't 0.
func ripListURL(filter, done int64) string {
	q := url.Values{}
	if filter != 0 {
		q.Set("collection", idText(filter))
	}
	if done != 0 {
		q.Set("done", strconv.FormatInt(done, 10))
	}
	if len(q) == 0 {
		return ripNeededPath
	}
	return ripNeededPath + "?" + q.Encode()
}

func (s *server) newRipCandidate(c catalog.OwnedCopy, filter int64) ripCandidate {
	text := formatText(c.Copy)
	if c.Season > 0 {
		text = "Season " + strconv.Itoa(c.Season) + " · " + text
	}
	return ripCandidate{
		Item: c.Item, Meta: s.itemMeta(c.Item), CopyID: c.Copy.ID, CopyText: text, Ripped: c.Ripped, Filter: filter,
	}
}

func (s *server) ripNeededPage(w http.ResponseWriter, r *http.Request) {
	// Kinds that don't track ripping aren't in the filter.
	collections := slices.DeleteFunc(viewerFrom(r.Context()).mine(), func(c catalog.Collection) bool {
		kind, ok := s.cfg.Kinds.Get(c.Kind)
		if !ok {
			return true
		}
		_, applies := kind.Ripped(nil)
		return !applies
	})
	filter, done := s.collectionFilter(r), parseID(r.URL.Query().Get("done"))
	if !slices.ContainsFunc(collections, func(c catalog.Collection) bool { return c.ID == filter }) {
		filter = 0
	}
	copies, err := s.catalog(r).CopiesToRip(r.Context(), filter, done)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	candidates := make([]ripCandidate, len(copies))
	for i, c := range copies {
		candidates[i] = s.newRipCandidate(c, filter)
		candidates[i].Saved = c.Copy.ID == done && !c.Ripped
	}
	s.render(w, r, http.StatusOK, s.page(r, ripNeededTitle, ripList(candidates, collections, filter)))
}

// respondRip shows a copy's row as it is now. change marks what just
// happened to it.
func (s *server) respondRip(w http.ResponseWriter, r *http.Request, c catalog.Copy, next string, change func(*ripCandidate)) {
	owned, err := s.catalog(r).OwnedCopy(r.Context(), c.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	row := s.newRipCandidate(owned, s.collectionFilter(r))
	change(&row)
	s.respondRow(w, r, ripRow(row), next+"#"+ripRowID(c.ID))
}

// markRipped marks a copy ripped, or not for Undo.
func (s *server) markRipped(w http.ResponseWriter, r *http.Request) {
	c, _, ok := s.loadCopy(w, r)
	if !ok {
		return
	}
	ripped, done := r.PostFormValue("ripped") != "", int64(0)
	if err := s.catalog(r).SetRipped(r.Context(), c.ID, ripped); err != nil {
		s.fail(w, r, err)
		return
	}
	if ripped {
		done = c.ID
	}
	s.respondRip(w, r, c, ripListURL(s.collectionFilter(r), done), func(row *ripCandidate) { row.Focus = true })
}

func (s *server) editRipCopy(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Vary", "HX-Request, HX-History-Restore-Request")
	c, d, ok := s.loadCopy(w, r)
	if !ok {
		return
	}
	filter := s.collectionFilter(r)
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
			_, err = s.catalog(r).UpdateCopy(r.Context(), c.ID, in)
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
