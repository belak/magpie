package web_test

import (
	"encoding/json"
	"errors"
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
	t.Run("show", func(t *testing.T) {
		srv, svc := lookupServer(t, fakeTMDB{})
		first, _ := save(t, srv, pickRockford, "copy", url.Values{"season": {"1"}, "format": {"DVD"}})
		save(t, srv, first, "copy", url.Values{"season": {"2"}})
		rec := postForm(srv, "/items/new/undo", kaleb, savedID(t, first))
		page := get(srv, rec.Header().Get("Location"), kaleb).Body.String()
		assert.Equal(t, "1", setupValues(t, page).Get("item"))
		assert.Equal(t, []string{"1"}, setupValues(t, page)["season"])
		assert.NotContains(t, page, `name="title"`)
		assert.Equal(t, []string{"DVD 2"}, holdings(t, svc, 1, 1))
	})
}

const pickRockford = "/items/new/setup?kind=tv&pick=tmdb:tv/2390"

// tiles counts a page's seasons.
func tiles(body string) int { return strings.Count(body, `type="checkbox" name="season" `) }

func noItems(t *testing.T, svc *catalog.Service) {
	t.Helper()
	views, err := svc.Search(t.Context(), catalog.SearchQuery{})
	assert.NoError(t, err)
	assert.Equal(t, 0, len(views))
}

func TestNewShowFromMatch(t *testing.T) {
	srv, svc := lookupServer(t, fakeTMDB{})
	list := get(srv, "/items/new?kind=tv&lookup=rockford", kaleb).Body.String()
	assert.Contains(t, list, "pick=tmdb%3Atv%2F2390")

	next, form := save(t, srv, pickRockford, "copy", url.Values{"season": {"1", "2"}, "format": {"DVD"}})
	save(t, srv, next, "copy", url.Values{"season": {"3"}, "format": {"Blu-ray"}})
	view := onlyItem(t, svc)
	assert.Equal(t, "The Rockford Files", view.Item.Title)
	assert.Equal(t, `{"seasons":[1,2,3,4,5,6]}`, string(view.Item.Details))
	assert.Equal(t, []string{"DVD 1", "DVD 2", "Blu-ray 3"}, holdings(t, svc, view.Item.ID, 1))

	// Going back and saving again adds to the same show.
	form["season"] = []string{"4"}
	assert.Equal(t, http.StatusSeeOther, postForm(srv, "/items/new/setup", kaleb, form).Code)
	assert.Equal(t, 4, len(onlyItem(t, svc).Copies))
}

func TestNewShowLong(t *testing.T) {
	srv, svc := lookupServer(t, fakeTMDB{})
	const pick = "/items/new/setup?kind=tv&pick=tmdb:tv/38"
	assert.Equal(t, 38, tiles(get(srv, pick, kaleb).Body.String()))
	all := url.Values{"format": {""}}
	for i := range 38 {
		all.Add("season", strconv.Itoa(i+1))
	}
	save(t, srv, pick, "wish", all)
	assert.Equal(t, []string{"want  0"}, holdings(t, svc, 1, 1))
}

// asksForSeasons checks that a page wants a season count before anything
// can be saved, and returns its form.
func asksForSeasons(t *testing.T, body string) url.Values {
	t.Helper()
	assert.Contains(t, body, `name="season_count"`)
	assert.Contains(t, body, ">Show seasons</button>")
	assert.Equal(t, 0, tiles(body))
	assert.NotContains(t, body, "I own this")
	return setupValues(t, body)
}

func TestShowAsksForSeasons(t *testing.T) {
	const setup = "/items/new/setup"
	t.Run("match without a count", func(t *testing.T) {
		srv, svc := lookupServer(t, fakeTMDB{})
		form := asksForSeasons(t, get(srv, setup+"?kind=tv&pick=tmdb:tv/1955", kaleb).Body.String())
		form.Set("season_count", "10")
		form.Set("save", "seasons")
		rec := postForm(srv, setup, kaleb, form)
		assert.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		assert.Equal(t, 10, tiles(body))
		noItems(t, svc)

		form = setupValues(t, body)
		assert.Equal(t, "tv/1955", form.Get("external_id"))
		form.Set("season", "1")
		form.Set("save", "copy")
		assert.Equal(t, http.StatusSeeOther, postForm(srv, setup, kaleb, form).Code)
		assert.Equal(t, `{"seasons":[1,2,3,4,5,6,7,8,9,10]}`, string(onlyItem(t, svc).Item.Details))
	})

	t.Run("by hand", func(t *testing.T) {
		srv, svc := lookupServer(t, fakeTMDB{})
		form := asksForSeasons(t, get(srv, setup+"?kind=tv&title=Taskmaster", kaleb).Body.String())
		form.Set("save", "seasons")
		rec := postForm(srv, setup, kaleb, form)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Contains(t, fieldBlock(t, rec.Body.String(), "season_count"), "Enter the number of seasons.")

		form.Set("season_count", "3")
		form.Set("title", " ")
		rec = postForm(srv, setup, kaleb, form)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.Contains(t, fieldBlock(t, rec.Body.String(), "title"), "a title is required")

		form.Set("title", "Taskmaster")
		body := postForm(srv, setup, kaleb, form).Body.String()
		assert.Contains(t, body, "<h1>Taskmaster</h1>")
		assert.Equal(t, 3, tiles(body))
		noItems(t, svc)
	})

	t.Run("provider down", func(t *testing.T) {
		srv, _ := lookupServer(t, fakeTMDB{err: errors.New("boom")})
		body := get(srv, pickRockford+"&title=The+Rockford+Files", kaleb).Body.String()
		assert.Contains(t, body, "TMDB didn&#39;t answer.")
		assert.Equal(t, "The Rockford Files", asksForSeasons(t, body).Get("title"))
	})

	t.Run("existing show", func(t *testing.T) {
		srv, svc := lookupServer(t, fakeTMDB{})
		year := int64(1971)
		before, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "tv", Title: "Columbo", SortTitle: "Lieutenant", Year: &year, Notes: "Just one more thing"},
			[]catalog.CopyInput{{HouseholdID: 1, Format: "DVD", Details: tvSeason(1)}}, nil)
		assert.NoError(t, err)
		form := asksForSeasons(t, get(srv, itemSetup(before.ID), kaleb).Body.String())
		form.Set("season_count", "0")
		form.Set("save", "seasons")
		assert.Equal(t, http.StatusUnprocessableEntity, postForm(srv, setup, kaleb, form).Code)

		form.Set("season_count", "4")
		form.Set("format", "VHS")
		rec := postForm(srv, setup, kaleb, form)
		assert.Equal(t, http.StatusSeeOther, rec.Code)
		body := get(srv, rec.Header().Get("Location"), kaleb).Body.String()
		assert.Equal(t, 4, tiles(body))
		assert.Contains(t, tile(t, body, 1), "Season 1, DVD")
		assert.Equal(t, "VHS", setupValues(t, body).Get("format"))
		after := onlyItem(t, svc).Item
		assert.Equal(t, `{"seasons":[1,2,3,4]}`, string(after.Details))
		after.Details = before.Details
		assert.Equal(t, before, after)

		// An older page doesn't change a count that's there by now.
		form.Set("season_count", "2")
		assert.Equal(t, http.StatusSeeOther, postForm(srv, setup, kaleb, form).Code)
		assert.Equal(t, `{"seasons":[1,2,3,4]}`, string(onlyItem(t, svc).Item.Details))
	})
}

