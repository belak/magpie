package web

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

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
	if id == d.Household.ID {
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

// deleteItem deletes a title that no household has a copy of or a wish for.
func (s *server) deleteItem(w http.ResponseWriter, r *http.Request) {
	d, ok := s.loadItem(w, r)
	if !ok {
		return
	}
	item := d.View.Item
	var err error
	switch confirmed := r.PostFormValue("confirm") == "yes"; {
	case d.inUse():
		err = catalog.ErrInUse
	case confirmed:
		err = s.cfg.Catalog.DeleteUnusedItem(r.Context(), item.ID)
	default:
		s.render(w, r, http.StatusOK, s.page(r, "Delete "+item.Title, deletePage(deleteData{
			Question: "Delete " + item.Title + "?",
			Lines:    []string{item.Title + " (" + metaLine(item, d.Kind) + ")"},
			Action:   itemPath(item.ID, "/delete"),
			Button:   "Delete " + item.Title,
			Cancel:   itemPath(item.ID, ""),
		})))
		return
	}
	switch {
	case errors.Is(err, catalog.ErrInUse):
		http.Error(w, "Someone has a copy of this title or wants one, so it can't be deleted.", http.StatusConflict)
	case err != nil:
		s.fail(w, r, err)
	default:
		http.Redirect(w, r, "/", http.StatusSeeOther)
	}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
