package web

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/natsort"
)

// resultRow is one item in the results: who has it and who wants it, or
// why the filters hid it.
type resultRow struct {
	Item   catalog.Item
	Meta   string
	Lines  []resultLine
	Reason string
}

// resultLine is one household's copies or wishes: "Yours: DVD, not ripped".
type resultLine struct {
	Text string
	Kind resultLineKind
}

type resultLineKind int

const (
	lineOther resultLineKind = iota // another household's, or nobody's
	lineYours                       // the viewer's copies
	lineWish                        // the viewer's wishes
)

// newResultRow describes who has view, with the viewer's household first.
// Another household's wishes are listed only when form asks for them.
func newResultRow(view catalog.ItemView, kind catalog.Kind, form searchForm, viewerID int64) resultRow {
	row := resultRow{Item: view.Item, Meta: metaLine(view.Item, kind)}
	var others, wishes []resultLine
	for _, h := range form.Households {
		copies, wants := householdHoldings(view, h.ID)
		mine := h.ID == viewerID
		if text := summaryText(kind.Summary(view.Item, copies, nil), mine); text != "" {
			if mine {
				row.Lines = append(row.Lines, resultLine{"Yours: " + text, lineYours})
			} else {
				others = append(others, resultLine{h.Name + ": " + text, lineOther})
			}
		}
		text := summaryText(kind.Summary(view.Item, nil, wants), false)
		yours, theirs := "You want: "+text, h.Name+" wants: "+text
		if !hasFormats(kind) {
			yours, theirs = "On your wishlist", "On "+h.Name+"'s wishlist"
		}
		switch {
		case text == "":
		case mine:
			wishes = append([]resultLine{{yours, lineWish}}, wishes...)
		case form.HouseholdID == h.ID, form.HouseholdID == 0 && form.Show == catalog.ShowWishlist:
			wishes = append(wishes, resultLine{theirs, lineOther})
		}
	}
	row.Lines = append(row.Lines, others...)
	if len(view.Copies) == 0 {
		row.Lines = append(row.Lines, resultLine{"Not owned", lineOther})
	}
	row.Lines = append(row.Lines, wishes...)
	return row
}

// summaryText joins a summary, with what isn't ripped if ripping is set.
func summaryText(parts []catalog.SummaryPart, ripping bool) string {
	texts := make([]string, len(parts))
	for i, p := range parts {
		texts[i] = p.Text
		if ripping && p.NotRipped != "" {
			texts[i] += ", " + p.NotRipped
		}
	}
	return strings.Join(texts, " · ")
}

// hiddenReason says which of form's filters left view out.
func hiddenReason(view catalog.ItemView, kind catalog.Kind, form searchForm, viewerID int64) string {
	if form.Kind != "" && form.Kind != view.Item.Kind {
		return "Filed under " + kind.Label()
	}

	var selected string
	var owners []string // everyone with a copy but the selected household
	youOwn := false
	for _, h := range form.Households {
		copies, _ := householdHoldings(view, h.ID)
		switch {
		case h.ID == form.HouseholdID:
			selected = h.Name
		case len(copies) == 0:
		case h.ID == viewerID:
			youOwn = true
		default:
			owners = append(owners, h.Name)
		}
	}
	mine := form.HouseholdID == viewerID

	switch form.Show {
	case catalog.ShowWishlist:
		switch {
		case form.HouseholdID == 0:
			return "Not on anyone's wishlist"
		case mine:
			return "Not on your wishlist"
		}
		return "Not on " + selected + "'s wishlist"
	case catalog.ShowUnowned:
		switch {
		case form.HouseholdID == 0:
			return ownsText(youOwn, owners)
		case mine:
			return ownsText(true, nil)
		}
		return ownsText(false, []string{selected})
	}
	// Otherwise the selected household has no copy.
	if !youOwn && len(owners) == 0 {
		return "Nobody owns this"
	}
	if mine {
		return ownsText(false, owners) + "; you don't"
	}
	return ownsText(youOwn, owners) + "; " + selected + " doesn't"
}

// ownsText is "You and Cedar own this".
func ownsText(you bool, names []string) string {
	if you {
		names = append([]string{"You"}, names...)
	}
	verb := " own this"
	if !you && len(names) == 1 {
		verb = " owns this"
	}
	if last := len(names) - 1; last > 0 {
		return strings.Join(names[:last], ", ") + " and " + names[last] + verb
	}
	return strings.Join(names, "") + verb
}

// searchResult is what the results list shows.
type searchResult struct {
	Rows       []resultRow
	New        int         // the first row that Show more added, or 0
	Total      int         // how many there are to list, without search text
	MoreURL    string      // lists more of them; "" when that's all
	Truncated  bool        // more matched the text than Rows holds
	Hidden     []resultRow // text matches the filters left out
	MoreHidden bool        // more were left out than Hidden holds
	Text       string      // the search text, offered as a title to add
	Kind       string
	Filtered   bool
}

func (r searchResult) clearFiltersURL() templ.SafeURL {
	if r.Text == "" {
		return "/"
	}
	return templ.SafeURL("/?" + url.Values{"q": {r.Text}}.Encode())
}

// countText says how many rows are listed, and of how many.
func (r searchResult) countText() string {
	switch {
	case r.Truncated:
		return "First " + itemCount(len(r.Rows))
	case r.MoreURL != "":
		return strconv.Itoa(len(r.Rows)) + " of " + itemCount(r.Total)
	}
	return itemCount(len(r.Rows))
}

