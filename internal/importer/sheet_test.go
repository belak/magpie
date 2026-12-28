package importer

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/movie"
	"github.com/belak/magpie/internal/kind/tv"
	"github.com/belak/magpie/internal/store/storetest"
)

// linkLookup fetches matches by link.
type linkLookup struct {
	fakeLookup
	matches map[string]catalog.Match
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
	database := storetest.Open(t)
	mv, show := movie.New(), tv.New()
	svc := catalog.NewService(database, catalog.NewRegistry(mv, show))
	h, err := svc.CreateHousehold(t.Context(), "Home")
	assert.NoError(t, err)
	return &sheetFixture{
		svc: svc, lookup: lookup, home: h.ID,
		sheet: &Sheet{
			DB: database, Catalog: svc,
			Kinds:   map[string]Kind{"movie": mv, "tv": show},
			Lookups: map[string]catalog.Lookup{"movie": lookup, "tv": lookup},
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
		"7,music,Gold,https://mb/1,CD,FALSE,,,,\n", true)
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
