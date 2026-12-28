package web

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/a-h/templ"

	"github.com/belak/magpie/internal/catalog"
)

// wishlistData is the wishlist page: the viewer's household's wishes.
type wishlistData struct {
	Kinds []catalog.Kind
	Kind  string // "" for every kind
	Rows  []wishRowData
}

// wishRowData is one wish on the wishlist page.
type wishRowData struct {
	Item  catalog.Item
	Meta  string
	Group catalog.Group
	Want  catalog.Want
}

// lookingFor is the season and format: "Season 3 · Blu-ray".
func (d wishRowData) lookingFor() string {
	format := wishlistFormat(d.Want)
	switch {
	case d.Group.Season > 0:
		return "Season " + d.Group.Label + " · " + format
	case d.Group.Label != "":
		return "All seasons · " + format
	}
	return format
}

// gotItURL sets up a copy that fulfills the wish. The setup page picks the
// format when the wish doesn't name one.
func (d wishRowData) gotItURL() templ.SafeURL {
	q := url.Values{"item": {strconv.FormatInt(d.Item.ID, 10)}}
	if d.Want.Format != "" {
		q.Set("format", d.Want.Format)
	}
	if d.Group.Season > 0 {
		q.Set("season", strconv.Itoa(d.Group.Season))
	}
	return setupURL(q)
}

func (s *server) wishlistPage(w http.ResponseWriter, r *http.Request) {
	data := wishlistData{Kinds: s.cfg.Kinds.All()}
	// An unknown kind is no filter.
	if kind, ok := s.cfg.Kinds.Get(r.URL.Query().Get("kind")); ok {
		data.Kind = kind.Name()
	}
	householdID := viewerFrom(r.Context()).Household.ID
	views, err := s.cfg.Catalog.Search(r.Context(), catalog.SearchQuery{
		Kind: data.Kind, HouseholdID: householdID, Show: catalog.ShowWishlist,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	for _, view := range views {
		kind, ok := s.cfg.Kinds.Get(view.Item.Kind)
		if !ok {
			continue
		}
		for _, g := range householdGroups(view, kind, householdID) {
			for _, want := range g.Wants {
				data.Rows = append(data.Rows, wishRowData{
					Item: view.Item, Meta: metaLine(view.Item, kind), Group: g, Want: want,
				})
			}
		}
	}
	s.render(w, r, http.StatusOK, s.page(r, "Wishlist", wishlistView(data)))
}
