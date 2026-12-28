package web

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/belak/magpie/internal/catalog"
)

// newCopy is one copy on the add page, not yet saved. The page carries it
// in hidden fields named copy.<Index>.<field>.
type newCopy struct {
	Index  int
	Season string // for seasonal kinds
	Format string
	Ripped bool
	Notes  string
}

// newWish is one wishlist entry on the add page, not yet saved. The page
// carries it in hidden fields named wish.<Index>.<field>.
type newWish struct {
	Index  int
	Season string // for seasonal kinds; blank is the whole show
	Format string
	Note   string
}

// copyDefaults are the format and ripped flag a new copy starts with when
// there's no earlier copy to copy them from: the last add's, when adding
// another.
type copyDefaults struct {
	Format string
	Ripped bool
}

// draftEditor is the add page's open form. Exactly one of Copy and Wish is
// set.
type draftEditor struct {
	Copy   *newCopy
	Wish   *newWish
	New    bool // adding rather than editing the entry with its Index
	At     int  // the unowned season it was opened from, or 0
	Errors formErrors
}

// addDraft is the copies and wishlist entries to save with a new item.
type addDraft struct {
	Copies       []newCopy
	Wishes       []newWish
	CopyDefaults copyDefaults
	WishFormat   string // what the first new wishlist entry starts with
	Editor       *draftEditor
	NoWishlist   bool // import lines are things you own
}

