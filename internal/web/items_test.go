package web_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
)

func TestSearchShowsSummary(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, "sub-kaleb")
	dans := addCollection(t, svc, "Dan's Movies", "movie", "sub-dan")
	_, err := svc.CreateItem(t.Context(), catalog.ItemInput{CollectionID: moviesID, Title: "007: Skyfall"},
		[]catalog.CopyInput{{Format: "Blu-ray", Details: json.RawMessage(`{"ripped":true}`)}}, nil)
	assert.NoError(t, err)
	_, err = svc.CreateItem(t.Context(), catalog.ItemInput{CollectionID: dans.ID, Title: "Rocky IV"},
		[]catalog.CopyInput{{Format: "DVD"}}, nil)
	assert.NoError(t, err)

	body := get(srv, "/?q=skyfall", "sub-kaleb").Body.String()
	assert.Contains(t, body, "007: Skyfall")
	assert.Contains(t, body, "Yours: Blu-ray</div>")
	// The whole row links to the item.
	assert.Contains(t, body, `<a class="result item-row" href="/items/1">`)
	assert.NotContains(t, body, "Rocky IV")
	assert.Contains(t, body, "<html")

	rec := getHTMX(srv, "/?q=skyfall", "sub-kaleb")
	assert.NotContains(t, rec.Body.String(), "<html")
	assert.Contains(t, rec.Body.String(), "007: Skyfall")

	// Dan's DVD is unripped, but ripping and upgrades live under Tools.
	rocky := get(srv, "/?collection=all&q=rocky", "sub-kaleb").Body.String()
	assert.NotContains(t, rocky, `Rip Needed`)
	assert.NotContains(t, rocky, `value="unripped"`)
	// Dan's copy doesn't look like yours, and its ripping isn't your concern.
	assert.Contains(t, rocky, "Dan&#39;s Movies: DVD</div>")
	assert.NotContains(t, rocky, "Yours:")
	assert.NotContains(t, rocky, "not ripped")
	assert.Contains(t, rocky, `<a href="/tools">Tools</a>`)
	assert.NotContains(t, rocky, `href="/upgrades"`)
	assert.NotContains(t, rocky, `value="upgrade"`)
	assert.NotContains(t, rocky, `class="tag upgrade"`)
	assert.Contains(t, get(srv, fmt.Sprintf("/?collection=%d", dans.ID), "sub-kaleb").Body.String(), "Rocky IV")
}

func TestSearchShowsNotOwned(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, "sub-kaleb")
	_, err := svc.CreateItem(t.Context(), catalog.ItemInput{CollectionID: moviesID, Title: "Beverly Hills Cop"}, nil, nil)
	assert.NoError(t, err)
	assert.Contains(t, get(srv, "/?q=beverly", "sub-kaleb").Body.String(), "Not owned")
}

func TestItemPage(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, "sub-kaleb")
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{
		CollectionID: tvID, Title: "Downton Abbey", Details: json.RawMessage(`{"seasons":[1,2,3,4,5,6]}`),
	}, []catalog.CopyInput{{Format: "DVD", Details: json.RawMessage(`{"season":4,"ripped":true}`)}},
		[]catalog.WantInput{{Details: json.RawMessage(`{"season":4}`)}})
	assert.NoError(t, err)

	rec := get(srv, fmt.Sprintf("/items/%d", item.ID), "sub-kaleb")
	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "Downton Abbey")
	assert.Contains(t, body, "<td>4</td><td>DVD </td>")
}

func TestItemNotesAppearBeforeCopies(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, "sub-kaleb")
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{
		CollectionID: moviesID, Title: "The Firm", Notes: "Watch the theatrical cut.",
	}, nil, nil)
	assert.NoError(t, err)
	body := get(srv, fmt.Sprintf("/items/%d", item.ID), "sub-kaleb").Body.String()
	notes := strings.Index(body, "Watch the theatrical cut.")
	assert.True(t, notes > strings.Index(body, "<h1>The Firm</h1>"))
	assert.True(t, notes < strings.Index(body, `id="copies"`))
}

