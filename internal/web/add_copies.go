package web

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/belak/magpie/internal/catalog"
)

// newCopy is one copy on the add page, not yet saved. Its fields are
// named copy.<Index>.<field>.
type newCopy struct {
	Index  int
	Season string // for seasonal kinds, from the gap row it was added from
	Format string
	Ripped bool
	Error  string
}

func (c newCopy) name(field string) string {
	return "copy." + strconv.Itoa(c.Index) + "." + field
}

// ariaLabel names a copy's input for screen readers: "Season 2 Format".
func (c newCopy) ariaLabel(field string) string {
	if c.Season != "" {
		return "Season " + c.Season + " " + field
	}
	return field
}

func draftRemoveLabel(c newCopy) string {
	if c.Season != "" {
		return "Remove copy for season " + c.Season
	}
	return "Remove copy " + strconv.Itoa(c.Index+1)
}

// newCopyGroup is one slot of the add page's copies table, like the item
// page's: a season with its copies, or the whole item.
type newCopyGroup struct {
	Label  string // season number; "" when not seasonal
	Season int
	Copies []newCopy
}

// copyDefaults are the format and ripped flag a new copy starts with when
// there's no earlier copy to copy them from: the last add's, when adding
// another.
type copyDefaults struct {
	Format string
	Ripped bool
}

// readCopies reads the add page's copies from form, in the order they
// were added.
func readCopies(form url.Values) []newCopy {
	var copies []newCopy
	for key := range form {
		rest, ok := strings.CutPrefix(key, "copy.")
		if !ok {
			continue
		}
		index, field, ok := strings.Cut(rest, ".")
		n, err := strconv.Atoi(index)
		if !ok || field != "shown" || err != nil || n < 0 {
			continue
		}
		c := newCopy{Index: n}
		c.Season = strings.TrimSpace(form.Get(c.name("season")))
		c.Format = form.Get(c.name("format"))
		c.Ripped = form.Get(c.name("ripped")) != ""
		copies = append(copies, c)
	}
	slices.SortFunc(copies, func(a, b newCopy) int { return a.Index - b.Index })
	return copies
}

// addCopy appends a copy for season ("" for none), starting like the last
// copy, or like defaults when there are none.
func addCopy(copies []newCopy, season string, defaults copyDefaults) []newCopy {
	next := newCopy{Season: season, Format: defaults.Format, Ripped: defaults.Ripped}
	if n := len(copies); n > 0 {
		last := copies[n-1]
		next.Index, next.Format, next.Ripped = last.Index+1, last.Format, last.Ripped
	}
	return append(copies, next)
}

// removeCopy drops the copy with index.
func removeCopy(copies []newCopy, index int) []newCopy {
	return slices.DeleteFunc(copies, func(c newCopy) bool { return c.Index == index })
}

// groupCopies lays copies out like the item page: a group per season the
// item has or a copy names, in order, else one group for everything.
func groupCopies(kind catalog.Kind, item catalog.Item, copies []newCopy) []newCopyGroup {
	if !kind.Seasonal() {
		return []newCopyGroup{{Copies: copies}}
	}
	bySeason := map[int]*newCopyGroup{}
	group := func(n int, label string) *newCopyGroup {
		if g, ok := bySeason[n]; ok {
			return g
		}
		g := &newCopyGroup{Label: label, Season: n}
		bySeason[n] = g
		return g
	}
	for _, g := range kind.Groups(item, nil, nil) {
		group(g.Season, g.Label)
	}
	for _, c := range copies {
		// A copy whose season isn't a number can only come from a hand-made
		// request; it sorts first and fails to save.
		n, err := strconv.Atoi(c.Season)
		if err != nil {
			n = -1
		}
		g := group(n, c.Season)
		g.Copies = append(g.Copies, c)
	}
	groups := make([]newCopyGroup, 0, len(bySeason))
	for _, g := range bySeason {
		groups = append(groups, *g)
	}
	slices.SortFunc(groups, func(a, b newCopyGroup) int { return a.Season - b.Season })
	return groups
}

// parseCopies turns the add page's copies into inputs for household,
// running each through the kind's own copy parser. Errors are set on the
// copies.
func parseCopies(form KindForm, item catalog.Item, householdID int64, copies []newCopy) ([]catalog.CopyInput, bool) {
	var inputs []catalog.CopyInput
	ok := true
	for i := range copies {
		c := &copies[i]
		values := url.Values{}
		values.Set("season", c.Season)
		if c.Ripped {
			values.Set("ripped", "on")
		}
		details, err := form.ParseCopy(item, values)
		if err != nil {
			c.Error, ok = err.Error(), false
			continue
		}
		inputs = append(inputs, catalog.CopyInput{
			HouseholdID: householdID, Format: c.Format, Details: details,
		})
	}
	return inputs, ok
}

// lastDefaults is what "add another" carries to the next add: the last
// copy's format and ripped flag.
func lastDefaults(copies []newCopy) copyDefaults {
	if len(copies) == 0 {
		return copyDefaults{}
	}
	last := copies[len(copies)-1]
	return copyDefaults{Format: last.Format, Ripped: last.Ripped}
}

// newCopiesPanel re-renders the add page's copies table: after the item's
// details change, such as a TV show's number of seasons, or to add or
// remove a copy.
func (s *server) newCopiesPanel(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	data, ok := s.addForm(r, q.Get("kind"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	// A bad season count lays out no seasons.
	data.Details, _ = data.Form.ParseDetails(q)
	data.CopyDefaults = copyDefaults{Format: q.Get("default_format"), Ripped: q.Get("default_ripped") != ""}
	data.Copies = readCopies(q)
	if q.Has("add") {
		data.Copies = addCopy(data.Copies, q.Get("add"), data.CopyDefaults)
	}
	if q.Has("remove") {
		data.Copies = removeCopy(data.Copies, int(parseID(q.Get("remove"))))
	}
	s.render(w, r, http.StatusOK, copiesTable(data))
}