// draftIndexes lists the numbered entries in form under prefix, in the
// order they were added.
func draftIndexes(form url.Values, prefix string) []int {
	var out []int
	for key := range form {
		rest, ok := strings.CutPrefix(key, prefix+".")
		if !ok {
			continue
		}
		index, field, _ := strings.Cut(rest, ".")
		if n, err := strconv.Atoi(index); err == nil && n >= 0 && field == "shown" {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

func draftField(prefix string, index int, field string) string {
	return prefix + "." + strconv.Itoa(index) + "." + field
}

// readAddDraft reads the draft and its open form, if any.
func readAddDraft(form url.Values, noWishlist bool) addDraft {
	d := addDraft{
		CopyDefaults: copyDefaults{Format: form.Get("default_format"), Ripped: form.Get("default_ripped") != ""},
		NoWishlist:   noWishlist,
	}
	for _, n := range draftIndexes(form, "copy") {
		d.Copies = append(d.Copies, newCopy{
			Index:  n,
			Season: strings.TrimSpace(form.Get(draftField("copy", n, "season"))),
			Format: form.Get(draftField("copy", n, "format")),
			Ripped: form.Get(draftField("copy", n, "ripped")) != "",
			Notes:  form.Get(draftField("copy", n, "notes")),
		})
	}
	if !noWishlist {
		d.WishFormat = form.Get("default_wish_format")
		for _, n := range draftIndexes(form, "wish") {
			d.Wishes = append(d.Wishes, newWish{
				Index:  n,
				Season: strings.TrimSpace(form.Get(draftField("wish", n, "season"))),
				Format: form.Get(draftField("wish", n, "format")),
				Note:   form.Get(draftField("wish", n, "note")),
			})
		}
	}

	index, err := strconv.Atoi(form.Get("editing_index"))
	editor := draftEditor{New: err != nil, At: int(parseID(form.Get("at")))}
	switch form.Get("editing") {
	case "copy":
		editor.Copy = &newCopy{
			Index: index, Season: strings.TrimSpace(form.Get("season")), Format: form.Get("format"),
			Ripped: form.Get("ripped") != "", Notes: form.Get("copy_notes"),
		}
		d.Editor = &editor
	case "wish":
		if !noWishlist {
			editor.Wish = &newWish{
				Index: index, Season: strings.TrimSpace(form.Get("want_seasons")),
				Format: form.Get("want_format"), Note: form.Get("want_note"),
			}
			d.Editor = &editor
		}
	}
	return d
}

// addCopy appends a copy that starts like the last one.
func (d *addDraft) addCopy(season string) {
	d.Copies = append(d.Copies, d.nextCopy(season))
}

func (d *addDraft) nextCopy(season string) newCopy {
	next := newCopy{Season: season, Format: d.CopyDefaults.Format, Ripped: d.CopyDefaults.Ripped}
	if n := len(d.Copies); n > 0 {
		last := d.Copies[n-1]
		next.Index, next.Format, next.Ripped = last.Index+1, last.Format, last.Ripped
	}
	return next
}

func (d *addDraft) nextWish(season string) newWish {
	next := newWish{Season: season, Format: d.WishFormat}
	if n := len(d.Wishes); n > 0 {
		last := d.Wishes[n-1]
		next.Index, next.Format = last.Index+1, last.Format
	}
	return next
}

// closeEditor moves the open form's entry into the draft. If the entry
// isn't valid it stays open with its error, and closeEditor returns false.
func (d *addDraft) closeEditor(form KindForm, item catalog.Item) bool {
	e := d.Editor
	if e == nil {
		return true
	}
	if e.Copy != nil {
		if _, err := e.Copy.input(form, item); err != nil {
			e.Errors = formErrors{"copy_details": errorMessage(err)}
			return false
		}
		if e.New {
			e.Copy.Index = d.nextCopy("").Index
			d.Copies = append(d.Copies, *e.Copy)
		} else if i := slices.IndexFunc(d.Copies, func(c newCopy) bool { return c.Index == e.Copy.Index }); i >= 0 {
			d.Copies[i] = *e.Copy
		}
	} else {
		if _, err := e.Wish.input(form, item); err != nil {
			e.Errors = formErrors{"want_details": errorMessage(err)}
			return false
		}
		if e.New {
			e.Wish.Index = d.nextWish("").Index
			d.Wishes = append(d.Wishes, *e.Wish)
		} else if i := slices.IndexFunc(d.Wishes, func(w newWish) bool { return w.Index == e.Wish.Index }); i >= 0 {
			d.Wishes[i] = *e.Wish
		}
	}
	d.Editor = nil
	return true
}

// removeEdited drops the entry open for editing.
func (d *addDraft) removeEdited() {
	e := d.Editor
	d.Editor = nil
	if e == nil || e.New {
		return
	}
	if e.Copy != nil {
		d.Copies = slices.DeleteFunc(d.Copies, func(c newCopy) bool { return c.Index == e.Copy.Index })
	} else {
		d.Wishes = slices.DeleteFunc(d.Wishes, func(w newWish) bool { return w.Index == e.Wish.Index })
	}
}

// open opens a form: what is "copy" or "wish", action is "new" or "edit",
// and n is the season or the entry's index.
func (d *addDraft) open(what, action, n string) {
	number, err := strconv.Atoi(n)
	switch {
	case what == "copy" && action == "new":
		c := d.nextCopy(n)
		d.Editor = &draftEditor{Copy: &c, New: true, At: number}
	case what == "wish" && action == "new" && !d.NoWishlist:
		w := d.nextWish(n)
		d.Editor = &draftEditor{Wish: &w, New: true, At: number}
	case what == "copy" && action == "edit" && err == nil:
		if i := slices.IndexFunc(d.Copies, func(c newCopy) bool { return c.Index == number }); i >= 0 {
			c := d.Copies[i]
			d.Editor = &draftEditor{Copy: &c}
		}
	case what == "wish" && action == "edit" && err == nil:
		if i := slices.IndexFunc(d.Wishes, func(w newWish) bool { return w.Index == number }); i >= 0 {
			w := d.Wishes[i]
			d.Editor = &draftEditor{Wish: &w}
		}
	}
}

// inputs turns the draft into what CreateItem saves, for household. An
// entry that isn't valid moves to an open form with its error, and ok is
// false.
func (d *addDraft) inputs(form KindForm, item catalog.Item, householdID int64) (copies []catalog.CopyInput, wants []catalog.WantInput, ok bool) {
	for i, c := range d.Copies {
		in, err := c.input(form, item)
		if err != nil {
			d.Copies = slices.Delete(d.Copies, i, i+1)
			d.Editor = &draftEditor{Copy: &c, New: true, Errors: formErrors{"copy_details": errorMessage(err)}}
			return nil, nil, false
		}
		in.HouseholdID = householdID
		copies = append(copies, in)
	}
	for i, w := range d.Wishes {
		in, err := w.input(form, item)
		if err != nil {
			d.Wishes = slices.Delete(d.Wishes, i, i+1)
			d.Editor = &draftEditor{Wish: &w, New: true, Errors: formErrors{"want_details": errorMessage(err)}}
			return nil, nil, false
		}
		in.HouseholdID = householdID
		wants = append(wants, in)
	}
	return copies, wants, true
}

// values are the copy's fields as its kind's parser and form expect them.
func (c newCopy) values() url.Values {
	v := url.Values{"season": {c.Season}}
	if c.Ripped {
		v.Set("ripped", "on")
	}
	return v
}

func (c newCopy) input(form KindForm, item catalog.Item) (catalog.CopyInput, error) {
	details, err := form.ParseCopy(item, c.values())
	return catalog.CopyInput{Format: c.Format, Notes: c.Notes, Details: details}, err
}

func (w newWish) values() url.Values {
	return url.Values{"want_seasons": {w.Season}}
}

func (w newWish) input(form KindForm, item catalog.Item) (catalog.WantInput, error) {
	in := catalog.WantInput{Format: w.Format, Note: w.Note}
	parsed, err := form.ParseWants(item, w.values())
	if err == nil && len(parsed) == 1 {
		in.Details = parsed[0]
	}
	return in, err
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

// lastWishFormat is the wishlist format "add another" carries.
func lastWishFormat(wishes []newWish) string {
	if len(wishes) == 0 {
		return ""
	}
	return wishes[len(wishes)-1].Format
}

// collection lays the draft out as the item page would show it once saved.
// Entries use their index plus one as an ID.
func (d itemFormData) collection() itemPageData {
	item := d.provisional()
	view := catalog.ItemView{Item: item}
	for _, c := range d.Draft.Copies {
		if in, err := c.input(d.Form, item); err == nil {
			view.Copies = append(view.Copies, catalog.Copy{
				ID: int64(c.Index) + 1, HouseholdID: d.Household.ID,
				Format: in.Format, Notes: in.Notes, Details: in.Details,
			})
		}
	}
	for _, w := range d.Draft.Wishes {
		if in, err := w.input(d.Form, item); err == nil {
			view.Wants = append(view.Wants, catalog.Want{
				ID: int64(w.Index) + 1, HouseholdID: d.Household.ID,
				Format: in.Format, Note: in.Note, Details: in.Details,
			})
		}
	}
	page := itemPageData{
		View: view, Kind: d.Kind, Form: d.Form, Household: d.Household,
		Groups: d.Kind.Groups(item, view.Copies, view.Wants), Draft: &d.Draft,
	}

	e := d.Draft.Editor
	if e == nil {
		return page
	}
	page.Editor = &collectionEditor{At: e.At}
	if e.Copy != nil {
		data := newCopyForm(page, "")
		data.Format, data.Notes, data.Errors = e.Copy.Format, e.Copy.Notes, e.Errors
		if in, err := e.Copy.input(d.Form, item); err == nil {
			data.Details = in.Details
		} else {
			data.InvalidDetails = e.Copy.values()
		}
		page.Editor.Copy = &data
		if !e.New {
			page.Editor.ID = int64(e.Copy.Index) + 1
		}
		return page
	}
	data := newWishForm(page)
	data.Format, data.Note, data.Errors = e.Wish.Format, e.Wish.Note, e.Errors
	if in, err := e.Wish.input(d.Form, item); err == nil {
		data.Details = in.Details
	} else {
		data.InvalidDetails = e.Wish.values()
	}
	page.Editor.Wish = &data
	if !e.New {
		page.Editor.ID = int64(e.Wish.Index) + 1
	}
	return page
}

// draftCollection takes one step in the add page's unsaved copies and
// wishlist. Opening another form keeps the entry in the one already open.
// With no step it lays them out again, after the item's details change.
func (s *server) draftCollection(w http.ResponseWriter, r *http.Request) {
	data, ok := s.addForm(r, r.PostFormValue("kind"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := s.loadAddImport(r, r.PostForm, &data); err != nil {
		s.fail(w, r, err)
		return
	}
	// A bad season count lays out no seasons.
	data.Details, _ = data.Form.ParseDetails(r.PostForm)
	data.Draft = readAddDraft(r.PostForm, data.Import != nil)

	step := r.PostFormValue("draft")
	switch step {
	case "":
	case "cancel":
		data.Draft.Editor = nil
	case "remove":
		data.Draft.removeEdited()
	default:
		if data.Draft.closeEditor(data.Form, data.provisional()) && step != "save" {
			what, rest, _ := strings.Cut(step, ".")
			action, n, _ := strings.Cut(rest, ".")
			data.Draft.open(what, action, n)
		}
	}
	page := data.collection()
	page.Focus = step != ""
	s.render(w, r, http.StatusOK, itemCollection(page))
}