func TestItemNotesRenderMarkdown(t *testing.T) {
	tests := []struct {
		name, notes, want string
	}{
		{"emphasis", "Watch the **theatrical** cut.", "<p>Watch the <strong>theatrical</strong> cut.</p>"},
		{"list", "- One\n- Two", "<ul>\n<li>One</li>\n<li>Two</li>\n</ul>"},
		{"line break", "One\nTwo", "<p>One<br>\nTwo</p>"},
		{"bare link", "https://example.com", `<a href="https://example.com">https://example.com</a>`},
		{"raw html", "<script>alert(1)</script>", "<!-- raw HTML omitted -->"},
		{"web link", "[x](HTTPS://example.com)", `<p><a href="HTTPS://example.com">x</a></p>`},
		{"relative link", "[x](/items/2)", `<p><a href="/items/2">x</a></p>`},
		{"javascript link", "[**x**](javascript:alert)", "<p><strong>x</strong></p>"},
		{"entity in scheme", "[x](javascript&colon;alert)", "<p>x</p>"},
		{"encoded letter in scheme", "[x](&#106;avascript:alert)", "<p>x</p>"},
		{"tab in scheme", "[x](java&Tab;script:alert)", "<p>x</p>"},
		{"reference link", "[x][r]\n\n[r]: javascript:alert", "<p>x</p>"},
		{"other scheme", "[x](ftp://example.com)", "<p>x</p>"},
		{"autolink scheme", "<ssh://example.com>", "<p>ssh://example.com</p>"},
		{"email", "a@example.com", "<p>a@example.com</p>"},
		{"web image", "![x](https://example.com/a.png)", `<p><img src="https://example.com/a.png" alt="x"></p>`},
		{"data image", "![x](data:image/png;base64,AAAA)", "<p>x</p>"},
		{"rejected image in rejected link", "[a ![x](data:y)](ftp://z)", "<p>a x</p>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv, svc, _ := newTestServerWithCollections(t, "sub-kaleb")
			item, err := svc.CreateItem(t.Context(), catalog.ItemInput{
				CollectionID: moviesID, Title: "The Firm", Notes: tt.notes,
			}, nil, nil)
			assert.NoError(t, err)
			body := get(srv, fmt.Sprintf("/items/%d", item.ID), "sub-kaleb").Body.String()
			assert.Contains(t, body, tt.want)
			assert.NotContains(t, body, "alert(1)")
		})
	}
}

func TestItemPageNotFound(t *testing.T) {
	srv, _, _ := newTestServerWithCollections(t, "sub-kaleb")
	assert.Equal(t, http.StatusNotFound, get(srv, "/items/999", "sub-kaleb").Code)
	assert.Equal(t, http.StatusNotFound, get(srv, "/items/abc", "sub-kaleb").Code)
}

func TestSearchFilterNothingHere(t *testing.T) {
	srv, _, _ := newTestServerWithCollections(t, "sub-kaleb")
	body := get(srv, "/?collection=3", "sub-kaleb").Body.String()
	assert.Contains(t, body, "Nothing matches these filters.")
	assert.Contains(t, body, `class="button primary" href="/">Clear filters</a>`)
	assert.NotContains(t, body, "Add to wishlist")

	body = get(srv, "/?q=Romanza&collection=3&show=wishlist", "sub-kaleb").Body.String()
	assert.Contains(t, body, `class="button primary" href="/?q=Romanza">Clear filters</a>`)
	assert.Contains(t, body, `href="/items/new?collection=3&amp;title=Romanza"`)
}

func TestSearchShowsSeasons(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, "sub-kaleb")
	ripped := season(1)
	ripped.Details = json.RawMessage(`{"season":1,"ripped":true}`)
	item := tvItem(t, svc, "[1,2,3,4]", ripped, season(2))
	for _, n := range []int{3, 4} {
		_, err := svc.AddWant(t.Context(), item.ID, catalog.WantInput{
			Format: "DVD", Details: json.RawMessage(fmt.Sprintf(`{"season":%d}`, n)),
		})
		assert.NoError(t, err)
	}
	body := getHTMX(srv, "/", "sub-kaleb").Body.String()
	assert.Contains(t, body, "Yours: Blu-ray S1-2, not ripped: S2</div>")
	assert.Contains(t, body, "You want: DVD S3-4</div>")
}

func TestSearchAddIsLast(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, "sub-kaleb")
	_, err := svc.CreateItem(t.Context(), catalog.ItemInput{CollectionID: moviesID, Title: "Gladiator"}, nil, nil)
	assert.NoError(t, err)
	for _, path := range []string{"/?q=gladiator", "/?q=gladiator&show=owned", "/?q=zardoz"} {
		body := getHTMX(srv, path, "sub-kaleb").Body.String()
		add := strings.Index(body, `href="/items/new?collection=`)
		assert.True(t, add > strings.LastIndex(body, `href="/items/1"`), path)
		assert.Equal(t, 4, strings.Count(body, "/items/new"), path)
	}
	assert.NotContains(t, getHTMX(srv, "/", "sub-kaleb").Body.String(), "/items/new")
}

