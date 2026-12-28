package importer

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/movie"
	"github.com/belak/magpie/internal/kind/music"
	"github.com/belak/magpie/internal/kind/tv"
	"github.com/belak/magpie/internal/provider"
	"github.com/belak/magpie/internal/store/storetest"
)

// linkLookup fetches matches by link.
type linkLookup struct {
	matches map[string]catalog.Match
	calls   int
}

func (*linkLookup) Provider() string         { return "tmdb" }
func (*linkLookup) ProviderLabel() string    { return "TMDB" }
func (*linkLookup) IsRef(string) bool        { return true }
func (*linkLookup) PageURL(id string) string { return "https://tmdb/" + id }
func (*linkLookup) Search(context.Context, string) ([]catalog.Match, error) {
	return nil, nil
}

func (l *linkLookup) Fetch(_ context.Context, ref string) (catalog.Match, error) {
	l.calls++
	m, ok := l.matches[ref]
	if !ok {
		return catalog.Match{}, catalog.ErrNotFound
	}
	return m, nil
}

const sheetHeader = "row,kind,title,link,format,ripped,ripped_seasons,seasons,notes,follow_up\n"

type sheetFixture struct {
	sheet  *Sheet
	svc    *catalog.Service
	lookup *linkLookup
	home   int64
}

func newSheetFixture(t *testing.T) *sheetFixture {
	t.Helper()
	match := func(id, title, year, seasons string) catalog.Match {
		v := url.Values{"title": {title}, "year": {year}}
		if seasons != "" {
			v.Set("season_count", seasons)
		}
		return catalog.Match{Provider: "tmdb", ID: id, Title: title, Values: v}
	}
	lookup := &linkLookup{matches: map[string]catalog.Match{
		"https://tmdb/movie/1": match("movie/1", "The Philadelphia Story", "1940", ""),
		"https://tmdb/tv/2":    match("tv/2", "Futurama", "1999", "3"),
	}}
	album := match("abc", "Greatest Hits", "1994", "")
	album.Provider = "musicbrainz"
	album.Values.Set("artist", "Benny Goodman")
	lookup.matches["https://mb/abc"] = album
	database := storetest.Open(t)
	mv, show, mu := movie.New(), tv.New(), music.New()
	svc := catalog.NewService(database, catalog.NewRegistry(mv, show, mu))
	h, err := svc.CreateHousehold(t.Context(), "Home")
	assert.NoError(t, err)
	return &sheetFixture{
		svc: svc, lookup: lookup, home: h.ID,
		sheet: &Sheet{
			DB: database, Catalog: svc,
			Kinds:   map[string]Kind{"movie": mv, "tv": show, "music": mu},
			Lookups: map[string]catalog.Lookup{"movie": lookup, "tv": lookup, "music": lookup},
		},
	}
}

func (f *sheetFixture) run(t *testing.T, lines string, apply bool) (SheetResult, error) {
	t.Helper()
	rows, err := ParseSheet(strings.NewReader(sheetHeader + lines))
	assert.NoError(t, err)
	return f.sheet.Import(t.Context(), f.home, rows, apply)
}

func (f *sheetFixture) items(t *testing.T) []catalog.ItemView {
	t.Helper()
	views, err := f.svc.Search(t.Context(), catalog.SearchQuery{})
	assert.NoError(t, err)
	return views
}

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{
		"The Matrix":        "matrix",
		"Monsters, Inc.":    "monsters inc",
		"Simon & Garfunkel": "simon and garfunkel",
		"  007: No Time  ":  "007 no time",
		"WALL·E":            "wall e",
		"A Bug's Life":      "bug s life",
		"Amélie":            "amélie",
		"An":                "an",
		"The":               "the",
	} {
		assert.Equal(t, want, normalize(in), in)
	}
}

func TestSheetPreviewWritesNothing(t *testing.T) {
	f := newSheetFixture(t)
	res, err := f.run(t, "5,movie,Philadelpha,https://tmdb/movie/1,DVD,TRUE,,,,\n", false)
	assert.NoError(t, err)
	assert.Equal(t, 1, res.NewItems)
	assert.Equal(t, 1, res.NewCopies)
	assert.Zero(t, f.items(t))
}