func TestNewShowFixesCount(t *testing.T) {
	srv, _ := lookupServer(t, fakeTMDB{})
	form := setupValues(t, get(srv, pickRockford, kaleb).Body.String())
	assert.Equal(t, "6", form.Get("season_count"))
	for k, v := range map[string]string{"save": "seasons", "season_count": "7", "season": "2", "format": "VHS", "note": "box set"} {
		form.Set(k, v)
	}
	rec := postForm(srv, "/items/new/setup", kaleb, form)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, 7, tiles(rec.Body.String()))
	back := setupValues(t, rec.Body.String())
	for _, k := range []string{"season", "format", "note", "external_id", "season_count"} {
		assert.Equal(t, form.Get(k), back.Get(k), k)
	}
}

func TestShowByHandNamesake(t *testing.T) {
	srv, svc := lookupServer(t, fakeTMDB{})
	_, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "tv", Title: "Columbo", Details: json.RawMessage(`{"seasons":[1,2,3]}`)}, nil, nil)
	assert.NoError(t, err)
	rec := postForm(srv, "/items/new/setup", kaleb, url.Values{
		"kind": {"tv"}, "title": {"Columbo"}, "season_count": {"3"}, "season": {"2"}, "format": {"DVD"}, "save": {"copy"},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Contains(t, rec.Body.String(), `href="/items/new/setup?format=DVD&amp;item=1&amp;note=&amp;season=2"`)
}

func TestStaleNewShowPage(t *testing.T) {
	for _, tt := range []struct {
		name, seasons, button string
		code                  int
		want                  []string
	}{
		{"fewer seasons", `[1,2,3,4]`, "copy", http.StatusUnprocessableEntity, []string{}},
		{"more seasons", `[1,2,3,4,5,6,7]`, "wish", http.StatusSeeOther,
			[]string{"want DVD 1", "want DVD 2", "want DVD 3", "want DVD 4", "want DVD 5", "want DVD 6"}},
		{"no count", `[]`, "copy", http.StatusUnprocessableEntity, []string{}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			srv, svc := lookupServer(t, fakeTMDB{})
			form := setupValues(t, get(srv, pickRockford, kaleb).Body.String())
			item, err := svc.CreateItem(t.Context(), catalog.ItemInput{
				Kind: "tv", Title: "The Rockford Files", Details: json.RawMessage(`{"seasons":` + tt.seasons + `}`),
				External: &catalog.ExternalRef{Provider: "tmdb", ID: "tv/2390"},
			}, nil, nil)
			assert.NoError(t, err)

			form["season"] = []string{"1", "2", "3", "4", "5", "6"}
			form.Set("format", "DVD")
			form.Set("save", tt.button)
			rec := postForm(srv, "/items/new/setup", kaleb, form)
			assert.Equal(t, tt.code, rec.Code)
			assert.Equal(t, tt.want, holdings(t, svc, item.ID, 1))
			if tt.code != http.StatusSeeOther {
				assert.Contains(t, rec.Body.String(), `name="item" value="1"`)
			}
		})
	}
}

func TestUndoLaterPassFromBackPage(t *testing.T) {
	srv, svc := lookupServer(t, fakeTMDB{})
	_, form := save(t, srv, pickRockford, "copy", url.Values{"season": {"1"}, "format": {"DVD"}})
	form.Set("season", "2")
	rec := postForm(srv, "/items/new/setup", kaleb, form)
	rec = postForm(srv, "/items/new/undo", kaleb, savedID(t, rec.Header().Get("Location")))
	page := get(srv, rec.Header().Get("Location"), kaleb).Body.String()
	assert.Equal(t, "1", setupValues(t, page).Get("item"))
	assert.Contains(t, tile(t, page, 1), "Season 1, DVD")
	assert.Equal(t, []string{"DVD 1"}, holdings(t, svc, 1, 1))
}
