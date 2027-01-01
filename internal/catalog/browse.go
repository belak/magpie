package catalog

import (
	"context"
	"slices"
	"strings"

	"github.com/belak/magpie/internal/natsort"
	"github.com/belak/magpie/internal/store"
)

const (
	// PageSize is how many items Browse lists, unless Limit says.
	PageSize = 50
	// hiddenLimit caps the matches listed that the filters left out.
	hiddenLimit = 10
)

// SearchQuery filters Search and Browse. Zero values mean no filter.
type SearchQuery struct {
	Text         string
	CollectionID int64  // 0 for any
	Mine         bool   // only collections the user is a member of
	Show         string // "", ShowWishlist, ShowOwned, ShowUnowned, or ShowUpgrade
	Hidden       bool   // match Text among what the other filters leave out; Browse sets it
	Limit        int    // 0 means no limit to Search, and PageSize to Browse
}

// SearchQuery.Show values: what an item must have.
const (
	ShowWishlist = store.ShowWishlist // a wishlist entry
	ShowOwned    = store.ShowOwned    // at least one copy
	ShowUnowned  = store.ShowUnowned  // no copy
	ShowUpgrade  = store.ShowUpgrade  // only copies worth upgrading
)

// Results is one page of a search.
type Results struct {
	Items      []ItemView
	Total      int        // without text: how many there are in all
	More       bool       // more matched than Items holds
	Hidden     []ItemView // text matches the filters left out, at most 10
	MoreHidden bool
}

// Browse is a search for people to read. With text, it keeps the best matches
// and lists them by sort title, after any exact titles.
func (s *Service) Browse(ctx context.Context, q SearchQuery) (Results, error) {
	var res Results
	q.Text, q.Hidden = strings.TrimSpace(q.Text), false
	limit := q.Limit
	if limit <= 0 {
		limit = PageSize
	}

	if q.Text == "" {
		// Everything, to count it.
		q.Limit = 0
		views, err := s.Search(ctx, q)
		if err != nil {
			return Results{}, err
		}
		res.Total, res.More = len(views), len(views) > limit
		res.Items = views[:min(len(views), limit)]
		return res, nil
	}

	var err error
	if res.Items, res.More, err = s.bestMatches(ctx, q, limit); err != nil {
		return Results{}, err
	}
	if q.CollectionID == 0 && !q.Mine && q.Show == "" {
		return res, nil
	}
	q.Hidden = true
	if res.Hidden, res.MoreHidden, err = s.bestMatches(ctx, q, hiddenLimit); err != nil {
		return Results{}, err
	}
	return res, nil
}

// bestMatches finds at most limit text matches, in the order to list them.
// more is whether there were others.
func (s *Service) bestMatches(ctx context.Context, q SearchQuery, limit int) (views []ItemView, more bool, err error) {
	q.Limit = limit + 1
	views, err = s.Search(ctx, q)
	if err != nil {
		return nil, false, err
	}
	if len(views) > limit {
		views, more = views[:limit], true
	}
	slices.SortStableFunc(views, func(a, b ItemView) int {
		if a.Exact != b.Exact {
			if a.Exact {
				return -1
			}
			return 1
		}
		return natsort.Compare(a.Item.SortTitle, b.Item.SortTitle)
	})
	return views, more, nil
}

// Search finds items by text, collection, and what they have. With text,
// exact titles come first, then the best matches.
func (s *Service) Search(ctx context.Context, sq SearchQuery) ([]ItemView, error) {
	if sq.Limit == 0 {
		sq.Limit = -1 // SQLite: no limit
	}
	collections, err := s.Collections(ctx)
	if err != nil {
		return nil, err
	}
	var visible, in []int64
	for _, c := range collections {
		visible = append(visible, c.ID)
		if (sq.CollectionID == 0 || c.ID == sq.CollectionID) && (!sq.Mine || c.Member) {
			in = append(in, c.ID)
		}
	}
	ids, exact, err := store.SearchItemIDs(ctx, s.db, store.SearchFilter{
		Text: sq.Text, Visible: visible, In: in, Show: sq.Show, Hidden: sq.Hidden, Limit: sq.Limit,
		Upgrades: s.upgradableFormats(),
	})
	if err != nil {
		return nil, err
	}
	views, err := s.views(ctx, ids)
	for i := range views {
		views[i].Exact = slices.Contains(ids[:exact], views[i].Item.ID)
	}
	return views, err
}

// upgradableFormats lists each kind's formats worth upgrading.
func (s *Service) upgradableFormats() map[string][]string {
	out := map[string][]string{}
	for _, k := range s.kinds.All() {
		for _, f := range k.Formats() {
			if k.WorthUpgrading(f) {
				out[k.Name()] = append(out[k.Name()], f)
			}
		}
	}
	return out
}
