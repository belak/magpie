package web

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/belak/magpie/internal/catalog"
)

// summaryLine is one household's copies and wants of an item.
type summaryLine struct {
	Household string
	Text      string
}

// summaryLines describes an item per household, viewer's household first
// (labeled "Yours"), skipping households with nothing to say.
func summaryLines(view catalog.ItemView, kind catalog.Kind, households []catalog.Household, viewerID int64) []summaryLine {
	var lines []summaryLine
	add := func(h catalog.Household, label string) {
		var copies []catalog.Copy
		for _, c := range view.Copies {
			if c.HouseholdID == h.ID {
				copies = append(copies, c)
			}
		}
		var wants []catalog.Want
		for _, w := range view.Wants {
			if w.HouseholdID == h.ID {
				wants = append(wants, w)
			}
		}
		if text := kind.Summary(view.Item, copies, wants); text != "" {
			lines = append(lines, summaryLine{Household: label, Text: text})
		}
	}

	for _, h := range households {
		if h.ID == viewerID {
			add(h, "Yours")
		}
	}
	for _, h := range households {
		if h.ID != viewerID {
			add(h, h.Name)
		}
	}
	return lines
}

type resultRow struct {
	Item      catalog.Item
	KindLabel string
	Lines     []summaryLine
}

type searchForm struct {
	Text        string
	Kind        string
	HouseholdID int64
	Kinds       []catalog.Kind
	Households  []catalog.Household
}

func (s *server) home(w http.ResponseWriter, r *http.Request) {
	households, err := s.cfg.Catalog.Households(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}

	form := searchForm{
		Text:       strings.TrimSpace(r.URL.Query().Get("q")),
		Kind:       r.URL.Query().Get("kind"),
		Kinds:      s.cfg.Kinds.All(),
		Households: households,
	}
	form.HouseholdID, _ = strconv.ParseInt(r.URL.Query().Get("household"), 10, 64)

	views, err := s.cfg.Catalog.Search(r.Context(), catalog.SearchQuery{
		Text: form.Text, Kind: form.Kind, HouseholdID: form.HouseholdID,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}

	viewerID := viewerFrom(r.Context()).Household.ID
	rows := make([]resultRow, 0, len(views))
	for _, v := range views {
		kind, ok := s.cfg.Kinds.Get(v.Item.Kind)
		if !ok {
			continue
		}
		rows = append(rows, resultRow{
			Item:      v.Item,
			KindLabel: kind.Label(),
			Lines:     summaryLines(v, kind, households, viewerID),
		})
	}

	if isHTMX(r) {
		s.render(w, r, http.StatusOK, SearchResults(rows))
		return
	}
	s.render(w, r, http.StatusOK, s.page(r, "Magpie", searchPage(form, rows)))
}
