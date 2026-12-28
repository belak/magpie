package web

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/belak/magpie/internal/catalog"
)

const (
	missingSeasonsTitle  = "Missing seasons"
	missingSeasonsPath   = "/missing-seasons"
	missingWishedNotice  = "Added to your wishlist."
	missingCopiedNotice  = "Copy added."
	missingChangedNotice = "That season is no longer missing."
)

// missingSeason is a season your household has no copy of and hasn't
// wishlisted, from a show it owns part of.
type missingSeason struct {
	Item   catalog.Item
	Meta   string
	Season int
}

func (m missingSeason) path(action string) string {
	return missingSeasonsPath + "/" + strconv.FormatInt(m.Item.ID, 10) + "/" + action +
		"?season=" + strconv.Itoa(m.Season)
}

// missingDraft is an open form: exactly one of Wish and Copy is set.
type missingDraft struct {
	Wish *wishFormData
	Copy *copyFormData
}

func (d missingDraft) action() string {
	switch {
	case d.Wish != nil:
		return d.Wish.Action
	case d.Copy != nil:
		return d.Copy.Action
	}
	return ""
}

func (d missingDraft) heading() string {
	if d.Wish != nil {
		return d.Wish.heading()
	}
	return "Add a copy of " + d.Copy.Item.Title
}

func (d missingDraft) button() string {
	if d.Wish != nil {
		return "Add to wishlist for " + d.Wish.Household.Name
	}
	return "Add copy for " + d.Copy.Household.Name
}

type missingListState struct {
	Draft  missingDraft
	Focus  string // path of the action to focus
	Notice string
}

func missingSeasons(view catalog.ItemView, kind catalog.Kind, householdID int64) []missingSeason {
	if !kind.Seasonal() {
		return nil
	}
	groups := householdGroups(view, kind, householdID)
	if wishesForAll(groups) || !slices.ContainsFunc(groups, func(g catalog.Group) bool {
		return len(g.Copies) > 0
	}) {
		return nil
	}
	var out []missingSeason
	for _, g := range groups {
		if g.Season > 0 && len(g.Copies) == 0 && len(g.Wants) == 0 {
			out = append(out, missingSeason{Item: view.Item, Meta: metaLine(view.Item, kind), Season: g.Season})
		}
	}
	return out
}

func (s *server) missingSeasonsPage(w http.ResponseWriter, r *http.Request) {
	var state missingListState
	switch {
	case r.URL.Query().Has("wished"):
		state.Notice = missingWishedNotice
	case r.URL.Query().Has("added"):
		state.Notice = missingCopiedNotice
	case r.URL.Query().Has("changed"):
		state.Notice = missingChangedNotice
	}
	s.renderMissingSeasons(w, r, state)
}

func (s *server) renderMissingSeasons(w http.ResponseWriter, r *http.Request, state missingListState) {
	householdID := viewerFrom(r.Context()).Household.ID
	views, err := s.cfg.Catalog.Search(r.Context(), catalog.SearchQuery{
		HouseholdID: householdID, Show: catalog.ShowOwned,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var missing []missingSeason
	for _, view := range views {
		if kind, ok := s.cfg.Kinds.Get(view.Item.Kind); ok {
			missing = append(missing, missingSeasons(view, kind, householdID)...)
		}
	}
	w.Header().Set("Vary", "HX-Request, HX-History-Restore-Request")
	if isFragment(r) {
		s.render(w, r, http.StatusOK, missingSeasonRows(missing, state))
		return
	}
	s.render(w, r, http.StatusOK, s.page(r, missingSeasonsTitle, missingSeasonList(missing, state)))
}

// addMissingSeason shows and saves the form that wishlists a missing
// season or adds a copy of it.
func (s *server) addMissingSeason(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Vary", "HX-Request, HX-History-Restore-Request")
	action := r.PathValue("action")
	if action != "wishlist" && action != "copy" {
		http.NotFound(w, r)
		return
	}
	season, err := strconv.Atoi(r.URL.Query().Get("season"))
	if err != nil || season < 1 {
		http.NotFound(w, r)
		return
	}
	d, ok := s.loadItem(w, r)
	if !ok {
		return
	}
	missing := missingSeasons(d.View, d.Kind, d.Household.ID)
	index := slices.IndexFunc(missing, func(m missingSeason) bool { return m.Season == season })
	if index < 0 {
		s.finishMissingSeason(w, r, "changed", missingChangedNotice)
		return
	}
	path := missing[index].path(action)
	if r.Method == http.MethodGet && isFragment(r) && r.URL.Query().Has("close") {
		s.renderMissingSeasons(w, r, missingListState{Focus: path})
		return
	}

	var draft missingDraft
	if action == "wishlist" {
		draft.Wish, err = s.missingWish(r, d, path, season)
	} else {
		draft.Copy, err = s.missingCopy(r, d, path)
	}
	status := http.StatusOK
	if err != nil {
		errs, ok := formErrorsFor(err)
		if !ok {
			s.fail(w, r, err)
			return
		}
		if draft.Wish != nil {
			draft.Wish.Errors = errs
		} else {
			draft.Copy.Errors = errs
		}
		status = http.StatusUnprocessableEntity
	} else if r.Method == http.MethodPost {
		if action == "wishlist" {
			s.finishMissingSeason(w, r, "wished", missingWishedNotice)
		} else {
			s.finishMissingSeason(w, r, "added", missingCopiedNotice)
		}
		return
	}

	if isFragment(r) {
		s.renderMissingSeasons(w, r, missingListState{Draft: draft})
		return
	}
	s.render(w, r, status, s.page(r, draft.heading(), missingSeasonPage(draft)))
}

// missingWish builds the wishlist form for a season, and saves it on POST.
func (s *server) missingWish(r *http.Request, d itemPageData, path string, season int) (*wishFormData, error) {
	data := newWishForm(d)
	data.Action = path
	if r.Method != http.MethodPost {
		parsed, err := d.Form.ParseWants(d.View.Item, url.Values{"want_seasons": {strconv.Itoa(season)}})
		if err == nil && len(parsed) == 1 {
			data.Details = parsed[0]
		}
		return &data, err
	}
	ins, err := readWishForm(r, &data)
	if err != nil {
		return &data, err
	}
	for _, in := range ins {
		if _, err := s.cfg.Catalog.AddWant(r.Context(), d.View.Item.ID, in); err != nil {
			return &data, err
		}
	}
	return &data, nil
}

// missingCopy builds the copy form, pre-filling the season from the query,
// and saves it on POST.
func (s *server) missingCopy(r *http.Request, d itemPageData, path string) (*copyFormData, error) {
	data := newCopyForm(d, path)
	if r.Method != http.MethodPost {
		var err error
		data.Details, err = d.Form.ParseCopy(d.View.Item, r.URL.Query())
		return &data, err
	}
	in, err := readCopyForm(r, &data)
	if err == nil {
		_, err = s.cfg.Catalog.AddCopy(r.Context(), d.View.Item.ID, in)
	}
	return &data, err
}

func (s *server) finishMissingSeason(w http.ResponseWriter, r *http.Request, query, notice string) {
	if isFragment(r) {
		s.renderMissingSeasons(w, r, missingListState{Notice: notice})
		return
	}
	http.Redirect(w, r, missingSeasonsPath+"?"+query+"=1", http.StatusSeeOther)
}
