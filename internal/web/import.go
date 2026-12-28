package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/a-h/templ"
	"github.com/belak/x/slogx"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/importer"
)

// confirmPageSize is how many proposed lines the confirm list shows at
// once.
const confirmPageSize = 50

const bulkImportTitle = "Bulk import"

// importPageData is the import page: the paste form for one kind, the
// proposals to confirm, and every other queued line by state.
type importPageData struct {
	Kind    catalog.Kind
	Kinds   []catalog.Kind // the kinds that can be imported
	Format  string
	Lines   string
	Ripped  bool
	Notice  string
	Entries map[string][]importer.Entry // by state
	Confirm []importRow                 // the first proposals to confirm
}

func (d importPageData) count(state string) int { return len(d.Entries[state]) }

// total is how many lines are queued, in any state.
func (d importPageData) total() int {
	n := 0
	for _, entries := range d.Entries {
		n += len(entries)
	}
	return n
}

// importRow is a line on the confirm list, with what confirming it would
// do.
type importRow struct {
	Entry         importer.Entry
	Existing      *catalog.Item // the item already holding the match
	HasCopy       bool          // the household already has a copy there
	PageURL       string        // the match's page at its provider
	ProviderLabel string
}

// importKinds are the registered kinds that can be imported, in order.
func (s *server) importKinds() []catalog.Kind {
	if s.cfg.Import == nil {
		return nil
	}
	var kinds []catalog.Kind
	for _, k := range s.cfg.Kinds.All() {
		if _, ok := s.cfg.Import.Lookup(k.Name()); ok {
			kinds = append(kinds, k)
		}
	}
	return kinds
}

// importKind finds an importable kind by name, defaulting to the first.
func (s *server) importKind(name string) (catalog.Kind, bool) {
	kinds := s.importKinds()
	if len(kinds) == 0 {
		return nil, false
	}
	if name == "" {
		return kinds[0], true
	}
	for _, k := range kinds {
		if k.Name() == name {
			return k, true
		}
	}
	return nil, false
}

// importLine loads a line from the signed-in household's queue.
func (s *server) importLine(r *http.Request, id int64) (importer.Entry, error) {
	if s.cfg.Import == nil || id <= 0 {
		return importer.Entry{}, catalog.ErrNotFound
	}
	return s.cfg.Import.Entry(r.Context(), viewerFrom(r.Context()).Household.ID, id)
}

func (s *server) importData(r *http.Request, kindName string) (importPageData, bool, error) {
	kind, ok := s.importKind(kindName)
	if !ok {
		return importPageData{}, false, nil
	}
	entries, err := s.cfg.Import.Entries(r.Context(), viewerFrom(r.Context()).Household.ID)
	if err != nil {
		return importPageData{}, false, err
	}
	d := importPageData{Kind: kind, Kinds: s.importKinds(), Entries: map[string][]importer.Entry{}}
	for _, e := range entries {
		d.Entries[e.State] = append(d.Entries[e.State], e)
	}
	proposed := d.Entries[importer.StateProposed]
	for _, e := range proposed[:min(len(proposed), confirmPageSize)] {
		row := importRow{Entry: e}
		if l, ok := s.cfg.Import.Lookup(e.Kind); ok {
			row.PageURL, row.ProviderLabel = l.PageURL(e.Match.ID), l.ProviderLabel()
		}
		item, hasCopy, ok, err := s.cfg.Import.Existing(r.Context(), e)
		if err != nil {
			return importPageData{}, false, err
		}
		if ok {
			row.Existing, row.HasCopy = &item, hasCopy
		}
		d.Confirm = append(d.Confirm, row)
	}
	return d, true, nil
}

