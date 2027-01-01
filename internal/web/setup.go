package web

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/belak/magpie/internal/catalog"
)

// Values of the setup page's buttons.
const (
	saveCopy    = "copy"
	saveWish    = "wish"
	showSeasons = "seasons" // saves no copy or wish
)

// setupData is the setup page: a title, the format and note for a copy or
// wish of it, and what the title is when it's new.
type setupData struct {
	itemFormData                // the new title's details; only Kind and Form for an existing item
	Existing     *resultRow     // the item to add to, instead of a new one
	Match        *catalog.Match // what to link to, when it came from a lookup
	MatchLookup  catalog.Lookup
	Format       string
	Source       catalog.FormatSource
	Note         string
	Nonce        string // tells one visit to the page from the next
	Message      string
	Seasons      []seasonTile // a show's seasons, if it lists them
	Unlisted     []int        // chosen seasons that Seasons doesn't have
	Saved        *receipt     // the save this page confirms, for a show
	// Namesake is an item that a title entered by hand may be, and Pressed
	// the button that found it.
	Namesake *catalog.Item
	Pressed  string
}

// byHand reports whether the title is being typed in.
func (d setupData) byHand() bool { return d.Existing == nil && d.External == nil }

// asksSeasons reports whether the page needs a show's season count before
// anything can be saved.
func (d setupData) asksSeasons() bool { return d.Kind.Seasonal() && d.Seasons == nil }

// entering reports whether typing in the title is still the main thing to do.
func (d setupData) entering() bool { return d.byHand() && d.Seasons == nil }

// detailsOpen reports whether Notes and details starts open.
func (d setupData) detailsOpen() bool {
	return d.entering() || (d.Existing == nil && d.asksSeasons()) || len(d.Errors) > 0
}

// formats are the choices, ending with none in particular.
func (d setupData) formats() []string {
	return append(slices.Clone(d.Kind.Formats()), "")
}

// namesakeURL sets up the namesake instead, keeping what's been chosen.
func (d setupData) namesakeURL() string {
	return string(d.keepURL(d.Namesake.ID, d.selected()))
}

// keepURL sets up an existing item, keeping the format, note, and seasons.
func (d setupData) keepURL(itemID int64, seasons []int) templ.SafeURL {
	q := url.Values{"item": {strconv.FormatInt(itemID, 10)}, "format": {d.Format}, "note": {d.Note}}
	for _, n := range seasons {
		q.Add("season", strconv.Itoa(n))
	}
	return setupURL(q)
}

func (s *server) setupPage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if id := q.Get("undone"); id != "" {
		rec, ok := s.catalog(r).Receipt(id)
		if !ok {
			http.Redirect(w, r, "/items/new", http.StatusSeeOther)
			return
		}
		in := rec.Input
		// Undo leaves the item if anything else was added to it.
		switch _, err := s.catalog(r).GetItem(r.Context(), rec.Saved.Item.ID); {
		case err == nil:
			in.ItemID = rec.Saved.Item.ID
		case !errors.Is(err, catalog.ErrNotFound):
			s.fail(w, r, err)
			return
		}
		data, ok := s.fillSetup(w, r, in)
		if ok {
			data.Message = "Undone."
			s.renderSetup(w, r, http.StatusOK, data)
		}
		return
	}

	if id := q.Get("item"); id != "" {
		s.setupExisting(w, r, parseID(id))
		return
	}
	form, ok := s.chooseCollection(w, r)
	if !ok {
		return
	}
	data := setupData{itemFormData: form}
	data.Title = strings.TrimSpace(q.Get("title"))
	if pick := q.Get("pick"); pick != "" {
		lookup, _ := s.cfg.Catalog.Lookup(form.Kind.Name())
		found, err := s.catalog(r).FetchMatch(r.Context(), form.Collection.ID, pick)
		switch {
		case err == nil && found.Item != nil:
			s.setupExisting(w, r, found.Item.Item.ID)
			return
		case err == nil:
			data.prefill(found.Match)
			data.Match, data.MatchLookup = &found.Match, lookup
		case !errors.Is(err, catalog.ErrNoLookup):
			if data.Message, ok = s.lookupMessage(lookup, form.Kind, err, enterByHand); !ok {
				s.fail(w, r, err)
				return
			}
		}
	}
	data.listSeasons()
	s.startSetup(w, r, data, 0)
}

// setupExisting is the setup page for an item already in the catalog.
func (s *server) setupExisting(w http.ResponseWriter, r *http.Request, id int64) {
	data, ok := s.existingSetup(w, r, id)
	if !ok {
		return
	}
	if rec := s.savedReceipt(r); rec != nil && rec.Saved.Item.ID == id {
		data.Saved = rec
	}
	s.startSetup(w, r, data, id)
}

