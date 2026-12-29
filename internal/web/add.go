package web

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/belak/magpie/internal/catalog"
)

// itemFormData backs the edit item form, and a new title's details on the
// setup page.
type itemFormData struct {
	Action           string // edit page only
	Kind             catalog.Kind
	Kinds            []catalog.Kind
	Form             KindForm
	Household        catalog.Household
	Title            string
	SortTitle        string
	Year             string
	Notes            string
	Details          json.RawMessage
	SubmittedDetails url.Values
	Errors           formErrors
	Deletable        bool                 // edit page only: nobody has a copy or wish
	External         *catalog.ExternalRef // the picked match, carried in hidden fields
	Lookup           catalog.Lookup       // edit page only: nil when the kind has no lookup
	Link             string               // edit page only: the match's page at Lookup's provider
}

// provisional is the item the form describes, before it's saved.
func (d itemFormData) provisional() catalog.Item {
	return catalog.Item{Kind: d.Kind.Name(), Details: d.Details}
}

// addForm starts a new title's details from a kind name, defaulting to the
// first registered kind.
func (s *server) addForm(r *http.Request, name string) (itemFormData, bool) {
	kinds := s.cfg.Kinds.All()
	if name == "" && len(kinds) > 0 {
		name = kinds[0].Name()
	}
	kind, ok := s.cfg.Kinds.Get(name)
	if !ok {
		return itemFormData{}, false
	}
	return itemFormData{
		Kind: kind, Kinds: kinds, Form: s.forms[name],
		Household: viewerFrom(r.Context()).Household,
	}, true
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
// lookup text when switching from another kind's match list.
func searchedTitle(q url.Values) string {
	title := q.Get("title")
	if text := q.Get("lookup"); title == "" && !looksLikeLink(text) {
		title = text
	}
	return strings.TrimSpace(title)
}
