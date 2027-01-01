package web

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"maps"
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
	userID := viewerFrom(r.Context()).User.ID
	if id := q.Get("undone"); id != "" {
		saved, ok := s.receipts.find(id, userID)
		if !ok {
			http.Redirect(w, r, "/items/new", http.StatusSeeOther)
			return
		}
		form := saved.Form
		// Undo leaves the item if anything else was added to it.
		switch _, err := s.catalog(r).GetItem(r.Context(), saved.Saved.Item.ID); {
		case err == nil:
			form = withItem(form, saved.Saved.Item.ID)
		case !errors.Is(err, catalog.ErrNotFound):
			s.fail(w, r, err)
			return
		}
		data, _, ok := s.readSetup(w, r, form)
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
		found := s.lookup(r, form.Kind, form.Collection.ID, url.Values{"pick": {pick}})
		if found.Existing != nil {
			s.setupExisting(w, r, found.Existing.ID)
			return
		}
		data.Message = found.Message
		if found.Picked != nil {
			data.prefill(*found.Picked)
			data.Match, data.MatchLookup = found.Picked, found.Lookup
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
	if rec, ok := s.receipts.find(r.URL.Query().Get("saved"), viewerFrom(r.Context()).User.ID); ok && !rec.Undone && rec.Saved.Item.ID == id {
		data.Saved = &rec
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

// withItem is form for adding to an existing item.
func withItem(form url.Values, itemID int64) url.Values {
	form = maps.Clone(form)
	form.Set("item", strconv.FormatInt(itemID, 10))
	return form
}

// readSetup reads a submitted setup form, into the page showing it and what
// to save. Problems with the form's fields are in the page's Errors. Any
// other gets a response, and ok is false.
func (s *server) readSetup(w http.ResponseWriter, r *http.Request, form url.Values) (data setupData, in catalog.SaveInput, ok bool) {
	if id := form.Get("item"); id != "" {
		in.ItemID = parseID(id)
		if data, ok = s.existingSetup(w, r, in.ItemID); !ok {
			return setupData{}, catalog.SaveInput{}, false
		}
		data.SubmittedDetails, data.Errors = form, formErrors{}
	} else {
		if form.Get("collection") == "" {
			http.Error(w, "Choose a collection to add to.", http.StatusBadRequest)
			return setupData{}, catalog.SaveInput{}, false
		}
		if data.itemFormData, ok = s.addForm(r, parseID(form.Get("collection"))); !ok {
			http.NotFound(w, r)
			return setupData{}, catalog.SaveInput{}, false
		}
		in.Item, data.Errors = readItemForm(form, &data.itemFormData)
		provider, id := form.Get("provider"), form.Get("external_id")
		if l, ok := s.cfg.Lookups[data.Kind.Name()]; ok && provider == l.Provider() && id != "" && l.IsRef(provider+":"+id) {
			data.External = &catalog.ExternalRef{Provider: provider, ID: id}
			data.Match, data.MatchLookup = &catalog.Match{Provider: provider, ID: id}, l
			in.Item.External = data.External
			// Someone may have added it since the page was opened.
			item, err := s.catalog(r).ItemByExternalID(r.Context(), data.Collection.ID, provider, id)
			if err == nil {
				return s.readSetup(w, r, withItem(form, item.ID))
			}
			if !errors.Is(err, catalog.ErrNotFound) {
				s.fail(w, r, err)
				return setupData{}, catalog.SaveInput{}, false
			}
		}
		data.listSeasons()
	}
	data.Format, data.Note, data.Pressed = form.Get("format"), form.Get("note"), form.Get("save")
	if data.Kind.Seasonal() {
		chosen := readSeasons(form)
		data.choose(chosen)
		switch {
		case data.Seasons == nil:
			if data.Pressed != showSeasons || data.Existing == nil {
				data.Errors.add(errNoCount)
			}
		case data.Pressed != showSeasons:
			data.Errors.add(checkSeasons(chosen, data.Unlisted))
		}
	}
	return data, in, true
}

// saveSetup saves a copy or a wish, whichever button was pressed.
func (s *server) saveSetup(w http.ResponseWriter, r *http.Request) {
	data, in, ok := s.readSetup(w, r, r.PostForm)
	if !ok {
		return
	}
	userID := viewerFrom(r.Context()).User.ID
	var err error
	switch data.Pressed {
	case showSeasons:
		s.showSeasons(w, r, data)
		return
	case saveCopy:
		in.Copies, err = data.copies()
	case saveWish:
		in.Wants, err = data.wants()
	default:
		http.Error(w, "Choose whether you own it or want it.", http.StatusBadRequest)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if len(data.Errors) > 0 {
		s.renderSetup(w, r, http.StatusUnprocessableEntity, data)
		return
	}

	id := receiptID(userID, r.PostForm)
	err = s.receipts.save(id, userID, func() (receipt, error) {
		if data.byHand() {
			namesake, err := s.namesake(r, data, in.Item.Year)
			if err != nil {
				return receipt{}, err
			}
			if namesake != nil && parseID(r.PostFormValue("separate")) != namesake.ID {
				data.Namesake = namesake
				return receipt{}, errNamesake
			}
		}
		saved, err := s.catalog(r).Save(r.Context(), in)
		return receipt{
			Kind: data.Kind.Name(), Copy: data.Pressed == saveCopy, Format: data.Format, HasFormats: hasFormats(data.Kind),
			Saved: saved, Form: r.PostForm,
		}, err
	})
	if errors.Is(err, errNamesake) {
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
	rec, _ := s.receipts.find(id, userID)
	http.Redirect(w, r, s.savedURL(rec), http.StatusSeeOther)
}

// savedURL is the page confirming a save. Shows stay on the setup page, for
// their other seasons.
func (s *server) savedURL(rec receipt) string {
	if kind, ok := s.cfg.Kinds.Get(rec.Kind); !ok || !kind.Seasonal() {
		return "/?saved=" + rec.ID
	}
	return string(setupURL(url.Values{
		"item": {strconv.FormatInt(rec.Saved.Item.ID, 10)}, "format": {rec.Format}, "saved": {rec.ID},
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

var errNamesake = errors.New("title is already in the collection")

// namesake finds an item that a title entered by hand probably is: the same
// title in the collection, with nothing to tell them apart.
func (s *server) namesake(r *http.Request, data setupData, year *int64) (*catalog.Item, error) {
	views, err := s.catalog(r).Search(r.Context(), catalog.SearchQuery{Text: data.Title, CollectionID: data.Collection.ID})
	if err != nil {
		return nil, err
	}
	byline := data.Kind.Byline(data.Details)
	for _, v := range views {
		other := data.Kind.Byline(v.Item.Details)
		if !v.Exact ||
			(year != nil && v.Item.Year != nil && *year != *v.Item.Year) ||
			(byline != "" && other != "" && !strings.EqualFold(byline, other)) {
			continue
		}
		return &v.Item, nil
	}
	return nil, nil
}

// undoSave reverses a save and goes back to its setup page.
func (s *server) undoSave(w http.ResponseWriter, r *http.Request) {
	id, userID := r.PostFormValue("saved"), viewerFrom(r.Context()).User.ID
	ok, err := s.receipts.update(id, userID, func(rec *receipt) error {
		rec.Undone = true
		return s.catalog(r).Undo(r.Context(), rec.Saved)
	})
	switch {
	case !ok || errors.Is(err, catalog.ErrNotFound):
		http.Redirect(w, r, "/?expired=1", http.StatusSeeOther)
	case err != nil:
		s.fail(w, r, err)
	default:
		http.Redirect(w, r, "/items/new/setup?undone="+id, http.StatusSeeOther)
	}
}

// keepWishes puts back the wishes a save cleared.
func (s *server) keepWishes(w http.ResponseWriter, r *http.Request) {
	id, userID := r.PostFormValue("saved"), viewerFrom(r.Context()).User.ID
	var next string
	ok, err := s.receipts.update(id, userID, func(rec *receipt) error {
		next = s.savedURL(*rec)
		if len(rec.Saved.Cleared) == 0 {
			return nil
		}
		in := catalog.SaveInput{ItemID: rec.Saved.Item.ID}
		for _, w := range rec.Saved.Cleared {
			in.Wants = append(in.Wants, w.Input())
		}
		if _, err := s.catalog(r).Save(r.Context(), in); err != nil {
			return err
		}
		rec.Saved.Cleared, rec.Kept = nil, true
		return nil
	})
	switch {
	case !ok || errors.Is(err, catalog.ErrNotFound):
		http.Redirect(w, r, "/?expired=1", http.StatusSeeOther)
	case err != nil:
		s.fail(w, r, err)
	default:
		http.Redirect(w, r, next, http.StatusSeeOther)
	}
}
