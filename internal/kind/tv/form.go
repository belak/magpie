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
	if s == "" {
		return 0, rangeError("pick a season")
	}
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
	return strings.ReplaceAll(catalog.SeasonRanges(seasons), "S", "")
}

func (*Kind) DetailsFields(raw json.RawMessage, submitted url.Values, errMsg string) templ.Component {
	if submitted != nil {
		return detailsFields(submitted.Get("season_count"), errMsg)
	}
	seasons := decodeDetails(raw).Seasons
	count := ""
	if len(seasons) > 0 {
		count = strconv.Itoa(slices.Max(seasons))
	}
	return detailsFields(count, errMsg)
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

func (*Kind) CopyFields(_ catalog.Item, raw json.RawMessage, invalid url.Values, errMsg string) templ.Component {
	if invalid != nil {
		return copyFields(invalid.Get("season"), invalid.Get("ripped") != "", errMsg)
	}
	d := decodeCopy(raw)
	season := ""
	if d.Season > 0 {
		season = strconv.Itoa(d.Season)
	}
	return copyFields(season, d.Ripped, errMsg)
}

func (*Kind) ParseCopy(_ catalog.Item, form url.Values) (json.RawMessage, error) {
	season, err := parseSeason(form.Get("season"))
	if err != nil {
		return nil, err
	}
	return json.Marshal(CopyDetails{Season: season, Ripped: form.Get("ripped") != ""})
}

func (*Kind) WantFields(_ catalog.Item, raw json.RawMessage, invalid url.Values, errMsg string) templ.Component {
	if invalid != nil {
		return wantFields(invalid.Get("want_seasons"), errMsg)
	}
	seasons := ""
	if n := decodeWant(raw).Season; n > 0 {
		seasons = strconv.Itoa(n)
	}
	return wantFields(seasons, errMsg)
}

// ParseWants reads one season, or the whole show when blank. Each
// wishlist entry is a single season.
func (*Kind) ParseWants(_ catalog.Item, form url.Values) ([]json.RawMessage, error) {
	raw := strings.TrimSpace(form.Get("want_seasons"))
	if raw == "" {
		return []json.RawMessage{json.RawMessage(`{}`)}, nil
	}
	if strings.ContainsAny(raw, ",-") {
		return nil, rangeError("one season per entry")
	}
	n, err := parseSeason(raw)
	if err != nil {
		return nil, err
	}
	out, err := json.Marshal(WantDetails{Season: n})
	if err != nil {
		return nil, err
	}
	return []json.RawMessage{out}, nil
}
