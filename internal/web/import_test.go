package web_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/importer"
	"github.com/belak/magpie/internal/kind/movie"
	"github.com/belak/magpie/internal/kind/music"
	"github.com/belak/magpie/internal/kind/other"
	"github.com/belak/magpie/internal/kind/tv"
	"github.com/belak/magpie/internal/provider/tmdb"
	"github.com/belak/magpie/internal/store/storetest"
	"github.com/belak/magpie/internal/web"
)

// fakeMovies is a TMDB with two films called The Firm.
type fakeMovies struct{}

var firms = []tmdb.Movie{
	{ID: 2009, Title: "The Firm", ReleaseDate: "2009-05-01"},
	{ID: 37233, Title: "The Firm", ReleaseDate: "1993-06-30"},
}

func (fakeMovies) SearchMovies(_ context.Context, query string) ([]tmdb.Movie, error) {
	if strings.Contains(strings.ToLower(query), "firm") {
		return firms, nil
	}
	return nil, nil
}

func (fakeMovies) Movie(_ context.Context, id int) (tmdb.Movie, error) {
	for _, m := range firms {
		if m.ID == id {
			return m, nil
		}
	}
	return tmdb.Movie{}, tmdb.ErrNotFound
}

// importServer is a test server with movie imports, and a household for
// sub-kaleb. The matchers don't run.
func importServer(t *testing.T) (http.Handler, *catalog.Service, *importer.Importer) {
	t.Helper()
	mv, mu := movie.New(), music.New()
	kinds := catalog.NewRegistry(mv, tv.New(), mu, other.New())
	database := storetest.Open(t)
	svc := catalog.NewService(database, kinds)
	lookup := movie.NewLookup(fakeMovies{})
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	imports := importer.New(importer.Config{
		DB: database, Catalog: svc,
		Kinds:   map[string]importer.Kind{"movie": mv, "music": mu},
		Lookups: map[string]catalog.Lookup{"movie": lookup},
		Logger:  logger,
	})
	srv, err := web.New(web.Config{
		Catalog: svc, Kinds: kinds,
		Lookups:  map[string]catalog.Lookup{"movie": lookup},
		Import:   imports,
		Identity: web.IdentityConfig{UserHeader: userHeader},
		Version:  "test",
		Logger:   logger,
	})
	assert.NoError(t, err)
	h, err := svc.CreateHousehold(t.Context(), "Kaleb & Sereina")
	assert.NoError(t, err)
	u, err := svc.EnsureUser(t.Context(), "sub-kaleb", "", "")
	assert.NoError(t, err)
	assert.NoError(t, svc.SetUserHousehold(t.Context(), u.ID, h.ID))
	return srv, svc, imports
}

func TestImportPage(t *testing.T) {
	srv, _, _ := importServer(t)
	body := get(srv, "/import", "sub-kaleb").Body.String()
	assert.Contains(t, body, "<h1>Bulk import</h1>")
	assert.Contains(t, body, `<a href="/tools" aria-current="location">Tools</a>`)
	assert.NotContains(t, body, `<a href="/import">Import</a>`)
	tools := get(srv, "/tools", "sub-kaleb").Body.String()
	assert.Contains(t, tools, `<a class="result" href="/import"><strong>Bulk import</strong>`)
	assert.Contains(t, get(srv, "/import/clear", "sub-kaleb").Body.String(),
		`<a href="/tools" aria-current="location">Tools</a>`)
	assert.Contains(t, body, `<span aria-current="true">Movie</span>`)
	// Music has no lookup in this server, so it can't be imported.
	assert.NotContains(t, body, "kind=music")
	assert.Equal(t, http.StatusNotFound, get(srv, "/import?kind=tv", "sub-kaleb").Code)
}

func TestImportKindSwitchDoesNotQueueLines(t *testing.T) {
	srv, _, imports := importServer(t)
	rec := postForm(srv, "/import?kind=movie", "sub-kaleb", url.Values{
		"kind": {"music"}, "switch_kind": {"movie"}, "format": {"CD"},
		"lines": {"1993\tThe Firm\n2009\tThe Firm"}, "ripped": {"on"},
	})
	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "1993\tThe Firm\n2009\tThe Firm</textarea>")
	assert.Contains(t, body, `name="ripped" checked`)
	assert.Contains(t, body, "Check the column order before queuing them.")
	assert.NotContains(t, body, " selected>")
	entries, err := imports.Entries(t.Context(), 1)
	assert.NoError(t, err)
	assert.Equal(t, 0, len(entries))
}

