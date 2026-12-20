package importer

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/belak/magpie/internal/catalog"
)

// yearSlop is how far a match's year may be from the line's and still be
// added without asking. Off-by-one years are the common mistake.
const yearSlop = 1

// unprefixed is a title without a grouping prefix like "007: ", the part
// after its first colon, or "" when it has none.
func unprefixed(title string) string {
	_, rest, ok := strings.Cut(title, ":")
	if !ok {
		return ""
	}
	return strings.TrimSpace(rest)
}

// sameTitle reports whether m is the line's title (and artist): the whole
// title, or one ending with the line's title after its prefix. A prefix
// like "Harry Potter 1: " stands for words the provider spells its own
// way: "Harry Potter and the Sorcerer's Stone", "Star Trek II: The Wrath
// of Khan".
func sameTitle(line Line, m catalog.Match) bool {
	if line.Artist != "" && normalize(m.Values.Get("artist")) != normalize(line.Artist) {
		return false
	}
	title := normalize(m.Values.Get("title"))
	if title == normalize(line.Title) {
		return true
	}
	rest := normalize(unprefixed(line.Title))
	return rest != "" && (title == rest || strings.HasSuffix(title, " "+rest))
}

// hasSameTitle reports whether any match has the line's title.
func hasSameTitle(line Line, matches []catalog.Match) bool {
	return slices.ContainsFunc(matches, func(m catalog.Match) bool { return sameTitle(line, m) })
}

// decide picks the match to propose for line, or says why there's none. A
// match is certain when it's the only result with the same title (and
// artist) within yearSlop of the line's year. Without a year there's
// nothing to rule out a different film that happens to end the same way,
// so it must be the only result with exactly the line's title, and have a
// year of its own to show when confirming.
func decide(line Line, matches []catalog.Match, providerLabel string) (*catalog.Match, string) {
	if len(matches) == 0 {
		return nil, "No results on " + providerLabel + "."
	}
	var sameTitled []catalog.Match
	for _, m := range matches {
		if sameTitle(line, m) {
			sameTitled = append(sameTitled, m)
		}
	}
	if len(sameTitled) == 0 {
		return nil, "No result on " + providerLabel + " has this title."
	}
	if line.Year == nil {
		var exact []catalog.Match
		for _, m := range sameTitled {
			if normalize(m.Values.Get("title")) == normalize(line.Title) {
				exact = append(exact, m)
			}
		}
		switch {
		case len(exact) > 1:
			return nil, fmt.Sprintf("%d results on %s have this title. Add by hand to pick one.", len(exact), providerLabel)
		case len(exact) == 0:
			return nil, "No result on " + providerLabel + " has exactly this title, and there's no year to check a close one."
		case exact[0].Values.Get("year") == "":
			return nil, "The only result on " + providerLabel + " with this title has no year. Add by hand to check it."
		}
		return &exact[0], ""
	}

	var near []catalog.Match
	for _, m := range sameTitled {
		if d, ok := yearDistance(m, *line.Year); ok && d <= yearSlop {
			near = append(near, m)
		}
	}
	switch len(near) {
	case 1:
		return &near[0], ""
	case 0:
		nearest := SortByYear(sameTitled, line.Year)[0]
		has := nearest.Values.Get("year")
		if has == "" {
			has = "no year"
		}
		return nil, fmt.Sprintf("Sheet says %d, %s has %s.", *line.Year, providerLabel, has)
	}
	return nil, fmt.Sprintf("%d results on %s have this title and year.", len(near), providerLabel)
}

// yearNote points out a proposed match whose year differs from the
// line's, so it's checked when confirming: "Sheet says 2004, TMDB has
// 2005."
func yearNote(line Line, m catalog.Match, providerLabel string) string {
	if line.Year == nil {
		return ""
	}
	if d, ok := yearDistance(m, *line.Year); !ok || d == 0 {
		return ""
	}
	return fmt.Sprintf("Sheet says %d, %s has %s.", *line.Year, providerLabel, m.Values.Get("year"))
}

// yearDistance is how far a match's year is from year; ok is false when
// the match has no year.
func yearDistance(m catalog.Match, year int64) (int64, bool) {
	y, err := strconv.ParseInt(m.Values.Get("year"), 10, 64)
	if err != nil {
		return 0, false
	}
	if y > year {
		return y - year, true
	}
	return year - y, true
}

// SortByYear orders matches by how close their year is to year, closest
// first, keeping the provider's order otherwise. Matches without a year
// go last. With no year, matches keep their order.
func SortByYear(matches []catalog.Match, year *int64) []catalog.Match {
	out := slices.Clone(matches)
	if year == nil {
		return out
	}
	key := func(m catalog.Match) int64 {
		if d, ok := yearDistance(m, *year); ok {
			return d
		}
		return 1 << 32
	}
	slices.SortStableFunc(out, func(a, b catalog.Match) int {
		return cmp.Compare(key(a), key(b))
	})
	return out
}