func TestSheetAddsEveryCopyOnce(t *testing.T) {
	f := newSheetFixture(t)
	lines := "5,movie,Philadelpha,https://tmdb/movie/1,DVD,TRUE,,,Steve's,\n" +
		"6,movie,Philadelpha,https://tmdb/movie/1,DVD,TRUE,,,,\n"
	_, err := f.run(t, lines, true)
	assert.NoError(t, err)
	assert.Equal(t, 1, f.lookup.calls)

	items := f.items(t)
	assert.Equal(t, 1, len(items))
	assert.Equal(t, "The Philadelphia Story", items[0].Item.Title)
	assert.Equal(t, int64(1940), *items[0].Item.Year)
	assert.Equal(t, 2, len(items[0].Copies))
	assert.Equal(t, "Steve's", items[0].Copies[0].Notes)
	assert.Equal(t, `{"ripped":true}`, string(items[0].Copies[0].Details))
	_, err = f.svc.ItemByExternalID(t.Context(), "tmdb", "movie/1")
	assert.NoError(t, err)

	// Both copies are there now, so running it again changes nothing.
	res, err := f.run(t, lines, true)
	assert.NoError(t, err)
	assert.Equal(t, 0, res.NewItems)
	assert.Equal(t, 0, res.NewCopies)
	assert.Equal(t, 2, res.HadCopies)
	assert.Equal(t, 2, len(f.items(t)[0].Copies))
}

func TestSheetSeasons(t *testing.T) {
	for _, tt := range []struct {
		name, line string
		want       []string
	}{
		{"whole show", "2,tv,Futurama,https://tmdb/tv/2,DVD,FALSE,,,,\n", []string{
			`{"season":1,"ripped":false}`, `{"season":2,"ripped":false}`, `{"season":3,"ripped":false}`,
		}},
		{"owned seasons", "2,tv,Futurama,https://tmdb/tv/2,DVD,TRUE,,\"1,3\",,\n", []string{
			`{"season":1,"ripped":true}`, `{"season":3,"ripped":true}`,
		}},
		{"partly ripped", "2,tv,Futurama,https://tmdb/tv/2,DVD,PARTIAL,\"1,2\",1-3,,\n", []string{
			`{"season":1,"ripped":true}`, `{"season":2,"ripped":true}`, `{"season":3,"ripped":false}`,
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newSheetFixture(t)
			_, err := f.run(t, tt.line, true)
			assert.NoError(t, err)
			var got []string
			for _, c := range f.items(t)[0].Copies {
				got = append(got, string(c.Details))
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSheetSkipsRowsNeedingAnAnswer(t *testing.T) {
	f := newSheetFixture(t)
	res, err := f.run(t, "5,movie,Philadelpha,https://tmdb/movie/1,DVD,TRUE,,,,which one?\n"+
		"6,movie,Mystery,,DVD,TRUE,,,,\n"+
		"7,other,Workout,https://tmdb/movie/1,DVD,FALSE,,,,\n", true)
	assert.NoError(t, err)
	assert.Equal(t, 3, len(res.Skipped))
	assert.Equal(t, "which one?", res.Skipped[0].Reason)
	assert.Zero(t, f.items(t))
}

func TestSheetReusesHandAddedItem(t *testing.T) {
	f := newSheetFixture(t)
	year := int64(1940)
	item, err := f.svc.CreateItem(t.Context(), catalog.ItemInput{
		Kind: "movie", Title: "The Philadelphia Story", Year: &year,
	}, []catalog.CopyInput{{HouseholdID: f.home, Format: "DVD"}}, nil)
	assert.NoError(t, err)

	res, err := f.run(t, "5,movie,Philadelpha,https://tmdb/movie/1,Blu-ray,TRUE,,,,\n", true)
	assert.NoError(t, err)
	assert.Equal(t, 0, res.NewItems)
	assert.Equal(t, 1, res.NewCopies)
	got, err := f.svc.ItemByExternalID(t.Context(), "tmdb", "movie/1")
	assert.NoError(t, err)
	assert.Equal(t, item.ID, got.ID)
}

func TestSheetAddsAlbums(t *testing.T) {
	f := newSheetFixture(t)
	res, err := f.run(t, "5,music,Hits,https://mb/abc,CD,FALSE,,,,\n"+
		"6,music,Hits,https://mb/abc,Vinyl,FALSE,,,,\n", true)
	assert.NoError(t, err)
	assert.Equal(t, 1, res.NewItems)
	assert.Equal(t, 2, res.NewCopies)
	item, err := f.svc.ItemByExternalID(t.Context(), "musicbrainz", "abc")
	assert.NoError(t, err)
	assert.Equal(t, `{"artist":"Benny Goodman"}`, string(item.Details))
}

func TestSheetReusesHandAddedAlbumByArtist(t *testing.T) {
	for _, tt := range []struct {
		name, artist string
		newItems     int
	}{
		{"same artist", "benny goodman", 0},
		{"another artist", "Peggy Lee", 1},
		{"no artist", "", 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newSheetFixture(t)
			year := int64(1994)
			details, err := json.Marshal(music.Details{Artist: tt.artist})
			assert.NoError(t, err)
			_, err = f.svc.CreateItem(t.Context(), catalog.ItemInput{
				Kind: "music", Title: "Greatest Hits", Year: &year, Details: details,
			}, nil, nil)
			assert.NoError(t, err)

			res, err := f.run(t, "5,music,Hits,https://mb/abc,CD,FALSE,,,,\n", true)
			assert.NoError(t, err)
			assert.Equal(t, tt.newItems, res.NewItems)
		})
	}
}

// busyLookup refuses the first refusals fetches, then answers.
type busyLookup struct {
	linkLookup
	refusals int
}

func (l *busyLookup) Fetch(_ context.Context, ref string) (catalog.Match, error) {
	l.calls++
	if l.calls <= l.refusals {
		return catalog.Match{}, &provider.RateLimitedError{Provider: "musicbrainz", RetryAfter: 3 * time.Second}
	}
	return catalog.Match{Provider: "musicbrainz", ID: ref}, nil
}

func TestSheetWaitsOutABusyProvider(t *testing.T) {
	rows := make([]SheetRow, 6)
	for i := range rows {
		rows[i] = SheetRow{Kind: "music", Link: string(rune('a' + i))}
	}
	for _, tt := range []struct {
		name                    string
		refusals                int
		groups, skipped, called int
	}{
		{"keeps trying", 5, 6, 0, 11},
		{"skips a row that gets no answer", 6, 5, 1, 11},
		{"stops asking after three in a row", 1000, 0, 6, 18},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := &busyLookup{refusals: tt.refusals}
				s := &Sheet{Lookups: map[string]catalog.Lookup{"music": l}}
				groups, skipped, err := s.group(t.Context(), rows)
				assert.NoError(t, err)
				assert.Equal(t, tt.groups, len(groups))
				assert.Equal(t, tt.skipped, len(skipped))
				assert.Equal(t, tt.called, l.calls)
				if tt.skipped > 0 {
					assert.Contains(t, skipped[0].Reason, "import again")
				}
			})
		})
	}
}

