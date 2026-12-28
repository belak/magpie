package web

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/belak/magpie/internal/catalog"
)

const (
	ripNeededLabel  = "Rip Needed"
	wishlistedLabel = "Wishlisted"
	upgradeLabel    = "Upgrade"
)

// resultRow shows each action once in the selected household scope.
type resultRow struct {
	Item       catalog.Item
	Meta       string
	RipNeeded  bool
	Wishlisted bool
	Upgrade    bool
}

func newResultRow(view catalog.ItemView, kind catalog.Kind, householdID int64) resultRow {
	row := resultRow{Item: view.Item, Meta: metaLine(view.Item, kind)}
	var copies []catalog.Copy
	var formats []string
	for _, c := range view.Copies {
		if householdID != 0 && c.HouseholdID != householdID {
			continue
		}
		copies = append(copies, c)
		if c.Format != "" && !slices.Contains(formats, c.Format) {
			formats = append(formats, c.Format)
		}
		if ripped, applies := kind.Ripped(c.Details); applies && !ripped {
			row.RipNeeded = true
		}
	}
	row.Wishlisted = slices.ContainsFunc(view.Wants, func(w catalog.Want) bool {
		return householdID == 0 || w.HouseholdID == householdID
	})
	if len(copies) == 0 {
		row.Meta += " · Not owned"
	} else if len(formats) > 0 {
		row.Meta += " · " + strings.Join(formats, ", ")
	}
	for _, group := range kind.Groups(view.Item, copies, nil) {
		if groupNeedsUpgrade(kind, group.Copies) {
			row.Upgrade = true
			break
		}
	}
	return row
}

// An upgrade is still needed when the same household lacks a better copy
// of the item (or season), as in the Upgrade search filter.
func groupNeedsUpgrade(kind catalog.Kind, copies []catalog.Copy) bool {
	better := make(map[int64]bool)
	for _, c := range copies {
		switch c.Format {
		case "", "Other", "Digital":
			continue
		}
		if !kind.WorthUpgrading(c.Format) {
			better[c.HouseholdID] = true
		}
	}
	return slices.ContainsFunc(copies, func(c catalog.Copy) bool {
		return kind.WorthUpgrading(c.Format) && !better[c.HouseholdID]
	})
}

// searchResult is what the results list shows.
type searchResult struct {
	Rows      []resultRow
	Truncated bool   // more matched than Rows holds
	Text      string // the search text, offered as a title when nothing matches
	Kind      string
	Filtered  bool
}

func (r searchResult) clearFiltersURL() templ.SafeURL {
	if r.Text == "" {
		return "/"
	}
	return templ.SafeURL("/?" + url.Values{"q": {r.Text}}.Encode())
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
	{catalog.ShowWishlist, wishlistedLabel},
	{catalog.ShowUnripped, ripNeededLabel},
	{catalog.ShowUpgrade, upgradeLabel},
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

	res, err := s.search(r, form)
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

func (s *server) search(r *http.Request, form searchForm) (searchResult, error) {
	q := catalog.SearchQuery{Text: form.Text, Kind: form.Kind, HouseholdID: form.HouseholdID, Show: form.Show}
	if form.Text != "" {
		q.Limit = textSearchLimit + 1
	}
	views, err := s.cfg.Catalog.Search(r.Context(), q)
	if err != nil {
		return searchResult{}, err
	}
	res := searchResult{
		Text:     form.Text,
		Kind:     form.Kind,
		Filtered: form.Kind != "" || form.HouseholdID != 0 || form.Show != "",
	}
	if form.Text != "" && len(views) > textSearchLimit {
		res.Truncated = true
		views = views[:textSearchLimit]
	}

	for _, v := range views {
		kind, ok := s.cfg.Kinds.Get(v.Item.Kind)
		if !ok {
			continue
		}
		res.Rows = append(res.Rows, newResultRow(v, kind, form.HouseholdID))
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
