package tv

import (
	"encoding/json"
	"slices"
	"strconv"

	"github.com/belak/magpie/internal/catalog"
)

// Groups makes one group per season: every season the item lists, plus any
// season a copy or wishlist entry mentions, in order. Whole-show wishlist
// entries go in a final "All" group.
func (*Kind) Groups(item catalog.Item, copies []catalog.Copy, wants []catalog.Want) []catalog.Group {
	bySeason := map[int]*catalog.Group{}
	group := func(n int) *catalog.Group {
		if g, ok := bySeason[n]; ok {
			return g
		}
		g := &catalog.Group{Label: strconv.Itoa(n), Season: n}
		bySeason[n] = g
		return g
	}

	for _, n := range decodeDetails(item.Details).Seasons {
		group(n)
	}
	for _, c := range copies {
		g := group(decodeCopy(c.Details).Season)
		g.Copies = append(g.Copies, c)
	}
	var wholeShow []catalog.Want
	for _, w := range wants {
		if n := decodeWant(w.Details).Season; n > 0 {
			g := group(n)
			g.Wants = append(g.Wants, w)
		} else {
			wholeShow = append(wholeShow, w)
		}
	}

	out := make([]catalog.Group, 0, len(bySeason)+1)
	for _, g := range bySeason {
		out = append(out, *g)
	}
	slices.SortFunc(out, func(a, b catalog.Group) int { return a.Season - b.Season })
	if len(wholeShow) > 0 {
		out = append(out, catalog.Group{Label: "All", Wants: wholeShow})
	}
	return out
}

func (*Kind) Ripped(raw json.RawMessage) (bool, bool) {
	return decodeCopy(raw).Ripped, true
}

func (*Kind) SetRipped(raw json.RawMessage, ripped bool) (json.RawMessage, error) {
	d := decodeCopy(raw)
	d.Ripped = ripped
	return json.Marshal(d)
}

func (*Kind) Byline(json.RawMessage) string { return "" }