// announcement is what to say once the results are in.
func (r searchResult) announcement() string {
	text := r.emptyText()
	if len(r.Rows) > 0 {
		text = r.countText()
	}
	if len(r.Hidden) == 0 {
		return text
	}
	hidden := strconv.Itoa(len(r.Hidden))
	if r.MoreHidden {
		hidden = "More than " + hidden
	}
	return strings.TrimSuffix(text, ".") + ". " + hidden + " hidden by your filters."
}

// emptyText is why there are no rows.
func (r searchResult) emptyText() string {
	switch {
	case r.Filtered:
		return "Nothing matches these filters."
	case r.Text != "":
		return "Nothing matches."
	}
	return "Nothing here."
}

func itemCount(n int) string {
	if n == 1 {
		return "1 item"
	}
	return strconv.Itoa(n) + " items"
}

// pageSize is how many items a list without search text starts with, and
// how many Show more adds.
const pageSize = 50

// textSearchLimit caps text searches to the best matches, which are then
// shown by sort title.
const textSearchLimit = 50

// hiddenLimit caps the matches listed as hidden by the filters.
const hiddenLimit = 10

type searchForm struct {
	Text        string
	Kind        string
	HouseholdID int64
	Show        string
	Limit       int // items to list when there's no text
	Kinds       []catalog.Kind
	Households  []catalog.Household
}

// moreURL lists another page of items.
func (f searchForm) moreURL() string {
	q := url.Values{"limit": {strconv.Itoa(f.Limit + pageSize)}}
	if f.Kind != "" {
		q.Set("kind", f.Kind)
	}
	if f.HouseholdID != 0 {
		q.Set("household", strconv.FormatInt(f.HouseholdID, 10))
	}
	if f.Show != "" {
		q.Set("show", f.Show)
	}
	return "/?" + q.Encode()
}

// showChoice is one option of the search page's Show filter.
type showChoice struct {
	Value string
	Label string
}

// showChoices narrow the list by ownership or wishlist status.
var showChoices = []showChoice{
	{"", "Everything"},
	{catalog.ShowWishlist, "Wishlisted"},
	{catalog.ShowOwned, "Owned"},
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
		Limit:      max(int(parseID(r.URL.Query().Get("limit"))), pageSize),
		Kinds:      s.cfg.Kinds.All(),
		Households: households,
	}
	// An unknown household is no filter, which is what the form shows.
	id := parseID(r.URL.Query().Get("household"))
	if slices.ContainsFunc(households, func(h catalog.Household) bool { return h.ID == id }) {
		form.HouseholdID = id
	}

	res, err := s.search(r, form)
	if err != nil {
		s.fail(w, r, err)
		return
	}

	// The same URL returns a fragment or a page depending on HX-Request.
	w.Header().Set("Vary", "HX-Request")
	if isHTMX(r) && r.Header.Get("HX-History-Restore-Request") != "true" {
		s.render(w, r, http.StatusOK, searchFragment(res))
		return
	}
	var saved *receipt
	if rec, ok := s.receipts.find(r.URL.Query().Get("saved"), viewerFrom(r.Context()).Household.ID); ok && !rec.Undone {
		saved = &rec
	}
	s.render(w, r, http.StatusOK, s.page(r, "Magpie", searchPage(form, res, saved, r.URL.Query().Has("expired"))))
}

func (s *server) search(r *http.Request, form searchForm) (searchResult, error) {
	viewerID := viewerFrom(r.Context()).Household.ID
	res := searchResult{
		Text:     form.Text,
		Kind:     form.Kind,
		Filtered: form.Kind != "" || form.HouseholdID != 0 || form.Show != "",
	}

	q := catalog.SearchQuery{Text: form.Text, Kind: form.Kind, HouseholdID: form.HouseholdID, Show: form.Show}
	limit := 0
	if form.Text != "" {
		limit = textSearchLimit
	}
	views, truncated, err := s.searchViews(r, q, limit)
	if err != nil {
		return searchResult{}, err
	}
	res.Truncated = truncated
	if form.Text == "" {
		res.Total, res.New = len(views), form.Limit-pageSize
		if len(views) > form.Limit {
			views, res.MoreURL = views[:form.Limit], form.moreURL()
		}
	}
	for _, v := range views {
		if kind, ok := s.cfg.Kinds.Get(v.Item.Kind); ok {
			res.Rows = append(res.Rows, newResultRow(v, kind, form, viewerID))
		}
	}
	if form.Text == "" || !res.Filtered {
		return res, nil
	}

	q.Hidden = true
	views, res.MoreHidden, err = s.searchViews(r, q, hiddenLimit)
	if err != nil {
		return searchResult{}, err
	}
	for _, v := range views {
		if kind, ok := s.cfg.Kinds.Get(v.Item.Kind); ok {
			res.Hidden = append(res.Hidden, resultRow{
				Item: v.Item, Meta: metaLine(v.Item, kind), Reason: hiddenReason(v, kind, form, viewerID),
			})
		}
	}
	return res, nil
}

// searchViews runs q for at most limit items, or all of them when it's 0.
// It keeps the best matches, but lists them by sort title after any exact
// titles. truncated is whether there were more.
func (s *server) searchViews(r *http.Request, q catalog.SearchQuery, limit int) (views []catalog.ItemView, truncated bool, err error) {
	if limit > 0 {
		q.Limit = limit + 1
	}
	views, err = s.cfg.Catalog.Search(r.Context(), q)
	if err != nil {
		return nil, false, err
	}
	if limit > 0 && len(views) > limit {
		truncated = true
		views = views[:limit]
	}
	if q.Text != "" {
		slices.SortStableFunc(views, func(a, b catalog.ItemView) int {
			if a.Exact != b.Exact {
				if a.Exact {
					return -1
				}
				return 1
			}
			return natsort.Compare(a.Item.SortTitle, b.Item.SortTitle)
		})
	}
	return views, truncated, nil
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
