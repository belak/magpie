package tv

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/belak/magpie/internal/catalog"
)

//go:generate templ generate

// maxSeason bounds season numbers so a typo can't build a huge list.
const maxSeason = 500

// ParseRanges reads season numbers like "1-3, 5" (an "S" prefix is
// allowed) and returns them sorted without duplicates.
func ParseRanges(input string) ([]int, error) {
	seasons := []int{}
	for part := range strings.SplitSeq(input, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		lo, hi, isRange := strings.Cut(part, "-")
		start, err := parseSeason(lo)
		if err != nil {
			return nil, err
		}
		end := start
		if isRange {
			if end, err = parseSeason(hi); err != nil {
				return nil, err
			}
		}
		if end < start {
			return nil, rangeError("%q runs backwards", part)
		}
		for n := start; n <= end; n++ {
			seasons = append(seasons, n)
		}
	}
	slices.Sort(seasons)
	return slices.Compact(seasons), nil
}

func parseSeason(s string) (int, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "S"), "s")
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > maxSeason {
		return 0, rangeError("%q isn't a season number", s)
	}
	return n, nil
}

func rangeError(format string, args ...any) error {
	return &catalog.ValidationError{Field: "details", Message: fmt.Sprintf(format, args...)}
}

// FormRanges formats seasons for a form input: "1-3, 5-6".
func FormRanges(seasons []int) string {
	return strings.ReplaceAll(Ranges(seasons), "S", "")
}

func (*Kind) DetailsFields(raw json.RawMessage) templ.Component {
	seasons := decodeDetails(raw).Seasons
	count := ""
	if len(seasons) > 0 {
		count = strconv.Itoa(slices.Max(seasons))
	}
	return detailsFields(count)
}

func (*Kind) ParseDetails(form url.Values) (json.RawMessage, error) {
	seasons := []int{}
	if raw := strings.TrimSpace(form.Get("season_count")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > maxSeason {
			return nil, &catalog.ValidationError{Field: "details", Message: "the number of seasons isn't valid"}
		}
		for i := 1; i <= n; i++ {
			seasons = append(seasons, i)
		}
	}
	return json.Marshal(Details{Seasons: seasons})
}

func (*Kind) CopyFields(_ catalog.Item, raw json.RawMessage) templ.Component {
	var owned, ripped []int
	for _, s := range decodeCopy(raw).Seasons {
		owned = append(owned, s.Number)
		if s.Ripped {
			ripped = append(ripped, s.Number)
		}
	}
	return copyFields(FormRanges(owned), FormRanges(ripped))
}

func (*Kind) ParseCopy(_ catalog.Item, form url.Values) (json.RawMessage, error) {
	owned, err := ParseRanges(form.Get("seasons"))
	if err != nil {
		return nil, err
	}
	ripped, err := ParseRanges(form.Get("ripped_seasons"))
	if err != nil {
		return nil, err
	}
	d := CopyDetails{Seasons: []CopySeason{}}
	for _, n := range owned {
		d.Seasons = append(d.Seasons, CopySeason{Number: n, Ripped: slices.Contains(ripped, n)})
	}
	return json.Marshal(d)
}

func (*Kind) WantFields(_ catalog.Item, raw json.RawMessage) templ.Component {
	return wantFields(FormRanges(decodeWant(raw).Seasons))
}

func (*Kind) ParseWant(_ catalog.Item, form url.Values) (json.RawMessage, error) {
	seasons, err := ParseRanges(form.Get("want_seasons"))
	if err != nil {
		return nil, err
	}
	return json.Marshal(WantDetails{Seasons: seasons})
}

// ItemExtra shows the season table for one household.
func (*Kind) ItemExtra(view catalog.ItemView, householdID int64) templ.Component {
	var copies []catalog.Copy
	for _, c := range view.Copies {
		if c.HouseholdID == householdID {
			copies = append(copies, c)
		}
	}
	var wants []catalog.Want
	for _, w := range view.Wants {
		if w.HouseholdID == householdID {
			wants = append(wants, w)
		}
	}
	rows := SeasonRows(view.Item, copies, wants)
	if len(rows) == 0 {
		return templ.NopComponent
	}
	return seasonTable(rows)
}
