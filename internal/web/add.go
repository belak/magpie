package web

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/a-h/templ"

	"github.com/belak/magpie/internal/catalog"
)

// itemFormData backs the edit item form, and a new title's details on the
// setup page.
type itemFormData struct {
	Action           string // edit page only
	Kind             catalog.Kind
	Collection       catalog.Collection
	Collections      []catalog.Collection // the viewer's, to switch between
	Form             KindForm
	Title            string
	SortTitle        string
	Year             string
	Notes            string
	Details          json.RawMessage
	SubmittedDetails url.Values
	Errors           formErrors
	Deletable        bool                 // edit page only: it has no copies or wishes
	External         *catalog.ExternalRef // the picked match, carried in hidden fields
	Lookup           catalog.Lookup       // edit page only: nil when the kind has no lookup
	Link             string               // edit page only: the match's page at Lookup's provider
}

// provisional is the item the form describes, before it's saved.
func (d itemFormData) provisional() catalog.Item {
	return catalog.Item{Kind: d.Kind.Name(), Details: d.Details}
}

// addForm starts a new title in a collection. ok is false unless the viewer
// is a member of it.
func (s *server) addForm(r *http.Request, collectionID int64) (itemFormData, bool) {
	v := viewerFrom(r.Context())
	collection, ok := v.member(collectionID)
	if !ok {
		return itemFormData{}, false
	}
	kind, ok := s.cfg.Kinds.Get(collection.Kind)
	if !ok {
		return itemFormData{}, false
	}
	return itemFormData{
		Kind: kind, Form: s.forms[kind.Name()], Collection: collection, Collections: v.mine(),
	}, true
}

// chooseCollection starts a new title in the collection the query names, or
// the viewer's only one. Otherwise it responds, asking which when there's
// none named, and ok is false.
func (s *server) chooseCollection(w http.ResponseWriter, r *http.Request) (form itemFormData, ok bool) {
	q, mine := r.URL.Query(), viewerFrom(r.Context()).mine()
	id := parseID(q.Get("collection"))
	if q.Get("collection") == "" {
		if len(mine) != 1 {
			s.askCollection(w, r, mine, searchedTitle(q))
			return itemFormData{}, false
		}
		id = mine[0].ID
	}
	if form, ok = s.addForm(r, id); !ok {
		http.NotFound(w, r)
	}
	return form, ok
}

func (s *server) askCollection(w http.ResponseWriter, r *http.Request, mine []catalog.Collection, title string) {
	w.Header().Set("Vary", "HX-Request, HX-History-Restore-Request")
	if isFragment(r) {
		// The choices need the whole page.
		w.Header().Set("HX-Redirect", string(newItemURL(0, title)))
		return
	}
	s.render(w, r, http.StatusOK, s.page(r, "Add an item", askCollectionPage(mine, title)))
}

// newItemURL links to the add page. Without a collection, it asks for one.
func newItemURL(collectionID int64, title string) templ.SafeURL {
	q := url.Values{}
	if collectionID != 0 {
		q.Set("collection", idText(collectionID))
	}
	if title != "" {
		q.Set("title", title)
	}
	if len(q) == 0 {
		return "/items/new"
	}
	return templ.SafeURL("/items/new?" + q.Encode())
}

// prefill fills in a new title's details from a picked match.
func (d *itemFormData) prefill(m catalog.Match) {
	d.Title = m.Values.Get("title")
	d.Year = m.Values.Get("year")
	d.SortTitle = m.Values.Get("sort_title")
	if details, err := d.Form.ParseDetails(m.Values); err == nil {
		d.Details = details
	}
	d.External = &catalog.ExternalRef{Provider: m.Provider, ID: m.ID}
}

// searchedTitle is the title an add page starts with: the one given, or the
// lookup text when switching from another collection's match list.
func searchedTitle(q url.Values) string {
	title := q.Get("title")
	if text := q.Get("lookup"); title == "" && !looksLikeLink(text) {
		title = text
	}
	return strings.TrimSpace(title)
}