func TestSearchCapsHiddenMatches(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, "sub-kaleb")
	for i := range 12 {
		_, err := svc.CreateItem(t.Context(), catalog.ItemInput{CollectionID: moviesID, Title: fmt.Sprintf("Movie %02d", i)}, nil, nil)
		assert.NoError(t, err)
	}
	body := getHTMX(srv, "/?q=movie&show=owned", "sub-kaleb").Body.String()
	assert.Equal(t, 10, strings.Count(body, ">Not owned</div>"))
	assert.Contains(t, body, "Clear filters to see more.")
}

func TestSearchPutsExactTitleFirst(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, "sub-kaleb")
	for title, sort := range map[string]string{"Alien Nation": "1", "Aliens": "2", "Alien": "3"} {
		_, err := svc.CreateItem(t.Context(), catalog.ItemInput{CollectionID: moviesID, Title: title, SortTitle: sort}, nil, nil)
		assert.NoError(t, err)
	}
	body := getHTMX(srv, "/?q=alien", "sub-kaleb").Body.String()
	assert.True(t, strings.Index(body, ">Alien<") < strings.Index(body, ">Alien Nation<"), body)
	assert.True(t, strings.Index(body, ">Alien Nation<") < strings.Index(body, ">Aliens<"), body)
}

func TestSearchShowsByline(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, "sub-kaleb")
	year := int64(1997)
	_, err := svc.CreateItem(t.Context(), catalog.ItemInput{
		CollectionID: musicID, Title: "Romanza", Year: &year, Details: json.RawMessage(`{"artist":"Andrea Bocelli"}`),
	}, nil, nil)
	assert.NoError(t, err)
	// The artist leads, standing in for the kind.
	assert.Contains(t, get(srv, "/", "sub-kaleb").Body.String(), "Andrea Bocelli · 1997")
}

func TestSearchCount(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, "sub-kaleb")
	for _, title := range []string{"Rocky IV", "The Firm"} {
		_, err := svc.CreateItem(t.Context(), catalog.ItemInput{CollectionID: moviesID, Title: title}, nil, nil)
		assert.NoError(t, err)
	}
	assert.Contains(t, get(srv, "/", "sub-kaleb").Body.String(), "2 items")
	assert.Contains(t, get(srv, "/?collection=all&q=rocky", "sub-kaleb").Body.String(), "1 item<")
}

func tvItem(t *testing.T, svc *catalog.Service, seasons string, copies ...catalog.CopyInput) catalog.Item {
	t.Helper()
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{
		CollectionID: tvID, Title: "Downton Abbey", Details: json.RawMessage(`{"seasons":` + seasons + `}`),
	}, nil, nil)
	assert.NoError(t, err)
	for _, c := range copies {
		_, err := svc.AddCopy(t.Context(), item.ID, c)
		assert.NoError(t, err)
	}
	return item
}

func season(n int) catalog.CopyInput {
	return catalog.CopyInput{Format: "Blu-ray", Details: json.RawMessage(fmt.Sprintf(`{"season":%d}`, n))}
}

func TestItemPageGapRow(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, "sub-kaleb")
	item := tvItem(t, svc, "[1,2,3]", season(1), season(3))
	body := get(srv, fmt.Sprintf("/items/%d", item.ID), "sub-kaleb").Body.String()
	assert.Contains(t, body, `<td>2</td><td colspan="2">—</td>`)
	assert.Contains(t, body, fmt.Sprintf(`href="/items/%d/copies/new?season=2"`, item.ID))
}

func TestItemPageWishlistPanel(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, "sub-kaleb")
	item := tvItem(t, svc, "[1,2,3,4,5]")
	w4, err := svc.AddWant(t.Context(), item.ID, catalog.WantInput{
		Format: "Blu-ray", Note: "Box set", Details: json.RawMessage(`{"season":4}`),
	})
	assert.NoError(t, err)
	w5, err := svc.AddWant(t.Context(), item.ID, catalog.WantInput{
		Note: "Legacy note", Details: json.RawMessage(`{"season":5}`),
	})
	assert.NoError(t, err)

	body := get(srv, fmt.Sprintf("/items/%d", item.ID), "sub-kaleb").Body.String()
	assert.Contains(t, body, `class="panel dashed"`)
	assert.Contains(t, body, `<td>Blu-ray <div class="muted">Box set</div>`)
	assert.Contains(t, body, `<td>Any format <div class="muted">Legacy note</div>`)
	assert.Contains(t, body, fmt.Sprintf(`href="/wishlist/%d/edit"`, w4.ID))
	assert.Contains(t, body, fmt.Sprintf(`href="/wishlist/%d/edit"`, w5.ID))
}

