// Package importer is the one-time guided import: pasted lines of year and
// title are matched against a provider in the background, added when the
// match is certain, and listed for review otherwise.
package importer

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/belak/magpie/internal/catalog"
)

// Line is one pasted line: a year (nil when blank), an artist for music,
// and a title.
type Line struct {
	Year   *int64
	Artist string
	Title  string
}

// Parse reads pasted lines of "year, title", or "year, artist, title"
// when withArtist is set. The year can be left off, and for music so can
// the artist. Fields are tab-separated, as copied from a spreadsheet, and
// extra columns are ignored. Without tabs, a line starting with a year
// and a comma has the year split off, and a music line has its artist
// split off at the next comma; the title keeps any other commas, as in
// "Monsters, Inc.". A first line of column names is skipped. Lines without
// a title are counted in dropped.
func Parse(text string, withArtist bool) (lines []Line, dropped int) {
	first := true
	for raw := range strings.Lines(text) {
		// Only the line ending goes: a leading tab is a blank year.
		raw = strings.TrimRight(raw, "\r\n")
		if strings.TrimSpace(raw) == "" {
			continue
		}
		if first {
			first = false
			if isHeader(raw) {
				continue
			}
		}
		line := parseLine(raw, withArtist)
		if line.Title == "" {
			dropped++
			continue
		}
		lines = append(lines, line)
	}
	return lines, dropped
}

// isHeader reports whether a line is column names, like "Year, Title".
func isHeader(raw string) bool {
	first, _, _ := strings.Cut(strings.ReplaceAll(raw, "\t", ","), ",")
	switch strings.ToLower(strings.TrimSpace(first)) {
	case "year", "title", "artist":
		return true
	}
	return false
}

func parseLine(raw string, withArtist bool) Line {
	var line Line
	var rest []string
	if strings.Contains(raw, "\t") {
		fields := strings.Split(raw, "\t")
		for i := range fields {
			fields[i] = strings.TrimSpace(fields[i])
		}
		// A first column that's a year, or blank, is the year column.
		rest = fields
		if year, ok := parseYear(fields[0]); ok {
			line.Year, rest = year, fields[1:]
		}
	} else {
		text := raw
		if head, tail, ok := strings.Cut(raw, ","); ok {
			if year, ok := parseYear(strings.TrimSpace(head)); ok && year != nil {
				line.Year, text = year, tail
			}
		}
		rest = []string{strings.TrimSpace(text)}
		if withArtist {
			if artist, title, ok := strings.Cut(text, ","); ok {
				rest = []string{strings.TrimSpace(artist), strings.TrimSpace(title)}
			}
		}
	}
	switch {
	case len(rest) == 0:
	case withArtist && len(rest) >= 2:
		line.Artist, line.Title = rest[0], rest[1]
	default:
		line.Title = rest[0]
	}
	return line
}

// HasArtist reports whether a kind's lines carry an artist: music's do.
func HasArtist(kind string) bool {
	return kind == "music"
}

// parseYear reads a year field: blank, or a plausible year.
func parseYear(s string) (*int64, bool) {
	if s == "" {
		return nil, true
	}
	year, err := strconv.ParseInt(s, 10, 64)
	if err != nil || year < 1800 || year > 2200 {
		return nil, false
	}
	return &year, true
}

// normalize reduces a title or artist for comparison: lowercase, "&" as
// "and", no leading article, and only letters and digits, single-spaced.
func normalize(s string) string {
	s = strings.ReplaceAll(s, "&", " and ")
	s = strings.ToLower(catalog.SortTitle(s))
	var b strings.Builder
	space := false
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteRune(r)
			space = false
		} else {
			space = true
		}
	}
	return b.String()
}

// dedupKey identifies a line within a household and kind, so pasting the
// same line twice queues it once.
func dedupKey(l Line) string {
	year := ""
	if l.Year != nil {
		year = strconv.FormatInt(*l.Year, 10)
	}
	return year + "|" + normalize(l.Artist) + "|" + normalize(l.Title)
}
