package web_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
)

func tvSeason(n int) json.RawMessage { return json.RawMessage(fmt.Sprintf(`{"season":%d}`, n)) }

// addShow adds a show listing seasons 1 to n.
func addShow(t *testing.T, svc *catalog.Service, n int, copies []catalog.CopyInput, wants []catalog.WantInput) catalog.Item {
	t.Helper()
	seasons := []int{}
	for i := range n {
		seasons = append(seasons, i+1)
	}
	details, err := json.Marshal(map[string][]int{"seasons": seasons})
	assert.NoError(t, err)
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "tv", Title: "The Expanse", Details: details}, copies, wants)
	assert.NoError(t, err)
	return item
}

// tile is one season's checkbox and label.
func tile(t *testing.T, body string, n int) string {
	t.Helper()
	found := regexp.MustCompile(`<label class="season[^"]*"><input[^>]* value="` + strconv.Itoa(n) + `"[^>]*>.*?</label>`).FindString(body)
	assert.NotEqual(t, "", found, "no season %d", n)
	return found
}

// holdings lists a household's copies as "DVD 1" and wishes as "want DVD 1",
// with season 0 for the whole show.
func holdings(t *testing.T, svc *catalog.Service, itemID, householdID int64) []string {
	t.Helper()
	view, err := svc.GetItem(t.Context(), itemID)
	assert.NoError(t, err)
	number := func(raw json.RawMessage) int {
		var d struct{ Season int }
		assert.NoError(t, json.Unmarshal(raw, &d))
		return d.Season
	}
	out := []string{}
	for _, c := range view.Copies {
		if c.HouseholdID == householdID {
			assert.Contains(t, string(c.Details), `"ripped":false`)
			out = append(out, fmt.Sprintf("%s %d", c.Format, number(c.Details)))
		}
	}
	for _, w := range view.Wants {
		if w.HouseholdID == householdID {
			out = append(out, fmt.Sprintf("want %s %d", w.Format, number(w.Details)))
		}
	}
	return out
}

func TestSeasonGrid(t *testing.T) {
	srv, svc := lookupServer(t, fakeTMDB{})
	other, err := svc.CreateHousehold(t.Context(), "Cedar")
	assert.NoError(t, err)
	item := addShow(t, svc, 6, []catalog.CopyInput{
		{HouseholdID: 1, Format: "DVD", Details: tvSeason(1)},
		{HouseholdID: 1, Format: "DVD", Details: tvSeason(2)},
		{HouseholdID: 1, Format: "Blu-ray", Details: tvSeason(2)},
		{HouseholdID: 1, Details: tvSeason(3)},
		{HouseholdID: other.ID, Format: "DVD", Details: tvSeason(5)},
	}, []catalog.WantInput{
		{HouseholdID: 1, Format: "Blu-ray", Details: tvSeason(1)},
		{HouseholdID: 1, Details: tvSeason(4)},
	})
	page := get(srv, itemSetup(item.ID), kaleb).Body.String()
	for _, tt := range []struct {
		season      int
		mark, label string
		missing     bool
	}{
		{1, "DVD", "Season 1, DVD, wishlisted", false},
		{2, "2 copies", "Season 2, 2 copies, DVD and Blu-ray", false},
		{3, "Owned", "Season 3, owned", false},
		{4, "Want", "Season 4, wishlisted", false},
		{5, "", "Season 5", true},
		{6, "", "Season 6", true},
	} {
		got := tile(t, page, tt.season)
		assert.Contains(t, got, `aria-label="`+tt.label+`"`)
		assert.Contains(t, got, ">"+tt.mark+"</span>")
		assert.Equal(t, tt.missing, strings.Contains(got, "data-missing"), "season %d", tt.season)
		assert.NotContains(t, got, " checked")
	}
	assert.NotContains(t, page, `data-select="range"`)

	// A wish for the whole show covers every season.
	_, err = svc.AddWant(t.Context(), item.ID, catalog.WantInput{HouseholdID: 1})
	assert.NoError(t, err)
	page = get(srv, itemSetup(item.ID), kaleb).Body.String()
	assert.NotContains(t, page, "data-missing")
	assert.Contains(t, tile(t, page, 6), "Season 6, wishlisted")
}