func TestSheetWritesNothingOnError(t *testing.T) {
	good := "5,movie,Philadelpha,https://tmdb/movie/1,DVD,TRUE,,,,\n"
	for _, tt := range []struct{ name, line, want string }{
		{"bad link", "6,movie,Nope,https://tmdb/movie/9,DVD,TRUE,,,,\n", `row 6 "Nope"`},
		{"bad format", "6,tv,Futurama,https://tmdb/tv/2,Betamax,TRUE,,1,,\n", `row 6 "Futurama"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newSheetFixture(t)
			_, err := f.run(t, good+tt.line, true)
			assert.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
			assert.Zero(t, f.items(t))
		})
	}
}

func TestParseSheetRejectsBadValues(t *testing.T) {
	for _, tt := range []struct{ name, line, want string }{
		{"ripped", "5,movie,A,x,DVD,maybe,,,,\n", "ripped"},
		{"seasons", "5,tv,A,x,DVD,TRUE,,1-x,,\n", "seasons"},
		{"backwards seasons", "5,tv,A,x,DVD,TRUE,,3-1,,\n", "seasons"},
		{"partial without seasons", "5,tv,A,x,DVD,PARTIAL,,,,\n", "PARTIAL"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseSheet(strings.NewReader(sheetHeader + tt.line))
			assert.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
	_, err := ParseSheet(strings.NewReader("title,format\nA,DVD\n"))
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "no kind column")
}

func TestSheetClearsFulfilledWishes(t *testing.T) {
	f := newSheetFixture(t)
	year := int64(1940)
	item, err := f.svc.CreateItem(t.Context(), catalog.ItemInput{
		Kind: "movie", Title: "The Philadelphia Story", Year: &year,
	}, nil, []catalog.WantInput{{HouseholdID: f.home, Format: "Blu-ray"}, {HouseholdID: f.home, Format: "4K"}})
	assert.NoError(t, err)

	_, err = f.run(t, "5,movie,Philadelpha,https://tmdb/movie/1,Blu-ray,TRUE,,,,\n", true)
	assert.NoError(t, err)
	view, err := f.svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)
	assert.Equal(t, 1, len(view.Wants))
	assert.Equal(t, "4K", view.Wants[0].Format)
}