func (s *server) importPage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	d, ok, err := s.importData(r, q.Get("kind"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	d.Format, d.Ripped = q.Get("format"), q.Get("ripped") != ""
	switch {
	case q.Has("queued"):
		d.Notice = queuedNotice(q.Get("queued"), q.Get("skipped"), q.Get("dropped"))
	case q.Has("cleared"):
		d.Notice = "Removed " + plural(int(parseID(q.Get("cleared"))), "line", "lines") +
			" from the queue. Items already added stay in the catalog."
	case q.Has("confirmed"):
		d.Notice = "Added " + plural(int(parseID(q.Get("confirmed"))), "line", "lines") + "."
		if n := int(parseID(q.Get("failed"))); n > 0 {
			d.Notice += " " + plural(n, "line", "lines") + " couldn't be added and moved to No match."
		}
	}
	s.render(w, r, http.StatusOK, s.page(r, bulkImportTitle, importPage(d)))
}

// importStatus re-renders the import page's lists, which htmx polls while
// lines are being matched.
func (s *server) importStatus(w http.ResponseWriter, r *http.Request) {
	d, ok, err := s.importData(r, "")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.render(w, r, http.StatusOK, importStatus(d))
}

// queuedNotice describes a paste: "Queued 40 lines. 2 were already
// queued. 1 line couldn't be read."
func queuedNotice(queued, skipped, dropped string) string {
	msg := "Queued " + plural(int(parseID(queued)), "line", "lines") + "."
	if n := int(parseID(skipped)); n > 0 {
		msg += " " + plural(n, "was", "were") + " already queued."
	}
	if n := int(parseID(dropped)); n > 0 {
		msg += " " + plural(n, "line", "lines") + " couldn't be read."
	}
	return msg
}

func (s *server) importPaste(w http.ResponseWriter, r *http.Request) {
	if kind := r.PostFormValue("switch_kind"); kind != "" {
		s.switchImportKind(w, r, kind)
		return
	}
	kind, ok := s.importKind(r.PostFormValue("kind"))
	if !ok {
		http.Error(w, "That kind can't be imported.", http.StatusBadRequest)
		return
	}
	format := r.PostFormValue("format")
	if format != "" && !slices.Contains(kind.Formats(), format) {
		http.Error(w, "Unknown format.", http.StatusBadRequest)
		return
	}
	ripped := r.PostFormValue("ripped") != ""
	lines, dropped := importer.Parse(r.PostFormValue("lines"), importer.HasArtist(kind.Name()))

	added, err := s.cfg.Import.Add(r.Context(), viewerFrom(r.Context()).Household.ID, kind.Name(), format, ripped, lines)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	q := url.Values{
		"kind": {kind.Name()}, "queued": {strconv.Itoa(added)},
		"skipped": {strconv.Itoa(len(lines) - added)}, "dropped": {strconv.Itoa(dropped)},
	}
	if format != "" {
		q.Set("format", format)
	}
	if ripped {
		q.Set("ripped", "on")
	}
	http.Redirect(w, r, "/import?"+q.Encode(), http.StatusSeeOther)
}

func (s *server) switchImportKind(w http.ResponseWriter, r *http.Request, kind string) {
	d, ok, err := s.importData(r, kind)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	d.Lines = r.PostFormValue("lines")
	d.Ripped = r.PostFormValue("ripped") != ""
	if format := r.PostFormValue("format"); slices.Contains(d.Kind.Formats(), format) {
		d.Format = format
	}
	if strings.TrimSpace(d.Lines) != "" {
		d.Notice = "Pasted lines kept. Check the column order before queuing them."
	}
	s.render(w, r, http.StatusOK, s.page(r, bulkImportTitle, importPage(d)))
}

// importConfirm adds every checked line on the confirm list as its
// proposed match. A line that can't be added moves to No match with why.
func (s *server) importConfirm(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Import == nil {
		http.NotFound(w, r)
		return
	}
	ctx := r.Context()
	householdID := viewerFrom(ctx).Household.ID
	ids := make([]int64, 0, len(r.PostForm["line"]))
	for _, raw := range r.PostForm["line"] {
		if id := parseID(raw); id > 0 {
			ids = append(ids, id)
		}
	}
	proposals, err := s.cfg.Import.ProposedIDs(ctx, householdID, ids)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var confirmed, failed int
	for _, id := range proposals {
		_, err := s.cfg.Import.Confirm(ctx, householdID, id, nil)
		switch {
		case err == nil:
			confirmed++
		case errors.Is(err, catalog.ErrNotFound):
			continue
		default:
			s.cfg.Logger.Warn("import confirm failed", slogx.Int64("line", id), slogx.Err(err))
			err := s.cfg.Import.NoMatch(ctx, householdID, id, "Couldn't add the match: "+err.Error())
			if errors.Is(err, catalog.ErrNotFound) {
				continue
			}
			if err != nil {
				s.fail(w, r, err)
				return
			}
			failed++
		}
	}
	q := url.Values{"confirmed": {strconv.Itoa(confirmed)}}
	if failed > 0 {
		q.Set("failed", strconv.Itoa(failed))
	}
	http.Redirect(w, r, "/import?"+q.Encode(), http.StatusSeeOther)
}

// importConfirmOne confirms one line as the match the add page picked,
// when that match is already in the catalog: the line's copy goes on the
// existing item.
func (s *server) importConfirmOne(w http.ResponseWriter, r *http.Request) {
	e, err := s.importLine(r, parseID(r.PathValue("id")))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	lookup, ok := s.cfg.Import.Lookup(e.Kind)
	if !ok {
		http.NotFound(w, r)
		return
	}
	ref := r.PostFormValue("provider") + ":" + r.PostFormValue("external_id")
	if r.PostFormValue("provider") != lookup.Provider() || !lookup.IsRef(ref) {
		http.Error(w, "That match isn't for this kind.", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	m, err := lookup.Fetch(ctx, ref)
	if err != nil {
		if errors.Is(err, catalog.ErrNotFound) || errors.Is(err, catalog.ErrWrongRef) {
			http.Error(w, "That match wasn't found.", http.StatusBadRequest)
			return
		}
		s.cfg.Logger.Warn("import fetch failed", slogx.String("ref", ref), slogx.Err(err))
		http.Error(w, lookup.ProviderLabel()+" didn't answer. Go back and try again.", http.StatusBadGateway)
		return
	}
	householdID := viewerFrom(r.Context()).Household.ID
	if _, err := s.cfg.Import.Confirm(r.Context(), householdID, e.ID, &m); err != nil && !errors.Is(err, importer.ErrFinished) {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/import", http.StatusSeeOther)
}

func (s *server) importClearFinished(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Import == nil {
		http.NotFound(w, r)
		return
	}
	n, err := s.cfg.Import.ClearFinished(r.Context(), viewerFrom(r.Context()).Household.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/import?cleared="+strconv.Itoa(n), http.StatusSeeOther)
}

// importClear empties the queue, after asking.
func (s *server) importClear(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Import == nil {
		http.NotFound(w, r)
		return
	}
	householdID := viewerFrom(r.Context()).Household.ID
	if r.PostFormValue("confirm") != "yes" {
		entries, err := s.cfg.Import.Entries(r.Context(), householdID)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		s.render(w, r, http.StatusOK, s.page(r, "Clear the import queue", deletePage(deleteData{
			Question: "Clear the import queue?",
			Lines: []string{
				plural(len(entries), "line", "lines") + ", including any still to match, confirm, or add by hand.",
				"Items already added stay in the catalog.",
			},
			Action: "/import/clear",
			Button: "Clear the queue",
			Cancel: "/import",
		})))
		return
	}
	n, err := s.cfg.Import.Clear(r.Context(), householdID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/import?cleared="+strconv.Itoa(n), http.StatusSeeOther)
}

func (s *server) importSkip(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Import == nil {
		http.NotFound(w, r)
		return
	}
	householdID := viewerFrom(r.Context()).Household.ID
	if err := s.cfg.Import.Skip(r.Context(), householdID, parseID(r.PathValue("id"))); err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/import", http.StatusSeeOther)
}

func importPath(id int64) string {
	return "/import/" + strconv.FormatInt(id, 10)
}

// lineText shows a line as pasted: "2009 · 9", "1997 · Andrea Bocelli ·
// Romanza".
func lineText(e importer.Entry) string {
	parts := []string{}
	if e.Year != nil {
		parts = append(parts, strconv.FormatInt(*e.Year, 10))
	}
	if e.Artist != "" {
		parts = append(parts, e.Artist)
	}
	return strings.Join(append(parts, e.Title), " · ")
}

// matchText shows a proposed match: "Romanza (1996) · Andrea Bocelli".
func matchText(m catalog.Match) string {
	text := m.Values.Get("title")
	if y := m.Values.Get("year"); y != "" {
		text += " (" + y + ")"
	}
	if a := m.Values.Get("artist"); a != "" {
		text += " · " + a
	}
	return text
}

// entryCopyText describes a line's copy: "DVD, ripped".
func entryCopyText(e importer.Entry) string {
	text := e.Format
	if text == "" {
		text = "No format"
	}
	if e.Ripped {
		text += ", ripped"
	}
	return text
}

// editURL is the add page for a line, filled in from its proposed match,
// or searching for its title when it has none. Saving there marks the
// line added.
func editURL(e importer.Entry) templ.SafeURL {
	q := url.Values{"kind": {e.Kind}, "import": {strconv.FormatInt(e.ID, 10)}}
	if e.Format != "" {
		q.Set("format", e.Format)
	}
	if e.Ripped {
		q.Set("ripped", "on")
	}
	if m := e.Match; m != nil {
		q.Set("pick", m.Provider+":"+m.ID)
	} else {
		q.Set("title", e.Title)
		q.Set("lookup", strings.TrimSpace(e.Artist+" "+e.Title))
		if e.Year != nil {
			q.Set("year", strconv.FormatInt(*e.Year, 10))
		}
	}
	return templ.SafeURL("/items/new?" + q.Encode())
}

// importColumns says what a kind's lines hold.
func importColumns(kind catalog.Kind) string {
	if importer.HasArtist(kind.Name()) {
		return "Artist and title, one per line, with the year in front if you have it"
	}
	return "Titles, one per line, with the year in front if you have it"
}

// importPlaceholder is a few example lines for a kind, showing that the
// year is optional.
func importPlaceholder(kind catalog.Kind) string {
	if importer.HasArtist(kind.Name()) {
		return "1985\t\"Weird Al\" Yankovic\tDare to Be Stupid\n" +
			"1990\tThey Might Be Giants\tFlood\n" +
			"\tThe Muppets\tThe Muppet Movie"
	}
	return "1987\tThe Princess Bride\n" +
		"1999\tGalaxy Quest\n" +
		"\tThe Hitchhiker's Guide to the Galaxy"
}