func TestSeasonGridLong(t *testing.T) {
	for _, tt := range []struct {
		seasons     int
		owned, want string
		long        bool
	}{
		{12, "DVD", "Want", false},
		{13, "✓", "♡", true},
	} {
		t.Run(strconv.Itoa(tt.seasons), func(t *testing.T) {
			srv, svc := lookupServer(t, fakeTMDB{})
			item := addShow(t, svc, tt.seasons,
				[]catalog.CopyInput{{HouseholdID: 1, Format: "DVD", Details: tvSeason(1)}},
				[]catalog.WantInput{{HouseholdID: 1, Details: tvSeason(2)}})
			page := get(srv, itemSetup(item.ID), kaleb).Body.String()
			assert.Contains(t, tile(t, page, 1), ">"+tt.owned+"</span>")
			assert.Contains(t, tile(t, page, 2), ">"+tt.want+"</span>")
			assert.Equal(t, tt.long, strings.Contains(page, `data-select="range"`))
		})
	}
}

func TestSaveSeasons(t *testing.T) {
	srv, svc := lookupServer(t, fakeTMDB{})
	item := addShow(t, svc, 6, nil, []catalog.WantInput{{HouseholdID: 1, Format: "DVD", Details: tvSeason(2)}})
	next, _ := save(t, srv, itemSetup(item.ID), "copy", url.Values{"season": {"1", "2"}, "format": {"DVD"}})
	assert.True(t, strings.HasPrefix(next, "/items/new/setup?format=DVD&item=1&saved="), next)
	next, _ = save(t, srv, next, "copy", url.Values{"season": {"3"}, "format": {"Blu-ray"}})
	// The format carries over.
	save(t, srv, next, "wish", url.Values{"season": {"4", "5"}, "note": {"box set"}})
	assert.Equal(t, []string{"DVD 1", "DVD 2", "Blu-ray 3", "want Blu-ray 4", "want Blu-ray 5"}, holdings(t, svc, item.ID, 1))
	assert.Equal(t, "box set", onlyItem(t, svc).Wants[1].Note)
}

func TestWishForAllSeasons(t *testing.T) {
	srv, svc := lookupServer(t, fakeTMDB{})
	item := addShow(t, svc, 3, nil, nil)
	all := url.Values{"season": {"1", "2", "3"}, "format": {"DVD"}}
	next, _ := save(t, srv, itemSetup(item.ID), "wish", all)
	assert.Equal(t, []string{"want DVD 0"}, holdings(t, svc, item.ID, 1))
	save(t, srv, next, "copy", all)
	assert.Equal(t, []string{"DVD 1", "DVD 2", "DVD 3"}, holdings(t, svc, item.ID, 1))
}

func TestSaveSeasonsRejects(t *testing.T) {
	srv, svc := lookupServer(t, fakeTMDB{})
	item := addShow(t, svc, 6, nil, nil)
	form := setupValues(t, get(srv, itemSetup(item.ID), kaleb).Body.String())
	form.Set("save", "copy")
	form.Set("format", "VHS")
	form.Set("note", "box set")
	rec := postForm(srv, "/items/new/setup", kaleb, form)
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Contains(t, rec.Body.String(), "Pick a season first.")
	back := setupValues(t, rec.Body.String())
	assert.Equal(t, "VHS", back.Get("format"))
	assert.Equal(t, "box set", back.Get("note"))

	// As a page would send from before the show's seasons were corrected.
	form["season"] = []string{"2", "9"}
	rec = postForm(srv, "/items/new/setup", kaleb, form)
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Contains(t, rec.Body.String(), "Season 9 isn&#39;t one of this show&#39;s seasons.")
	assert.Equal(t, []string{"2"}, setupValues(t, rec.Body.String())["season"])
	assert.Equal(t, []string{}, holdings(t, svc, item.ID, 1))
}

func TestSetupPreselectsSeasons(t *testing.T) {
	srv, svc := lookupServer(t, fakeTMDB{})
	item := addShow(t, svc, 6, nil, nil)
	page := get(srv, itemSetup(item.ID)+"&season=2&season=9", kaleb).Body.String()
	assert.Equal(t, []string{"2"}, setupValues(t, page)["season"])
}

// savedID is the receipt named in a confirmation's URL.
func savedID(t *testing.T, next string) url.Values {
	t.Helper()
	u, err := url.Parse(next)
	assert.NoError(t, err)
	return url.Values{"saved": {u.Query().Get("saved")}}
}

