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
	Item     catalog.Item
	Meta     string
	CopyText string
}

// duplicateText counts the copies by format: "2 × DVD, Blu-ray".
func duplicateText(d catalog.Duplicate, kind catalog.Kind) string {
	var formats []string
	counts := map[string]int{}
	for _, c := range d.Copies {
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
	if d.Season > 0 {
		text = "Season " + strconv.Itoa(d.Season) + " · " + text
	}
	return text
}

func (s *server) duplicatesPage(w http.ResponseWriter, r *http.Request) {
	found, err := s.catalog(r).Duplicates(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var same, different []duplicate
	for _, d := range found {
		kind, ok := s.cfg.Kinds.Get(d.Item.Kind)
		if !ok {
			continue
		}
		row := duplicate{Item: d.Item, Meta: metaLine(d.Item, kind), CopyText: duplicateText(d, kind)}
		if d.SameFormat {
			same = append(same, row)
		} else {
			different = append(different, row)
		}
	}
	s.render(w, r, http.StatusOK, s.page(r, duplicatesTitle, duplicateList(same, different)))
}
