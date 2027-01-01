package web

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/a-h/templ"

	"github.com/belak/magpie/internal/catalog"
)

// wishlistData is the wishlist page: the viewer's wishes.
type wishlistData struct {
	Collections []catalog.Collection // the viewer's
	Collection  int64                // 0 for all of them
	Rows        []wishRowData
}

// wishRowData is one wish on the wishlist page.
type wishRowData struct {
	Item    catalog.Item
	Meta    string
	Group   catalog.Group
	Want    catalog.Want
	Formats bool // the kind has formats
}

// lookingFor is the season and format: "Season 3 · Blu-ray". It's "" for a
// kind without formats.
func (d wishRowData) lookingFor() string {
	if !d.Formats {
		return ""
	}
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
	data := wishlistData{Collections: viewerFrom(r.Context()).mine(), Collection: s.collectionFilter(r)}
	err := s.eachItem(r, catalog.SearchQuery{CollectionID: data.Collection, Mine: true, Show: catalog.ShowWishlist},
		func(view catalog.ItemView, kind catalog.Kind) {
			for _, g := range kind.Groups(view.Item, view.Copies, view.Wants) {
				for _, want := range g.Wants {
					data.Rows = append(data.Rows, wishRowData{
						Item: view.Item, Meta: metaLine(view.Item, kind), Group: g, Want: want, Formats: hasFormats(kind),
					})
				}
			}
		})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, s.page(r, "Wishlist", wishlistView(data)))
}
