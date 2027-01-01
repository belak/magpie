package web

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/belak/magpie/internal/catalog"
)

const (
	duplicatesTitle = "Duplicate copies"
	duplicatesPath  = "/duplicates"
)

// duplicate is an item, or one season of a show, you have more than one copy of.
type duplicate struct {
	Item       catalog.Item
	Meta       string
	CopyText   string
	SameFormat bool // at least two of the copies share a format
}

func duplicates(view catalog.ItemView, kind catalog.Kind) []duplicate {
	var out []duplicate
	for _, g := range kind.Groups(view.Item, view.Copies, view.Wants) {
		if len(g.Copies) < 2 {
			continue
		}
		var formats []string
		counts := map[string]int{}
		for _, c := range g.Copies {
			f := c.Format
			switch {
			case !hasFormats(kind):
				f = "copies"
			case f == "":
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
				sep := " × "
				if !hasFormats(kind) {
					sep = " "
				}
				f = strconv.Itoa(counts[f]) + sep + f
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
	var same, different []duplicate
	err := s.eachItem(r, catalog.SearchQuery{Mine: true, Show: catalog.ShowOwned},
		func(view catalog.ItemView, kind catalog.Kind) {
			for _, d := range duplicates(view, kind) {
				if d.SameFormat {
					same = append(same, d)
				} else {
					different = append(different, d)
				}
			}
		})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, s.page(r, duplicatesTitle, duplicateList(same, different)))
}
