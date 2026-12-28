package web

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/belak/magpie/internal/catalog"
)

// longShow is the most seasons whose tiles have room for a format.
const longShow = 12

// seasonTile is one season on the setup page, as the viewer's household
// has it.
type seasonTile struct {
	Number   int
	Copies   int
	Formats  []string // of the copies, without repeats or blanks
	Wanted   bool     // by its own wish or one for the whole show
	Selected bool
}

func (t seasonTile) missing() bool { return t.Copies == 0 && !t.Wanted }

// mark is the text under the season's number. In a long show it's only a
// symbol.
func (t seasonTile) mark(long bool) string {
	switch {
	case t.Copies > 0 && long:
		return "✓"
	case t.Copies > 1:
		return strconv.Itoa(t.Copies) + " copies"
	case len(t.Formats) > 0:
		return t.Formats[0]
	case t.Copies > 0:
		return "Owned"
	case t.Wanted && long:
		return "♡"
	case t.Wanted:
		return "Want"
	}
	return ""
}

// label describes the season to screen readers.
func (t seasonTile) label() string {
	parts := []string{"Season " + strconv.Itoa(t.Number)}
	if t.Copies > 1 {
		parts = append(parts, strconv.Itoa(t.Copies)+" copies")
	}
	switch {
	case len(t.Formats) > 0:
		parts = append(parts, strings.Join(t.Formats, " and "))
	case t.Copies == 1:
		parts = append(parts, "owned")
	}
	if t.Wanted {
		parts = append(parts, "wishlisted")
	}
	return strings.Join(parts, ", ")
}

// seasonTiles describes each of a show's seasons for one household. It's
// nil when the show doesn't list its seasons.
func seasonTiles(view catalog.ItemView, kind catalog.Kind, householdID int64) []seasonTile {
	hasSeason := func(g catalog.Group) bool { return g.Season > 0 }
	if !slices.ContainsFunc(kind.Groups(view.Item, nil, nil), hasSeason) {
		return nil
	}
	groups := householdGroups(view, kind, householdID)
	all := wishesForAll(groups)
	var tiles []seasonTile
	for _, g := range groups {
		if !hasSeason(g) {
			continue
		}
		tile := seasonTile{Number: g.Season, Copies: len(g.Copies), Wanted: all || len(g.Wants) > 0}
		for _, c := range g.Copies {
			if c.Format != "" && !slices.Contains(tile.Formats, c.Format) {
				tile.Formats = append(tile.Formats, c.Format)
			}
		}
		tiles = append(tiles, tile)
	}
	return tiles
}

// readSeasons reads the chosen seasons, sorted without repeats.
func readSeasons(form url.Values) []int {
	var seasons []int
	for _, raw := range form["season"] {
		if n, err := strconv.Atoi(raw); err == nil {
			seasons = append(seasons, n)
		}
	}
	slices.Sort(seasons)
	return slices.Compact(seasons)
}

// long reports whether the show has too many seasons for full tiles.
func (d setupData) long() bool { return len(d.Seasons) > longShow }

// anyMissing reports whether there's a season neither owned nor wanted.
func (d setupData) anyMissing() bool { return slices.ContainsFunc(d.Seasons, seasonTile.missing) }

// choose selects seasons and returns the ones the show doesn't have.
func (d *setupData) choose(seasons []int) (unlisted []int) {
	for _, n := range seasons {
		i := slices.IndexFunc(d.Seasons, func(t seasonTile) bool { return t.Number == n })
		if i < 0 {
			unlisted = append(unlisted, n)
			continue
		}
		d.Seasons[i].Selected = true
	}
	return unlisted
}

// selected lists the numbers of the selected seasons.
func (d setupData) selected() []int {
	var seasons []int
	for _, t := range d.Seasons {
		if t.Selected {
			seasons = append(seasons, t.Number)
		}
	}
	return seasons
}

// listSeasons fills in the seasons of a new show from its details.
func (d *setupData) listSeasons() {
	if d.Kind.Seasonal() {
		d.Seasons = seasonTiles(catalog.ItemView{Item: d.provisional()}, d.Kind, d.Household.ID)
	}
}

var errNoCount = &catalog.ValidationError{Field: "details", Message: "Enter the number of seasons."}

