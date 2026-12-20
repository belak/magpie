package importer

import (
	"net/url"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
)

func year(y int64) *int64 { return &y }

func TestParseMovies(t *testing.T) {
	lines, dropped := Parse("Year\tTitle\tFormat\n"+
		"2009\t9\tBlu-ray\n"+
		"\tBlank Year Column\n"+
		"1999, The Matrix\n"+
		"2001, Monsters, Inc.\n"+
		"\n"+
		"2010\t\n"+
		"Just a Title\n"+
		"Monsters, Inc.\n"+
		"Title Column\tDVD\n", false)
	assert.Equal(t, []Line{
		{Year: year(2009), Title: "9"},
		{Title: "Blank Year Column"},
		{Year: year(1999), Title: "The Matrix"},
		{Year: year(2001), Title: "Monsters, Inc."},
		{Title: "Just a Title"},
		{Title: "Monsters, Inc."},
		{Title: "Title Column"},
	}, lines)
	// The 2010 line has no title. The header isn't counted.
	assert.Equal(t, 1, dropped)
}

func TestParseTitlesOnly(t *testing.T) {
	lines, dropped := Parse("Title\nAnastasia\nHome Alone 2\n", false)
	assert.Equal(t, []Line{{Title: "Anastasia"}, {Title: "Home Alone 2"}}, lines)
	assert.Equal(t, 0, dropped)
}

func TestParseMusic(t *testing.T) {
	lines, dropped := Parse("Year\tArtist\tTitle\n"+
		"1997\tAndrea Bocelli\tRomanza\n"+
		"1963, Alvin and the Chipmunks, Merry Christmas, From the Chipmunks\n"+
		"Aretha Franklin\tThis Christmas\n"+
		"Simon & Garfunkel, Bookends\n"+
		"1999\tOnly a Title\n"+
		"Bare Title\n", true)
	assert.Equal(t, []Line{
		{Year: year(1997), Artist: "Andrea Bocelli", Title: "Romanza"},
		{Year: year(1963), Artist: "Alvin and the Chipmunks", Title: "Merry Christmas, From the Chipmunks"},
		{Artist: "Aretha Franklin", Title: "This Christmas"},
		{Artist: "Simon & Garfunkel", Title: "Bookends"},
		{Year: year(1999), Title: "Only a Title"},
		{Title: "Bare Title"},
	}, lines)
	assert.Equal(t, 0, dropped)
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

func TestDedupKey(t *testing.T) {
	assert.Equal(t, dedupKey(Line{Year: year(1999), Title: "The Matrix"}), dedupKey(Line{Year: year(1999), Title: "matrix"}))
	assert.NotEqual(t, dedupKey(Line{Year: year(1999), Title: "Matrix"}), dedupKey(Line{Year: year(2003), Title: "Matrix"}))
	assert.NotEqual(t, dedupKey(Line{Title: "Matrix"}), dedupKey(Line{Year: year(1999), Title: "Matrix"}))
}

func match(id, title, year, artist string) catalog.Match {
	return catalog.Match{Provider: "tmdb", ID: id, Title: title,
		Values: url.Values{"title": {title}, "year": {year}, "artist": {artist}}}
}

func TestDecide(t *testing.T) {
	firm := match("1", "The Firm", "1993", "")
	firm2009 := match("2", "The Firm", "2009", "")
	other := match("3", "The Firm Returns", "1993", "")
	cases := []struct {
		name    string
		line    Line
		matches []catalog.Match
		want    string // match ID, or "" for review
		reason  string
	}{
		{"exact", Line{Year: year(1993), Title: "Firm"}, []catalog.Match{other, firm, firm2009}, "1", ""},
		{"a year off", Line{Year: year(1994), Title: "The Firm"}, []catalog.Match{firm, firm2009}, "1", ""},
		{"too far", Line{Year: year(1996), Title: "The Firm"}, []catalog.Match{firm, firm2009}, "", "Sheet says 1996, TMDB has 1993."},
		{"no results", Line{Year: year(1993), Title: "The Firm"}, nil, "", "No results on TMDB."},
		{"no title match", Line{Year: year(1993), Title: "Firm Up"}, []catalog.Match{firm}, "", "No result on TMDB has this title."},
		{"no year, one result", Line{Title: "The Firm"}, []catalog.Match{other, firm}, "1", ""},
		{"no year, prefix only", Line{Title: "Die Hard 2: Die Harder"}, []catalog.Match{match("5", "Die Harder", "1995", "")}, "", "No result on TMDB has exactly this title, and there's no year to check a close one."},
		{"no year, result without one", Line{Title: "Dr. Dolittle"}, []catalog.Match{match("6", "Dr. Dolittle", "", "")}, "", "The only result on TMDB with this title has no year. Add by hand to check it."},
		{"no year, several", Line{Title: "The Firm"}, []catalog.Match{firm, firm2009}, "", "2 results on TMDB have this title. Add by hand to pick one."},
		{"several", Line{Year: year(1993), Title: "The Firm"}, []catalog.Match{firm, match("4", "Firm", "1992", "")}, "", "2 results on TMDB have this title and year."},
		{"artist must match", Line{Year: year(1993), Artist: "Someone", Title: "The Firm"}, []catalog.Match{firm}, "", "No result on TMDB has this title."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, reason := decide(c.line, c.matches, "TMDB")
			if c.want == "" {
				assert.Zero(t, got)
				assert.Equal(t, c.reason, reason)
				return
			}
			assert.NotZero(t, got)
			assert.Equal(t, c.want, got.ID)
		})
	}
}

func TestSortByYear(t *testing.T) {
	ms := []catalog.Match{match("a", "x", "2001", ""), match("b", "x", "", ""), match("c", "x", "1998", ""), match("d", "x", "1999", "")}
	ids := func(ms []catalog.Match) (out []string) {
		for _, m := range ms {
			out = append(out, m.ID)
		}
		return out
	}
	assert.Equal(t, []string{"d", "c", "a", "b"}, ids(SortByYear(ms, year(1999))))
	assert.Equal(t, []string{"a", "b", "c", "d"}, ids(SortByYear(ms, nil)))
}

func TestSameTitleWithPrefix(t *testing.T) {
	cases := []struct {
		line, provider string
		same           bool
	}{
		{"007: No Time to Die", "No Time to Die", true},
		{"Harry Potter 1: The Sorcerer's Stone", "Harry Potter and the Sorcerer's Stone", true},
		{"Harry Potter 7: The Deathly Hallows, Part 1", "Harry Potter and the Deathly Hallows: Part 1", true},
		{"Star Trek 1: The Motion Picture", "Star Trek: The Motion Picture", true},
		{"Star Trek 2: The Wrath of Khan", "Star Trek II: The Wrath of Khan", true},
		{"Star Trek TNG 1: Generations", "Star Trek Generations", true},
		{"Star Trek Reboot 2: Into Darkness", "Star Trek Into Darkness", true},
		{"Star Wars: The Empire Strikes Back", "The Empire Strikes Back", true},
		// The ending has to be whole words.
		{"Thor: Ragnarok", "Ragnaroknroll", false},
		{"Star Trek Reboot 1", "Star Trek", false},
		{"Star Wars: A New Hope", "Star Wars", false},
	}
	for _, c := range cases {
		got := sameTitle(Line{Title: c.line}, match("1", c.provider, "2000", ""))
		assert.Equal(t, c.same, got, "%q vs %q", c.line, c.provider)
	}
}
