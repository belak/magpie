package web

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/belak/magpie/internal/catalog"
)

// deleteData is what a delete page shows: what goes, and how to confirm.
type deleteData struct {
	Question string
	Lines    []string
	Action   string
	Button   string
	Cancel   string
}

// ownerText is a household in parentheses: "yours", or its name.
func (d itemPageData) ownerText(id int64) string {
	if id == d.ViewerID {
		return "yours"
	}
	return d.householdName(id)
}

// copyText describes one copy: "Season 4, DVD (yours)".
func (d itemPageData) copyText(c catalog.Copy) string {
	text := formatText(c)
	if g := d.groupOf(c); g.Season > 0 {
		text = "Season " + strconv.Itoa(g.Season) + ", " + text
	}
	return text + " (" + d.ownerText(c.HouseholdID) + ")"
}

// wishText describes one wishlist entry: "Season 7, Blu-ray (yours)".
func (d itemPageData) wishText(w catalog.Want) string {
	text := lookingFor(w) + " (" + d.ownerText(w.HouseholdID) + ")"
	switch g := d.groupOfWant(w); {
	case g.Season > 0:
		return "Season " + strconv.Itoa(g.Season) + ", " + text
	case g.Label != "":
		return "All seasons, " + text
	}
	return text
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func itemDeleteData(d itemPageData) deleteData {
	item := d.View.Item
	lines := []string{item.Title + " (" + strings.TrimPrefix(metaParens(d), ", ") + ")"}
	if n := len(d.View.Copies); n > 0 {
		texts := make([]string, n)
		for i, c := range d.View.Copies {
			texts[i] = d.copyText(c)
		}
		lines = append(lines, plural(n, "copy", "copies")+": "+strings.Join(texts, ", "))
	}
	if n := len(d.View.Wants); n > 0 {
		texts := make([]string, n)
		for i, w := range d.View.Wants {
			texts[i] = d.wishText(w)
		}
		lines = append(lines, plural(n, "wishlist entry", "wishlist entries")+": "+strings.Join(texts, ", "))
	}
	return deleteData{
		Question: "Delete " + item.Title + "?",
		Lines:    lines,
		Action:   itemPath(item.ID, "/delete"),
		Button:   "Delete " + item.Title,
		Cancel:   itemPath(item.ID, ""),
	}
}

// metaParens is the kind and year for the item line: "Movie, 1985".
func metaParens(d itemPageData) string {
	text := d.Kind.Label()
	if y := yearText(d.View.Item); y != "" {
		text += ", " + y
	}
	return text
}