// showSeasons shows a new show's seasons without saving it. For one already
// in the catalog, it saves the season count, unless it has one by now.
func (s *server) showSeasons(w http.ResponseWriter, r *http.Request, data setupData) {
	if !data.Kind.Seasonal() {
		http.Error(w, "Only shows have seasons.", http.StatusBadRequest)
		return
	}
	if data.Existing == nil {
		if strings.TrimSpace(data.Title) == "" {
			data.Errors.add(&catalog.ValidationError{Field: "title", Message: "a title is required"})
		}
		status := http.StatusOK
		if len(data.Errors) > 0 {
			status = http.StatusUnprocessableEntity
		}
		s.renderSetup(w, r, status, data)
		return
	}

	item := data.Existing.Item
	if data.Seasons == nil {
		var err error
		item.Details, err = data.Form.ParseDetails(r.PostForm)
		if err == nil && seasonTiles(catalog.ItemView{Item: item}, data.Kind, data.Household.ID) == nil {
			err = errNoCount
		}
		if err == nil {
			_, err = s.cfg.Catalog.UpdateItem(r.Context(), item.ID, catalog.ItemInput{
				Kind: item.Kind, Title: item.Title, SortTitle: item.SortTitle, Year: item.Year,
				Notes: item.Notes, Details: item.Details,
			})
		}
		if err != nil {
			errs, ok := formErrorsFor(err)
			if !ok {
				s.fail(w, r, err)
				return
			}
			data.Errors = errs
			s.renderSetup(w, r, http.StatusUnprocessableEntity, data)
			return
		}
	}
	http.Redirect(w, r, string(data.keepURL(item.ID, readSeasons(r.PostForm))), http.StatusSeeOther)
}

// checkSeasons reports a problem with the seasons chosen in a submitted
// form.
func checkSeasons(chosen, unlisted []int) error {
	switch {
	case len(chosen) == 0:
		return &catalog.ValidationError{Field: "seasons", Message: "Pick a season first."}
	case len(unlisted) > 0:
		return &catalog.ValidationError{
			Field: "seasons", Message: fmt.Sprintf("Season %d isn't one of this show's seasons.", unlisted[0]),
		}
	}
	return nil
}

// copies is what "I own this" adds: one copy, or one for each selected
// season.
func (d setupData) copies() ([]catalog.CopyInput, error) {
	in := catalog.CopyInput{HouseholdID: d.Household.ID, Format: d.Format, Notes: d.Note}
	if !d.Kind.Seasonal() {
		return []catalog.CopyInput{in}, nil
	}
	var out []catalog.CopyInput
	for _, n := range d.selected() {
		var err error
		in.Details, err = d.Form.ParseCopy(catalog.Item{}, url.Values{"season": {strconv.Itoa(n)}})
		if err != nil {
			return nil, err
		}
		out = append(out, in)
	}
	return out, nil
}

// wants is what "Wishlist it" adds: one wish, or one for each selected
// season. Selecting every season wishes for the whole show.
func (d setupData) wants() ([]catalog.WantInput, error) {
	in := catalog.WantInput{HouseholdID: d.Household.ID, Format: d.Format, Note: d.Note}
	if !d.Kind.Seasonal() {
		return []catalog.WantInput{in}, nil
	}
	selected := d.selected()
	seasons := []string{""} // the whole show
	if len(selected) < len(d.Seasons) {
		seasons = nil
		for _, n := range selected {
			seasons = append(seasons, strconv.Itoa(n))
		}
	}
	var out []catalog.WantInput
	for _, n := range seasons {
		parsed, err := d.Form.ParseWants(catalog.Item{}, url.Values{"want_seasons": {n}})
		if err != nil {
			return nil, err
		}
		for _, details := range parsed {
			in.Details = details
			out = append(out, in)
		}
	}
	return out, nil
}

// holdingsText names copies and wishes by format and season: "DVD S3-4".
func (d setupData) holdingsText(rec receipt, copies []catalog.Copy, wants []catalog.Want) string {
	return summaryText(d.Kind.Summary(rec.Saved.Item, copies, wants), false)
}

// savedText says what a save added.
func (d setupData) savedText(rec receipt) string {
	switch {
	case rec.Copy:
		return "Added to your copies: " + d.holdingsText(rec, rec.Saved.Copies, nil) + "."
	case len(rec.Saved.Wants) == 0:
		return "Already on your wishlist."
	}
	return "Added to your wishlist: " + d.holdingsText(rec, nil, rec.Saved.Wants) + "."
}