func TestSeasonConfirmation(t *testing.T) {
	srv, svc := lookupServer(t, fakeTMDB{})
	item := addShow(t, svc, 6, nil, nil)
	path := itemSetup(item.ID)
	const undo = ">Undo</button>"

	next, _ := save(t, srv, path, "copy", url.Values{"season": {"3", "4"}, "format": {"DVD"}})
	page := get(srv, next, kaleb).Body.String()
	assert.Contains(t, page, "Added to your copies: DVD S3-4.")
	assert.Contains(t, page, undo)
	assert.Contains(t, page, `<a href="/">Done</a>`)
	assert.Equal(t, 0, len(setupValues(t, page)["season"]))

	wish := url.Values{"season": {"5"}, "format": {"Blu-ray"}, "note": {"box set"}}
	next, _ = save(t, srv, path, "wish", wish)
	assert.Contains(t, get(srv, next, kaleb).Body.String(), "Added to your wishlist: Blu-ray S5.")
	next, _ = save(t, srv, path, "wish", wish)
	page = get(srv, next, kaleb).Body.String()
	assert.Contains(t, page, "Already on your wishlist.")
	assert.NotContains(t, page, undo)

	next, _ = save(t, srv, path, "copy", url.Values{"season": {"5"}, "format": {"Blu-ray"}})
	page = get(srv, next, kaleb).Body.String()
	assert.Contains(t, page, "Took off your wishlist: Blu-ray S5.")
	assert.Contains(t, page, "Keep on wishlist")
	rec := postForm(srv, "/items/new/keep", kaleb, savedID(t, next))
	assert.Equal(t, next, rec.Header().Get("Location"))
	page = get(srv, next, kaleb).Body.String()
	assert.Contains(t, page, "Kept your wishlist as it was.")
	assert.NotContains(t, page, "Keep on wishlist")
	assert.Equal(t, []string{"DVD 3", "DVD 4", "Blu-ray 5", "want Blu-ray 5"}, holdings(t, svc, item.ID, 1))
	assert.Equal(t, "box set", onlyItem(t, svc).Wants[0].Note)

	next, _ = save(t, srv, path, "wish", url.Values{"season": {"1", "2", "3", "4", "5", "6"}, "format": {""}})
	assert.Contains(t, get(srv, next, kaleb).Body.String(), "Added to your wishlist: Any format, all seasons.")
}

func TestSeasonUndo(t *testing.T) {
	srv, svc := lookupServer(t, fakeTMDB{})
	item := addShow(t, svc, 6, nil, nil)
	next, _ := save(t, srv, itemSetup(item.ID), "copy", url.Values{"season": {"1", "2"}, "format": {"VHS"}})
	assert.Equal(t, "/?expired=1", postForm(srv, "/items/new/undo", "sub-dan", savedID(t, next)).Header().Get("Location"))
	assert.Equal(t, []string{"VHS 1", "VHS 2"}, holdings(t, svc, item.ID, 1))

	rec := postForm(srv, "/items/new/undo", kaleb, savedID(t, next))
	assert.Equal(t, []string{}, holdings(t, svc, item.ID, 1))
	back := setupValues(t, get(srv, rec.Header().Get("Location"), kaleb).Body.String())
	assert.Equal(t, []string{"1", "2"}, back["season"])
	assert.Equal(t, "VHS", back.Get("format"))
	// The confirmation is gone from the page it was on.
	assert.NotContains(t, get(srv, next, kaleb).Body.String(), "Added to your copies")
}

func TestUndoEarlierPass(t *testing.T) {
	t.Run("movie", func(t *testing.T) {
		srv, svc := movieServer(t, fakeGladiators{})
		first, _ := save(t, srv, pickSequel, "copy", url.Values{"format": {"DVD"}})
		save(t, srv, itemSetup(1), "wish", url.Values{"format": {"4K"}})
		rec := postForm(srv, "/items/new/undo", kaleb, savedID(t, first))
		page := get(srv, rec.Header().Get("Location"), kaleb).Body.String()
		assert.Equal(t, "1", setupValues(t, page).Get("item"))
		assert.Equal(t, "DVD", setupValues(t, page).Get("format"))
		assert.NotContains(t, page, `name="title"`)
		view := onlyItem(t, svc)
		assert.Equal(t, 0, len(view.Copies))
		assert.Equal(t, 1, len(view.Wants))
	})
}
