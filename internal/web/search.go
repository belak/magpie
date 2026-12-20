package web

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/belak/magpie/internal/catalog"
)

// householdSummary is another household's copies and wishlist of an
// item, as phrases.
type householdSummary struct {
	Name  string
	Parts []catalog.SummaryPart
}

// rowSummaries describes an item for the viewer's household, and for every
// other household with something to say.
func rowSummaries(view catalog.ItemView, kind catalog.Kind, households []catalog.Household, viewerID int64) (yours []catalog.SummaryPart, others []householdSummary) {
	for _, h := range households {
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
		parts := kind.Summary(view.Item, copies, wants)
		switch {
		case h.ID == viewerID:
			yours = parts
		case len(parts) > 0:
			others = append(others, householdSummary{Name: h.Name, Parts: parts})
		}
	}
	return yours, others
}

// resultRow is one item in the results list: its title and meta, the
// viewer's household's copies beside the title, and other households'
// beside the meta.
type resultRow struct {
	Item   catalog.Item
	Meta   string // "1997 · Movie", or "Andrea Bocelli · 1997"
	Yours  []catalog.SummaryPart
	Others []householdSummary
}

// searchResult is what the results list shows.
type searchResult struct {
	Rows      []resultRow
	Truncated bool   // more matched than Rows holds
	Text      string // the search text, offered as a title when nothing matches
}

// textSearchLimit caps text searches to the best matches. Lists without
// search text show everything.
const textSearchLimit = 50

type searchForm struct {
	Text        string
	Kind        string
	HouseholdID int64
	Show        string
	Kinds       []catalog.Kind
	Households  []catalog.Household
}

// showChoice is one option of the search page's Show filter.
type showChoice struct {
	Value string
	Label string
}

// showChoices narrow the list to what needs doing, for the chosen
// household or any household.
var showChoices = []showChoice{
	{"", "Everything"},
	{catalog.ShowWishlist, "Wishlist"},
	{catalog.ShowUnripped, "Not ripped"},
	{catalog.ShowUpgrade, "Worth upgrading"},
	{catalog.ShowUnowned, "Not owned"},
}

// parseShow keeps a Show value only if it's one of showChoices.
func parseShow(v string) string {
	for _, c := range showChoices {
		if c.Value == v {
			return v
		}
	}
	return ""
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
		Show:       parseShow(r.URL.Query().Get("show")),
		Kinds:      s.cfg.Kinds.All(),
		Households: households,
	}
	form.HouseholdID, _ = strconv.ParseInt(r.URL.Query().Get("household"), 10, 64)

	res, err := s.search(r, form, households)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	// The same URL returns a fragment or a page depending on HX-Request.
	w.Header().Set("Vary", "HX-Request")
	if isHTMX(r) && r.Header.Get("HX-History-Restore-Request") != "true" {
		s.render(w, r, http.StatusOK, SearchResults(res))
		return
	}
	s.render(w, r, http.StatusOK, s.page(r, "Magpie", searchPage(form, res)))
}

func (s *server) search(r *http.Request, form searchForm, households []catalog.Household) (searchResult, error) {
	q := catalog.SearchQuery{Text: form.Text, Kind: form.Kind, HouseholdID: form.HouseholdID, Show: form.Show}
	if form.Text != "" {
		q.Limit = textSearchLimit + 1
	}
	views, err := s.cfg.Catalog.Search(r.Context(), q)
	if err != nil {
		return searchResult{}, err
	}
	res := searchResult{Text: form.Text}
	if form.Text != "" && len(views) > textSearchLimit {
		res.Truncated = true
		views = views[:textSearchLimit]
	}

	viewerID := viewerFrom(r.Context()).Household.ID
	for _, v := range views {
		kind, ok := s.cfg.Kinds.Get(v.Item.Kind)
		if !ok {
			continue
		}
		row := resultRow{Item: v.Item, Meta: metaLine(v.Item, kind)}
		row.Yours, row.Others = rowSummaries(v, kind, households, viewerID)
		res.Rows = append(res.Rows, row)
	}
	return res, nil
}

// metaLine describes an item under its title: its byline and year when it
// has one, like an album's artist ("Andrea Bocelli · 1997"), else its year
// and kind ("1997 · Movie").
func metaLine(item catalog.Item, kind catalog.Kind) string {
	var parts []string
	byline := kind.Byline(item.Details)
	if byline != "" {
		parts = append(parts, byline)
	}
	if item.Year != nil {
		parts = append(parts, strconv.FormatInt(*item.Year, 10))
	}
	if byline == "" {
		parts = append(parts, kind.Label())
	}
	return strings.Join(parts, " · ")
}

// newItemURL links to the add page, carrying kind and title.
func newItemURL(kind, title string) templ.SafeURL {
	q := url.Values{}
	if kind != "" {
		q.Set("kind", kind)
	}
	if title != "" {
		q.Set("title", title)
	}
	if len(q) == 0 {
		return "/items/new"
	}
	return templ.SafeURL("/items/new?" + q.Encode())
}

// addURL links to an item's add-copy or add-to-wishlist page, carrying the
// season.
func addURL(to string, itemID int64, season int) templ.SafeURL {
	path := itemPath(itemID, "/copies/new")
	if to == "wishlist" {
		path = itemPath(itemID, "/wishlist/new")
	}
	if season > 0 {
		path += "?season=" + strconv.Itoa(season)
	}
	return templ.SafeURL(path)
}

// partTitle describes a format tag in full, for its tooltip: "DVD, not
// ripped, worth upgrading".
func partTitle(p catalog.SummaryPart) string {
	parts := []string{p.Text}
	if p.NotRipped != "" {
		parts = append(parts, p.NotRipped)
	} else {
		parts = append(parts, "ripped")
	}
	if p.Upgrade {
		parts = append(parts, "worth upgrading")
	}
	return strings.Join(parts, ", ")
}
