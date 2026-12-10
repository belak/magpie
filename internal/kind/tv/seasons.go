package tv

import (
	"fmt"
	"slices"
	"strings"

	"github.com/belak/magpie/internal/catalog"
)

// SeasonRow is one line of the season table.
type SeasonRow struct {
	Number  int
	Owned   bool
	Formats []string // distinct formats of copies covering it, copy order
	Ripped  bool     // any covering copy has it ripped
	Wanted  bool
}

// SeasonRows builds the season table from the item's seasons plus any
// season a copy or want mentions, so an incomplete list hides nothing.
func SeasonRows(item catalog.Item, copies []catalog.Copy, wants []catalog.Want) []SeasonRow {
	rows := map[int]*SeasonRow{}
	row := func(n int) *SeasonRow {
		if r, ok := rows[n]; ok {
			return r
		}
		r := &SeasonRow{Number: n}
		rows[n] = r
		return r
	}

	for _, n := range decodeDetails(item.Details).Seasons {
		row(n)
	}
	for _, c := range copies {
		for _, s := range decodeCopy(c.Details).Seasons {
			r := row(s.Number)
			r.Owned = true
			r.Ripped = r.Ripped || s.Ripped
			if c.Format != "" && !slices.Contains(r.Formats, c.Format) {
				r.Formats = append(r.Formats, c.Format)
			}
		}
	}
	for _, w := range wants {
		for _, n := range decodeWant(w.Details).Seasons {
			row(n).Wanted = true
		}
	}

	out := make([]SeasonRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, *r)
	}
	slices.SortFunc(out, func(a, b SeasonRow) int { return a.Number - b.Number })
	return out
}

// Ranges formats season numbers as "S1-3, S5-6".
func Ranges(seasons []int) string {
	sorted := slices.Clone(seasons)
	slices.Sort(sorted)
	sorted = slices.Compact(sorted)

	var parts []string
	for i := 0; i < len(sorted); {
		j := i
		for j+1 < len(sorted) && sorted[j+1] == sorted[j]+1 {
			j++
		}
		if i == j {
			parts = append(parts, fmt.Sprintf("S%d", sorted[i]))
		} else {
			parts = append(parts, fmt.Sprintf("S%d-%d", sorted[i], sorted[j]))
		}
		i = j + 1
	}
	return strings.Join(parts, ", ")
}