func TestImportPaste(t *testing.T) {
	srv, _, imports := importServer(t)
	rec := postForm(srv, "/import", "sub-kaleb", url.Values{
		"kind": {"movie"}, "format": {"Blu-ray"}, "ripped": {"on"},
		"lines": {"Year\tTitle\n1993\tThe Firm\n2009\tThe Firm\n2010\t\n"},
	})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	next := rec.Header().Get("Location")
	assert.Equal(t, "/import?dropped=1&format=Blu-ray&kind=movie&queued=2&ripped=on&skipped=0", next)

	body := get(srv, next, "sub-kaleb").Body.String()
	assert.Contains(t, body, "Queued 2 lines. 1 line couldn&#39;t be read.")
	assert.Contains(t, body, "Matching 2 lines…")
	assert.Contains(t, body, `hx-trigger="every 5s"`)
	// The paste's settings stay for the next one.
	assert.Contains(t, body, `<option value="Blu-ray" selected>`)

	entries, err := imports.Entries(t.Context(), 1)
	assert.NoError(t, err)
	assert.Equal(t, 2, len(entries))
	assert.Equal(t, "Blu-ray", entries[0].Format)
	assert.True(t, entries[0].Ripped)

	// Pasting again queues nothing new.
	rec = postForm(srv, "/import", "sub-kaleb", url.Values{"kind": {"movie"}, "lines": {"1993\tThe Firm"}})
	assert.Contains(t, rec.Header().Get("Location"), "queued=0")
	assert.Contains(t, rec.Header().Get("Location"), "skipped=1")

	rec = postForm(srv, "/import", "sub-kaleb", url.Values{"kind": {"movie"}, "format": {"Laserdisc"}, "lines": {"1993\tThe Firm"}})
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

// queueAndMatch queues movie lines and runs the matchers until none are
// pending, returning the lines in order.
func queueAndMatch(t *testing.T, imports *importer.Importer, text string) []importer.Entry {
	t.Helper()
	lines, _ := importer.Parse(text, false)
	_, err := imports.Add(t.Context(), 1, "movie", "DVD", false, lines)
	assert.NoError(t, err)

	return matchQueues(t, imports, 1)[1]
}

func matchQueues(t *testing.T, imports *importer.Importer, households ...int64) map[int64][]importer.Entry {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		imports.Run(ctx)
		close(done)
	}()
	defer func() {
		cancel()
		<-done
	}()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		queues := make(map[int64][]importer.Entry, len(households))
		pending := false
		for _, householdID := range households {
			entries, err := imports.Entries(t.Context(), householdID)
			assert.NoError(t, err)
			queues[householdID] = entries
			for _, e := range entries {
				pending = pending || e.State == importer.StatePending
			}
		}
		if !pending {
			return queues
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("lines were never matched")
	return nil
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestImportConfirm(t *testing.T) {
	srv, svc, imports := importServer(t)
	entries := queueAndMatch(t, imports, "1994\tThe Firm\n2009\tThe Firm\n")
	for _, e := range entries {
		assert.Equal(t, importer.StateProposed, e.State)
	}

	body := get(srv, "/import", "sub-kaleb").Body.String()
	assert.Contains(t, body, "To confirm (2)")
	assert.Contains(t, body, "1994 · The Firm · DVD")
	assert.Contains(t, body, "→ The Firm (1993)")
	assert.Contains(t, body, `href="https://www.themoviedb.org/movie/37233" target="_blank"`)
	assert.Contains(t, body, "Sheet says 1994, TMDB has 1993.")
	assert.Contains(t, body, `name="line" value="`+itoa(entries[0].ID)+`" checked`)

	// Only the checked line is added.
	rec := postForm(srv, "/import/confirm", "sub-kaleb", url.Values{"line": {itoa(entries[0].ID)}})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/import?confirmed=1", rec.Header().Get("Location"))
	assert.Contains(t, get(srv, "/import?confirmed=1", "sub-kaleb").Body.String(), "Added 1 line.")

	got, err := imports.Entry(t.Context(), 1, entries[0].ID)
	assert.NoError(t, err)
	assert.Equal(t, importer.StateAdded, got.State)
	view, err := svc.GetItem(t.Context(), *got.ItemID)
	assert.NoError(t, err)
	assert.Equal(t, "The Firm", view.Item.Title)
	assert.Equal(t, int64(1993), *view.Item.Year)
	assert.Equal(t, "DVD", view.Copies[0].Format)

	got, err = imports.Entry(t.Context(), 1, entries[1].ID)
	assert.NoError(t, err)
	assert.Equal(t, importer.StateProposed, got.State)
}

func TestImportConfirmExisting(t *testing.T) {
	srv, svc, imports := importServer(t)
	other, err := svc.CreateHousehold(t.Context(), "Dan")
	assert.NoError(t, err)
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{
		Kind: "movie", Title: "The Firm", External: &catalog.ExternalRef{Provider: "tmdb", ID: "movie/37233"},
	}, []catalog.CopyInput{{HouseholdID: other.ID, Format: "VHS"}}, nil)
	assert.NoError(t, err)
	entries := queueAndMatch(t, imports, "1993\tThe Firm\n")

	body := get(srv, "/import", "sub-kaleb").Body.String()
	assert.Contains(t, body, "Already in the catalog</a>; confirming adds your copy.")

	postForm(srv, "/import/confirm", "sub-kaleb", url.Values{"line": {itoa(entries[0].ID)}})
	view, err := svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)
	assert.Equal(t, 2, len(view.Copies))
}

