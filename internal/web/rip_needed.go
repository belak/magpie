package web

import (
	"net/http"
	"strconv"

	"github.com/a-h/templ"

	"github.com/belak/magpie/internal/catalog"
)

const (
	ripNeededTitle   = "Rip Needed"
	ripNeededPath    = "/rip-needed"
	ripSavedNotice   = "Copy saved."
	ripChangedNotice = "That copy no longer needs ripping."
)

type ripListState struct {
	EditID  int64
	Draft   copyFormData
	FocusID int64
	Notice  string
}

func ripEditURL(id int64) templ.SafeURL {
	return templ.SafeURL(ripNeededPath + "/" + strconv.FormatInt(id, 10))
}

// isFragment reports whether htmx wants part of a page, not a full one.
func isFragment(r *http.Request) bool {
	return isHTMX(r) && r.Header.Get("HX-History-Restore-Request") != "true"
}

type ripCandidate struct {
	Item     catalog.Item
	Meta     string
	CopyID   int64
	CopyText string
}

func ripCandidates(view catalog.ItemView, kind catalog.Kind, householdID int64) []ripCandidate {
	var copies []catalog.Copy
	for _, c := range view.Copies {
		if c.HouseholdID != householdID {
			continue
		}
		if ripped, applies := kind.Ripped(c.Details); applies && !ripped {
			copies = append(copies, c)
		}
	}
	if len(copies) == 0 {
		return nil
	}

	meta := metaLine(view.Item, kind)
	out := make([]ripCandidate, 0, len(copies))
	for _, g := range kind.Groups(view.Item, copies, nil) {
		for _, c := range g.Copies {
			text := formatText(c)
			if g.Season > 0 {
				text = "Season " + g.Label + " · " + text
			}
			out = append(out, ripCandidate{
				Item: view.Item, Meta: meta, CopyID: c.ID, CopyText: text,
			})
		}
	}
	return out
}

func (s *server) ripNeededPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Vary", "HX-Request, HX-History-Restore-Request")
	var state ripListState
	switch {
	case r.URL.Query().Has("saved"):
		state.Notice = ripSavedNotice
	case r.URL.Query().Has("changed"):
		state.Notice = ripChangedNotice
	}
	s.renderRipNeeded(w, r, state)
}

func (s *server) renderRipNeeded(w http.ResponseWriter, r *http.Request, state ripListState) {
	householdID := viewerFrom(r.Context()).Household.ID
	views, err := s.cfg.Catalog.Search(r.Context(), catalog.SearchQuery{
		HouseholdID: householdID, Show: catalog.ShowOwned,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var candidates []ripCandidate
	for _, view := range views {
		if kind, ok := s.cfg.Kinds.Get(view.Item.Kind); ok {
			candidates = append(candidates, ripCandidates(view, kind, householdID)...)
		}
	}
	if isFragment(r) {
		s.render(w, r, http.StatusOK, ripQueue(candidates, state))
		return
	}
	s.render(w, r, http.StatusOK, s.page(r, ripNeededTitle, ripList(candidates, state)))
}

func (s *server) editRipCopy(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Vary", "HX-Request, HX-History-Restore-Request")
	c, d, ok := s.loadCopy(w, r)
	if !ok {
		return
	}
	if ripped, applies := d.Kind.Ripped(c.Details); !applies || ripped {
		s.finishRipEdit(w, r, false)
		return
	}
	if r.Method == http.MethodGet && isFragment(r) && r.URL.Query().Has("close") {
		s.renderRipNeeded(w, r, ripListState{FocusID: c.ID})
		return
	}

	draft := editCopyForm(d, c, string(ripEditURL(c.ID)))
	status := http.StatusOK
	if r.Method == http.MethodPost {
		in, err := readCopyForm(r, &draft)
		if err == nil {
			_, err = s.cfg.Catalog.UpdateCopy(r.Context(), c.ID, d.Household.ID, in)
		}
		if err == nil {
			s.finishRipEdit(w, r, true)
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

	if isFragment(r) {
		s.renderRipNeeded(w, r, ripListState{EditID: c.ID, Draft: draft})
		return
	}
	s.render(w, r, status, s.page(r, draft.heading(), ripCopyPage(draft)))
}

func (s *server) finishRipEdit(w http.ResponseWriter, r *http.Request, saved bool) {
	query, notice := "?changed=1", ripChangedNotice
	if saved {
		query, notice = "?saved=1", ripSavedNotice
	}
	if isFragment(r) {
		s.renderRipNeeded(w, r, ripListState{Notice: notice})
		return
	}
	http.Redirect(w, r, ripNeededPath+query, http.StatusSeeOther)
}