// existingSetup loads the item a setup page adds to, or responds with an
// error.
func (s *server) existingSetup(w http.ResponseWriter, r *http.Request, id int64) (setupData, bool) {
	view, err := s.catalog(r).GetItem(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return setupData{}, false
	}
	form, ok := s.addForm(r, view.Collection.ID)
	if !ok {
		http.NotFound(w, r)
		return setupData{}, false
	}
	row := newResultRow(view, form.Kind)
	form.Title, form.Details = view.Item.Title, view.Item.Details
	data := setupData{itemFormData: form, Existing: &row}
	if form.Kind.Seasonal() {
		data.Seasons = seasonTiles(view, form.Kind)
	}
	return data, true
}

// startSetup shows a fresh page, with the format, note, and seasons from the
// query if it has them.
func (s *server) startSetup(w http.ResponseWriter, r *http.Request, data setupData, itemID int64) {
	q := r.URL.Query()
	data.Note = q.Get("note")
	data.choose(readSeasons(q))
	if q.Has("format") {
		data.Format = q.Get("format")
	} else {
		var err error
		data.Format, data.Source, err = s.catalog(r).StartFormat(r.Context(), data.Collection.ID, itemID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
	}
	s.renderSetup(w, r, http.StatusOK, data)
}

func (s *server) renderSetup(w http.ResponseWriter, r *http.Request, status int, data setupData) {
	data.Nonce = rand.Text()
	title := data.Title
	if data.entering() {
		title = "Add an item"
	}
	s.render(w, r, status, s.page(r, title, setupPageView(data)))
}

// fillSetup is the setup page with in's choices made, or responds with an
// error. If someone has added in's match by now, the page is for that item.
func (s *server) fillSetup(w http.ResponseWriter, r *http.Request, in catalog.AddInput) (data setupData, ok bool) {
	itemID := in.ItemID
	if ref := in.Item.External; itemID == 0 && ref != nil {
		item, err := s.catalog(r).ItemByExternalID(r.Context(), in.Item.CollectionID, ref.Provider, ref.ID)
		if err != nil && !errors.Is(err, catalog.ErrNotFound) {
			s.fail(w, r, err)
			return setupData{}, false
		}
		itemID = item.ID
	}
	if itemID != 0 {
		if data, ok = s.existingSetup(w, r, itemID); !ok {
			return setupData{}, false
		}
	} else {
		if data.itemFormData, ok = s.addForm(r, in.Item.CollectionID); !ok {
			http.NotFound(w, r)
			return setupData{}, false
		}
		data.Title, data.SortTitle, data.Details = in.Item.Title, in.Item.SortTitle, in.Item.Details
		if in.Item.Year != nil {
			data.Year = strconv.FormatInt(*in.Item.Year, 10)
		}
		if ref := in.Item.External; ref != nil {
			data.External = ref
			data.Match = &catalog.Match{Provider: ref.Provider, ID: ref.ID}
			data.MatchLookup, _ = s.cfg.Catalog.Lookup(data.Kind.Name())
		}
		data.listSeasons()
	}
	data.Format, data.Note = in.Format, in.Note
	data.choose(in.Seasons)
	return data, true
}

// readSetup reads a submitted setup form, into the page showing it and what
// to add. Fields that can't be read are in the page's Errors. Any other
// problem gets a response, and ok is false.
func (s *server) readSetup(w http.ResponseWriter, r *http.Request, form url.Values) (data setupData, in catalog.AddInput, ok bool) {
	in = catalog.AddInput{
		ItemID: parseID(form.Get("item")), Format: form.Get("format"), Note: form.Get("note"),
		Seasons: readSeasons(form), SeparateFrom: parseID(form.Get("separate")),
	}
	var entered itemFormData
	errs := formErrors{}
	switch {
	case form.Get("item") != "":
		if in.ItemID == 0 {
			http.NotFound(w, r)
			return setupData{}, catalog.AddInput{}, false
		}
	case form.Get("collection") == "":
		http.Error(w, "Choose a collection to add to.", http.StatusBadRequest)
		return setupData{}, catalog.AddInput{}, false
	default:
		if entered, ok = s.addForm(r, parseID(form.Get("collection"))); !ok {
			http.NotFound(w, r)
			return setupData{}, catalog.AddInput{}, false
		}
		in.Item, errs = readItemForm(form, &entered)
		provider, id := form.Get("provider"), form.Get("external_id")
		if l, ok := s.cfg.Catalog.Lookup(entered.Kind.Name()); ok && provider == l.Provider() && id != "" && l.IsRef(provider+":"+id) {
			in.Item.External = &catalog.ExternalRef{Provider: provider, ID: id}
		}
	}
	if data, ok = s.fillSetup(w, r, in); !ok {
		return setupData{}, catalog.AddInput{}, false
	}
	data.SubmittedDetails, data.Pressed, data.Errors = form, form.Get("save"), formErrors{}
	if data.Existing == nil {
		data.Year, data.Errors = entered.Year, errs // As typed, even if it's not a year.
	}
	return data, in, true
}

// saveSetup adds a copy or a wish, whichever button was pressed.
func (s *server) saveSetup(w http.ResponseWriter, r *http.Request) {
	data, in, ok := s.readSetup(w, r, r.PostForm)
	if !ok {
		return
	}
	switch data.Pressed {
	case showSeasons:
		s.showSeasons(w, r, data)
		return
	case saveCopy:
		in.As = catalog.AddCopy
	case saveWish:
		in.As = catalog.AddWish
	default:
		http.Error(w, "Choose whether you own it or want it.", http.StatusBadRequest)
		return
	}
	if len(data.Errors) > 0 {
		// Show what's wrong with the seasons at the same time.
		data.Errors.add(catalog.CheckSeasons(data.Kind, catalog.ItemView{Item: data.provisional()}, in.Seasons))
		s.renderSetup(w, r, http.StatusUnprocessableEntity, data)
		return
	}

	in.Key = receiptID(viewerFrom(r.Context()).User.ID, r.PostForm)
	rec, err := s.catalog(r).Add(r.Context(), in)
	if dup, ok := errors.AsType[*catalog.DuplicateError](err); ok {
		data.Namesake = &dup.Item
		s.renderSetup(w, r, http.StatusUnprocessableEntity, data)
		return
	}
	if err != nil {
		if data.Errors, ok = formErrorsFor(err); !ok {
			s.fail(w, r, err)
			return
		}
		s.renderSetup(w, r, http.StatusUnprocessableEntity, data)
		return
	}
	http.Redirect(w, r, s.savedURL(rec), http.StatusSeeOther)
}

// receipt is an add to confirm.
type receipt struct {
	catalog.Receipt
	HasFormats bool // the kind has formats to choose from
}

func (r receipt) copied() bool { return r.Input.As == catalog.AddCopy }

// savedReceipt is the add that the query says to confirm, or nil.
func (s *server) savedReceipt(r *http.Request) *receipt {
	rec, ok := s.catalog(r).Receipt(r.URL.Query().Get("saved"))
	if !ok || rec.Undone {
		return nil
	}
	kind, ok := s.cfg.Kinds.Get(rec.Saved.Item.Kind)
	return &receipt{Receipt: rec, HasFormats: ok && hasFormats(kind)}
}

// savedURL is the page confirming an add. Shows stay on the setup page, for
// their other seasons.
func (s *server) savedURL(rec catalog.Receipt) string {
	if kind, ok := s.cfg.Kinds.Get(rec.Saved.Item.Kind); !ok || !kind.Seasonal() {
		return "/?saved=" + rec.Key
	}
	return string(setupURL(url.Values{
		"item": {strconv.FormatInt(rec.Saved.Item.ID, 10)}, "format": {rec.Input.Format}, "saved": {rec.Key},
	}))
}

// receiptID is the same for a repeated submit of the same page, and
// different for any other.
func receiptID(userID int64, form url.Values) string {
	if form.Get("nonce") == "" {
		return rand.Text()
	}
	sum := sha256.Sum256([]byte(strconv.FormatInt(userID, 10) + "|" + form.Encode()))
	return hex.EncodeToString(sum[:16])
}

// undoSave reverses an add and goes back to its setup page.
func (s *server) undoSave(w http.ResponseWriter, r *http.Request) {
	rec, err := s.catalog(r).UndoAdd(r.Context(), r.PostFormValue("saved"))
	s.respondReceipt(w, r, "/items/new/setup?undone="+rec.Key, err)
}

// keepWishes puts back the wishes an add cleared.
func (s *server) keepWishes(w http.ResponseWriter, r *http.Request) {
	rec, err := s.catalog(r).KeepWishes(r.Context(), r.PostFormValue("saved"))
	s.respondReceipt(w, r, s.savedURL(rec), err)
}

// respondReceipt goes to next, or says it's too late to change the add.
func (s *server) respondReceipt(w http.ResponseWriter, r *http.Request, next string, err error) {
	switch {
	case errors.Is(err, catalog.ErrNotFound):
		http.Redirect(w, r, "/?expired=1", http.StatusSeeOther)
	case err != nil:
		s.fail(w, r, err)
	default:
		http.Redirect(w, r, next, http.StatusSeeOther)
	}
}