func TestImportSkip(t *testing.T) {
	srv, _, imports := importServer(t)
	entries := queueAndMatch(t, imports, "1993\tThe Firm\n")
	rec := postForm(srv, "/import/"+itoa(entries[0].ID)+"/skip", "sub-kaleb", nil)
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/import", rec.Header().Get("Location"))

	body := get(srv, "/import", "sub-kaleb").Body.String()
	assert.Contains(t, body, "Skipped (1)")
	assert.NotContains(t, body, "To confirm")
	assert.NotContains(t, body, `hx-trigger="every 5s"`)
}

func TestImportEditProposed(t *testing.T) {
	srv, svc, imports := importServer(t)
	e := queueAndMatch(t, imports, "1994\tThe Firm\n")[0]

	link := "/items/new?format=DVD&import=" + itoa(e.ID) + "&kind=movie&pick=tmdb%3Amovie%2F37233"
	assert.Contains(t, get(srv, "/import", "sub-kaleb").Body.String(), strings.ReplaceAll(link, "&", "&amp;"))

	page := get(srv, link, "sub-kaleb").Body.String()
	assert.Contains(t, page, "From the sheet")
	assert.NotContains(t, page, `id="wishlist"`)
	assert.Contains(t, page, "1994 · The Firm")
	// Filled in from the match, with the line's copy.
	assert.Contains(t, page, `name="title" value="The Firm"`)
	assert.Contains(t, page, `name="year" value="1993"`)
	assert.Contains(t, page, `name="copy.0.format" value="DVD"`)
	assert.Contains(t, page, `formaction="/import/`+itoa(e.ID)+`/skip"`)
	// Lookups keep the line.
	assert.Contains(t, page, `name="import" value="`+itoa(e.ID)+`"`)

	rec := postForm(srv, "/items", "sub-kaleb", url.Values{
		"kind": {"movie"}, "title": {"The Firm (1993)"}, "sort_title": {"Firm 1"}, "year": {"1993"},
		"provider": {"tmdb"}, "external_id": {"movie/37233"}, "import": {itoa(e.ID)},
		"copy.0.shown": {"1"}, "copy.0.format": {"Blu-ray"},
	})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	assert.Equal(t, "/import", rec.Header().Get("Location"))
	got, err := imports.Entry(t.Context(), 1, e.ID)
	assert.NoError(t, err)
	assert.Equal(t, importer.StateAdded, got.State)
	view, err := svc.GetItem(t.Context(), *got.ItemID)
	assert.NoError(t, err)
	assert.Equal(t, "The Firm (1993)", view.Item.Title)
	assert.Equal(t, "Firm 1", view.Item.SortTitle)
	assert.Equal(t, "Blu-ray", view.Copies[0].Format)
	assert.Equal(t, int64(1), view.Copies[0].HouseholdID)
}

func TestImportNoMatchAddByHand(t *testing.T) {
	srv, _, imports := importServer(t)
	e := queueAndMatch(t, imports, "1994\tSome Obscure Film\n")[0]
	assert.Equal(t, importer.StateNoMatch, e.State)

	body := get(srv, "/import", "sub-kaleb").Body.String()
	assert.Contains(t, body, "No match (1)")
	assert.Contains(t, body, "No results on TMDB.")
	link := "/items/new?format=DVD&import=" + itoa(e.ID) + "&kind=movie&lookup=Some+Obscure+Film&title=Some+Obscure+Film&year=1994"
	assert.Contains(t, body, strings.ReplaceAll(link, "&", "&amp;"))

	page := get(srv, link, "sub-kaleb").Body.String()
	assert.Contains(t, page, `name="year" value="1994"`)
	assert.Contains(t, page, "No matches.")
	// The lookup's search form keeps the line.
	assert.Contains(t, page, `<input type="hidden" name="import" value="`+itoa(e.ID)+`">`)
}

