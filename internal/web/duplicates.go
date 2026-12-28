package web

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/belak/magpie/internal/catalog"
)

const (
	duplicatesTitle = "Duplicates"
	duplicatesPath  = "/duplicates"
)

// duplicate is an item, or one season of a show, your household has more
// than one copy of.
type duplicate struct {
	Item       catalog.Item
	Meta       string
	CopyText   string
	SameFormat bool // at least two of the copies share a format
}

func duplicates(view catalog.ItemView, kind catalog.Kind, householdID int64) []duplicate {
	var out []duplicate
	for _, g := range householdGroups(view, kind, householdID) {
		if len(g.Copies) < 2 {
			continue
		}
		var formats []string
		counts := map[string]int{}
		for _, c := range g.Copies {
			f := c.Format
			if f == "" {
				f = "no format"
			}
			if counts[f] == 0 {
				formats = append(formats, f)
			}
			counts[f]++
		}
		parts := make([]string, 0, len(formats))
		for _, f := range formats {
			if counts[f] > 1 {
				f = strconv.Itoa(counts[f]) + " × " + f
			}
			parts = append(parts, f)
		}
		text := strings.Join(parts, ", ")
		if g.Season > 0 {
			text = "Season " + g.Label + " · " + text
		}
		out = append(out, duplicate{
			Item: view.Item, Meta: metaLine(view.Item, kind), CopyText: text,
			SameFormat: len(formats) < len(g.Copies),
		})
	}
	return out
}

func (s *server) duplicatesPage(w http.ResponseWriter, r *http.Request) {
	householdID := viewerFrom(r.Context()).Household.ID
	views, err := s.cfg.Catalog.Search(r.Context(), catalog.SearchQuery{
		HouseholdID: householdID, Show: catalog.ShowOwned,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var same, different []duplicate
	for _, view := range views {
		kind, ok := s.cfg.Kinds.Get(view.Item.Kind)
		if !ok {
			continue
		}
		for _, d := range duplicates(view, kind, householdID) {
			if d.SameFormat {
				same = append(same, d)
			} else {
				different = append(different, d)
			}
		}
	}
	s.render(w, r, http.StatusOK, s.page(r, duplicatesTitle, duplicateList(same, different)))
}
