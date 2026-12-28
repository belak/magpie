package web

import (
	"net/http"
	"slices"

	"github.com/belak/magpie/internal/catalog"
)

const (
	missingSeasonsTitle = "Missing seasons"
	missingSeasonsPath  = "/missing-seasons"
)

// missingShow is a show your household owns part of, with the seasons it
// has no copy of and hasn't wishlisted.
type missingShow struct {
	Item    catalog.Item
	Meta    string
	Seasons []int
}

func missingSeasons(view catalog.ItemView, kind catalog.Kind, householdID int64) []int {
	if !kind.Seasonal() {
		return nil
	}
	groups := householdGroups(view, kind, householdID)
	if wishesForAll(groups) || !slices.ContainsFunc(groups, func(g catalog.Group) bool {
		return len(g.Copies) > 0
	}) {
		return nil
	}
	var out []int
	for _, g := range groups {
		if g.Season > 0 && len(g.Copies) == 0 && len(g.Wants) == 0 {
			out = append(out, g.Season)
		}
	}
	return out
}

func (s *server) missingSeasonsPage(w http.ResponseWriter, r *http.Request) {
	householdID := viewerFrom(r.Context()).Household.ID
	var shows []missingShow
	err := s.eachItem(r, catalog.SearchQuery{HouseholdID: householdID, Show: catalog.ShowOwned},
		func(view catalog.ItemView, kind catalog.Kind) {
			if seasons := missingSeasons(view, kind, householdID); len(seasons) > 0 {
				shows = append(shows, missingShow{Item: view.Item, Meta: metaLine(view.Item, kind), Seasons: seasons})
			}
		})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, s.page(r, missingSeasonsTitle, missingSeasonList(shows)))
}