func TestImportPickReplacesSheetDetails(t *testing.T) {
	srv, _, imports := importServer(t)
	e := queueAndMatch(t, imports, "1994\tSome Obscure Film\n")[0]
	link := "/items/new?import=" + itoa(e.ID) + "&kind=movie&title=Some+Obscure+Film&year=1994"
	form := formValues(t, get(srv, link, "sub-kaleb").Body.String())
	form.Set("pick", "tmdb:movie/37233")
	form = formValues(t, postForm(srv, "/items/new", "sub-kaleb", form).Body.String())
	assert.Equal(t, "The Firm", form.Get("title"))
	assert.Equal(t, "1993", form.Get("year"))
}

func TestImportUseExisting(t *testing.T) {
	srv, svc, imports := importServer(t)
	other, err := svc.CreateHousehold(t.Context(), "Dan")
	assert.NoError(t, err)
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{
		Kind: "movie", Title: "The Firm", External: &catalog.ExternalRef{Provider: "tmdb", ID: "movie/2009"},
	}, []catalog.CopyInput{{HouseholdID: other.ID, Format: "VHS"}}, nil)
	assert.NoError(t, err)
	e := queueAndMatch(t, imports, "1993\tThe Firm\n")[0]

	// Picking the 2009 film on the add page, which is already in the catalog.
	page := get(srv, "/items/new?import="+itoa(e.ID)+"&kind=movie&pick=tmdb%3Amovie%2F2009", "sub-kaleb").Body.String()
	assert.Contains(t, page, `action="/import/`+itoa(e.ID)+`/confirm"`)

	rec := postForm(srv, "/import/"+itoa(e.ID)+"/confirm", "sub-kaleb", url.Values{
		"provider": {"tmdb"}, "external_id": {"movie/2009"},
	})
	assert.Equal(t, http.StatusSeeOther, rec.Code)
	view, err := svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)
	assert.Equal(t, 2, len(view.Copies))

	rec = postForm(srv, "/import/"+itoa(e.ID)+"/confirm", "sub-kaleb", url.Values{
		"provider": {"tmdb"}, "external_id": {"tv/2390"},
	})
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestImportOffWithoutImporter(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	assert.Equal(t, http.StatusNotFound, get(srv, "/import", "sub-kaleb").Code)
	assert.Equal(t, http.StatusNotFound, postForm(srv, "/import/1/skip", "sub-kaleb", nil).Code)
	assert.Equal(t, http.StatusNotFound, postForm(srv, "/items", "sub-kaleb", url.Values{
		"kind": {"movie"}, "title": {"The Firm"}, "import": {"1"},
	}).Code)
	assert.NotContains(t, get(srv, "/", "sub-kaleb").Body.String(), `href="/import"`)
}

func TestImportClear(t *testing.T) {
	srv, svc, imports := importServer(t)
	entries := queueAndMatch(t, imports, "1994\tThe Firm\n2009\tThe Firm\n1994\tSome Obscure Film\n")
	// The first is added, the second stays to confirm, the third has no match.
	postForm(srv, "/import/confirm", "sub-kaleb", url.Values{"line": {itoa(entries[0].ID)}})

	body := get(srv, "/import", "sub-kaleb").Body.String()
	assert.Contains(t, body, "Clear 1 finished line")

	// Clearing finished lines leaves the others, and the item.
	rec := postForm(srv, "/import/clear-finished", "sub-kaleb", nil)
	assert.Equal(t, "/import?cleared=1", rec.Header().Get("Location"))
	assert.Contains(t, get(srv, "/import?cleared=1", "sub-kaleb").Body.String(),
		"Removed 1 line from the queue. Items already added stay in the catalog.")
	left, err := imports.Entries(t.Context(), 1)
	assert.NoError(t, err)
	assert.Equal(t, 2, len(left))
	views, err := svc.Search(t.Context(), catalog.SearchQuery{})
	assert.NoError(t, err)
	assert.Equal(t, 1, len(views))

	// Clearing the queue asks first.
	page := get(srv, "/import/clear", "sub-kaleb").Body.String()
	assert.Contains(t, page, "Clear the import queue?")
	assert.Contains(t, page, "2 lines, including any still to match")
	rec = postForm(srv, "/import/clear", "sub-kaleb", nil)
	assert.Equal(t, http.StatusOK, rec.Code)
	left, err = imports.Entries(t.Context(), 1)
	assert.NoError(t, err)
	assert.Equal(t, 2, len(left))

	rec = postForm(srv, "/import/clear", "sub-kaleb", url.Values{"confirm": {"yes"}})
	assert.Equal(t, "/import?cleared=2", rec.Header().Get("Location"))
	left, err = imports.Entries(t.Context(), 1)
	assert.NoError(t, err)
	assert.Equal(t, 0, len(left))
	views, err = svc.Search(t.Context(), catalog.SearchQuery{})
	assert.NoError(t, err)
	assert.Equal(t, 1, len(views))
	assert.NotContains(t, get(srv, "/import", "sub-kaleb").Body.String(), "Clear the queue")
}