func TestItemPageMovieNotOwned(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, "sub-kaleb")
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{CollectionID: moviesID, Title: "The Firm"}, nil, nil)
	assert.NoError(t, err)
	body := get(srv, fmt.Sprintf("/items/%d", item.ID), "sub-kaleb").Body.String()
	// Empty tables are only their headers.
	assert.Contains(t, body, `<span class="empty">Not owned yet.</span>`)
	assert.Contains(t, body, `<span class="empty">Nothing wishlisted yet.</span>`)
	assert.NotContains(t, body, "<table>")
}

func TestItemPageUnownedSeasonsKeepTable(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, "sub-kaleb")
	tvItem(t, svc, "[1,2]")
	body := get(srv, "/items/1", "sub-kaleb").Body.String()
	assert.NotContains(t, body, "Not owned yet.")
	assert.Contains(t, body, "<td>1-2</td>")
}

func TestItemPageShowsCopyNotes(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, "sub-kaleb")
	_, err := svc.CreateItem(t.Context(), catalog.ItemInput{CollectionID: moviesID, Title: "The Firm"},
		[]catalog.CopyInput{{Format: "DVD", Notes: "box set"}}, nil)
	assert.NoError(t, err)
	assert.Contains(t, get(srv, "/items/1", "sub-kaleb").Body.String(), `<td>DVD <div class="muted">box set</div></td>`)
}

func TestSearchNothingFoundOneButton(t *testing.T) {
	srv, _, _ := newTestServerWithCollections(t, "sub-kaleb")
	body := get(srv, "/?q=the+rockford+files", "sub-kaleb").Body.String()
	assert.Contains(t, body, "Nothing matches.")
	assert.Contains(t, body, `href="/items/new?collection=1&amp;title=the+rockford+files"`)
	assert.Contains(t, body, "Add “the rockford files” to")
	assert.NotContains(t, body, "Add to wishlist")
}

func TestSearchShow(t *testing.T) {
	srv, svc, _ := newTestServerWithCollections(t, "sub-kaleb")
	dans := addCollection(t, svc, "Dan's Movies", "movie", "sub-dan")
	add := func(collectionID int64, title string, copies []catalog.CopyInput, wants []catalog.WantInput) {
		t.Helper()
		_, err := svc.CreateItem(t.Context(), catalog.ItemInput{CollectionID: collectionID, Title: title}, copies, wants)
		assert.NoError(t, err)
	}
	add(moviesID, "Alien", []catalog.CopyInput{{Format: "DVD", Details: json.RawMessage(`{"ripped":true}`)}}, nil)
	add(moviesID, "Brazil", []catalog.CopyInput{{Format: "DVD"}}, nil)
	add(moviesID, "Dune", nil, []catalog.WantInput{{}})
	add(dans.ID, "Eraserhead", []catalog.CopyInput{{}}, nil)

	titles := func(path string) []string {
		t.Helper()
		body := get(srv, path, "sub-kaleb").Body.String()
		var out []string
		for _, title := range []string{"Alien", "Brazil", "Dune", "Eraserhead"} {
			if strings.Contains(body, `<strong class="row-main">`+title+`</strong>`) {
				out = append(out, title)
			}
		}
		return out
	}
	assert.Equal(t, []string{"Alien", "Brazil", "Dune"}, titles("/"))
	assert.Equal(t, []string{"Alien", "Brazil", "Dune", "Eraserhead"}, titles("/?collection=all"))
	assert.Equal(t, []string{"Dune"}, titles("/?show=wishlist"))
	assert.Equal(t, []string{"Alien", "Brazil", "Eraserhead"}, titles("/?collection=all&show=owned"))
	assert.Equal(t, []string{"Alien", "Brazil"}, titles("/?show=owned"))
	assert.Equal(t, []string{"Dune"}, titles("/?show=unowned"))
	// An unknown value shows everything.
	assert.Equal(t, []string{"Alien", "Brazil", "Dune"}, titles("/?show=bogus"))
	assert.Contains(t, get(srv, "/?show=owned", "sub-kaleb").Body.String(), `<option value="owned" selected>Owned</option>`)
}
