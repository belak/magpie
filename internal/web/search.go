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

// resultRow is one item in the results: its copies and wishes, or why the
// filters hid it.
type resultRow struct {
	Item   catalog.Item
	Meta   string
	Lines  []resultLine
	Reason string
}

// resultLine is an item's copies or wishes: "Yours: DVD, not ripped".
type resultLine struct {
	Text string
	Kind resultLineKind
}

type resultLineKind int

const (
	lineOther resultLineKind = iota // someone else's, or nobody's
	lineYours                       // the viewer's copies
	lineWish                        // the viewer's wishes
)

// newResultRow describes view's copies and wishes, naming the collection
// when it isn't one of the viewer's.
func newResultRow(view catalog.ItemView, kind catalog.Kind) resultRow {
	row := resultRow{Item: view.Item, Meta: metaLine(view.Item, kind)}
	name, mine := view.Collection.Name, view.Collection.Member
	switch text := summaryText(kind.Summary(view.Item, view.Copies, nil), mine); {
	case text == "":
		row.Lines = append(row.Lines, resultLine{"Not owned", lineOther})
	case mine:
		row.Lines = append(row.Lines, resultLine{"Yours: " + text, lineYours})
	default:
		row.Lines = append(row.Lines, resultLine{name + ": " + text, lineOther})
	}
	wishes := summaryText(kind.Summary(view.Item, nil, view.Wants), false)
	yours, theirs := "You want: "+wishes, name+" wants: "+wishes
	if !hasFormats(kind) {
		yours, theirs = "On your wishlist", "On the wishlist in "+name
	}
	switch {
	case wishes == "":
	case mine:
		row.Lines = append(row.Lines, resultLine{yours, lineWish})
	default:
		row.Lines = append(row.Lines, resultLine{theirs, lineOther})
	}
	return row
}

// hiddenReason says which of form's filters left view out. It's "" when the
// row's lines already say it isn't owned.
func hiddenReason(view catalog.ItemView, form searchForm) string {
	c := view.Collection
	if !form.everyone() && form.Collection != idText(c.ID) && (form.Collection != "" || !c.Member) {
		return "In " + c.Name
	}
	switch form.Show {
	case catalog.ShowWishlist:
		return "Not on the wishlist"
	case catalog.ShowUnowned:
		return "Owned"
	}
	return ""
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

// searchResult is what the results list shows.
type searchResult struct {
	Rows       []resultRow
	New        int                  // the first row that Show more added, or 0
	Total      int                  // how many there are to list, without search text
	MoreURL    string               // lists more of them; "" when that's all
	Truncated  bool                 // more matched the text than Rows holds
	Hidden     []resultRow          // text matches the filters left out
	MoreHidden bool                 // more were left out than Hidden holds
	Text       string               // the search text, offered as a title to add
	AddTo      []catalog.Collection // where the title could go
	Filtered   bool                 // a collection or Show was chosen
}

func (r searchResult) clearFiltersURL() templ.SafeURL {
	if r.Text == "" {
		return "/"
	}
	return templ.SafeURL("/?" + url.Values{"q": {r.Text}}.Encode())
}

// everyoneURL is the same search in every collection.
func (r searchResult) everyoneURL() templ.SafeURL {
	return templ.SafeURL("/?" + url.Values{"collection": {everyones}, "q": {r.Text}}.Encode())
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
	where := " in other collections."
	if r.Filtered {
		where = " hidden by your filters."
	}
	return strings.TrimSuffix(text, ".") + ". " + hidden + where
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

// hiddenLimit caps the matches listed that the filters left out.
const hiddenLimit = 10

// everyones is the collection filter's value for every collection.
const everyones = "all"

type searchForm struct {
	Text        string
	Collection  string // an ID, everyones, or "" when none was chosen
	Show        string
	Limit       int // items to list when there's no text
	Collections []catalog.Collection
	Mine        []catalog.Collection // the viewer's
}

// everyone reports whether the form covers every collection. It does without
// a choice for someone who isn't in any.
func (f searchForm) everyone() bool {
	return f.Collection == everyones || (f.Collection == "" && len(f.Mine) == 0)
}

// others lists the collections that aren't the viewer's.
func (f searchForm) others() []catalog.Collection {
	return slices.DeleteFunc(slices.Clone(f.Collections), func(c catalog.Collection) bool { return c.Member })
}

// parseCollection keeps a collection filter only if it's one of the choices.
func (f searchForm) parseCollection(v string) string {
	if v == everyones && len(f.Mine) > 0 {
		return v
	}
	id := parseID(v)
	if slices.ContainsFunc(f.Collections, func(c catalog.Collection) bool { return c.ID == id }) {
		return idText(id)
	}
	return ""
}

// addTo lists where the search text can be added as a title: the chosen
// collection if it's the viewer's, or else any of theirs.
func (f searchForm) addTo() []catalog.Collection {
	for _, c := range f.Mine {
		if idText(c.ID) == f.Collection {
			return []catalog.Collection{c}
		}
	}
	return f.Mine
}

// moreURL lists another page of items.
func (f searchForm) moreURL() string {
	q := url.Values{"limit": {strconv.Itoa(f.Limit + pageSize)}}
	if f.Collection != "" {
		q.Set("collection", f.Collection)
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
	v := viewerFrom(r.Context())
	form := searchForm{
		Text:        strings.TrimSpace(r.URL.Query().Get("q")),
		Show:        parseShow(r.URL.Query().Get("show")),
		Limit:       max(int(parseID(r.URL.Query().Get("limit"))), pageSize),
		Collections: v.Collections,
		Mine:        v.mine(),
	}
	form.Collection = form.parseCollection(r.URL.Query().Get("collection"))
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
	if rec, ok := s.receipts.find(r.URL.Query().Get("saved"), viewerFrom(r.Context()).User.ID); ok && !rec.Undone {
		saved = &rec
	}
	s.render(w, r, http.StatusOK, s.page(r, "Magpie", searchPage(form, res, saved, r.URL.Query().Has("expired"))))
}

func (s *server) search(r *http.Request, form searchForm) (searchResult, error) {
	res := searchResult{
		Text:     form.Text,
		AddTo:    form.addTo(),
		Filtered: form.Collection != "" || form.Show != "",
	}

	q := catalog.SearchQuery{
		Text: form.Text, CollectionID: parseID(form.Collection), Mine: form.Collection == "" && !form.everyone(), Show: form.Show,
	}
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
			res.Rows = append(res.Rows, newResultRow(v, kind))
		}
	}
	if form.Text == "" || (form.everyone() && form.Show == "") {
		return res, nil
	}

	q.Hidden = true
	hidden, more, err := s.searchViews(r, q, hiddenLimit)
	if err != nil {
		return searchResult{}, err
	}
	res.MoreHidden = more
	for _, v := range hidden {
		if kind, ok := s.cfg.Kinds.Get(v.Item.Kind); ok {
			row := newResultRow(v, kind)
			row.Reason = hiddenReason(v, form)
			res.Hidden = append(res.Hidden, row)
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
	views, err = s.catalog(r).Search(r.Context(), q)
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
