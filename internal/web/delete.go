package web

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/belak/magpie/internal/catalog"
)

// deleteData is what a delete page shows: what goes, and how to confirm.
type deleteData struct {
	Question string
	Panel    string // the panel's name, if not "This deletes"
	Lines    []string
	Action   string
	Button   string
	Cancel   string
}

// copyText describes one copy: "Season 4, DVD".
func (d itemPageData) copyText(c catalog.Copy) string {
	text := d.copyLabel(c)
	if g := d.groupOf(c); g.Season > 0 {
		text = "Season " + strconv.Itoa(g.Season) + ", " + text
	}
	return text
}

// wishText describes one wishlist entry: "Season 7, Blu-ray".
func (d itemPageData) wishText(w catalog.Want) string {
	text := d.wishLabel(w)
	switch g := d.groupOfWant(w); {
	case g.Season > 0:
		return "Season " + strconv.Itoa(g.Season) + ", " + text
	case g.Label != "":
		return "All seasons, " + text
	}
	return text
}

// deleteItem deletes a title without copies or wishes.
func (s *server) deleteItem(w http.ResponseWriter, r *http.Request) {
	d, ok := s.loadEditableItem(w, r)
	if !ok {
		return
	}
	item := d.View.Item
	var err error
	switch confirmed := r.PostFormValue("confirm") == "yes"; {
	case d.inUse():
		err = catalog.ErrInUse
	case confirmed:
		err = s.catalog(r).DeleteUnusedItem(r.Context(), item.ID)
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
		http.Error(w, "This title has a copy or a wish, so it can't be deleted.", http.StatusConflict)
	case err != nil:
		s.fail(w, r, err)
	default:
		http.Redirect(w, r, "/", http.StatusSeeOther)
	}
}
