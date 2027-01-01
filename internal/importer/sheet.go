// Package importer adds a reviewed spreadsheet to the catalog.
package importer

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/provider"
	"github.com/belak/magpie/internal/store/db"
)

const (
	// fetchAttempts is how often a link is tried before its row is skipped.
	fetchAttempts = 6
	// maxUnanswered is how many rows in a row can go unanswered before a
	// kind's provider is left alone.
	maxUnanswered = 3
)

// Kind is what the importer needs from a kind to turn a row into an item
// and copies: the same parsing the site's forms use.
type Kind interface {
	ParseDetails(form url.Values) (json.RawMessage, error)
	ParseCopy(item catalog.Item, form url.Values) (json.RawMessage, error)
}

// SheetRow is one reviewed spreadsheet row: a copy, or one per season for
// a show.
type SheetRow struct {
	Row      string // where it is in the sheet, for messages
	Kind     string
	Title    string // as the sheet has it; the saved title is the provider's
	Link     string
	Format   string
	Notes    string
	FollowUp string // a question still to answer; the row is skipped
	Seasons  []int  // seasons owned; empty for every season there is
	Ripped   bool
	// RippedSeasons are the ones ripped when only some are, else nil.
	RippedSeasons []int
}

func (r SheetRow) String() string { return fmt.Sprintf("row %s %q", r.Row, r.Title) }

func (r SheetRow) ripped(season int) bool {
	return r.Ripped || slices.Contains(r.RippedSeasons, season)
}

// ParseSheet reads a CSV with a header row. It needs kind, title, link,
// format, and ripped columns; row, notes, seasons, ripped_seasons, and
// follow_up are optional, and others are ignored.
func ParseSheet(r io.Reader) ([]SheetRow, error) {
	records, err := csv.NewReader(r).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("read sheet: %w", err)
	}
	if len(records) == 0 {
		return nil, errors.New("the sheet is empty")
	}
	columns := map[string]int{}
	for i, name := range records[0] {
		columns[strings.TrimPrefix(name, "\ufeff")] = i
	}
	for _, name := range []string{"kind", "title", "link", "format", "ripped"} {
		if _, ok := columns[name]; !ok {
			return nil, fmt.Errorf("the sheet has no %s column", name)
		}
	}
	rows := make([]SheetRow, 0, len(records)-1)
	for i, record := range records[1:] {
		get := func(name string) string {
			if at, ok := columns[name]; ok {
				return strings.TrimSpace(record[at])
			}
			return ""
		}
		row := SheetRow{
			Row: get("row"), Kind: get("kind"), Title: get("title"), Link: get("link"),
			Format: get("format"), Notes: get("notes"), FollowUp: get("follow_up"),
		}
		if row.Row == "" {
			row.Row = strconv.Itoa(i + 2)
		}
		if row.Seasons, err = parseSeasons(get("seasons")); err != nil {
			return nil, fmt.Errorf("%s: seasons: %w", row, err)
		}
		switch ripped := strings.ToUpper(get("ripped")); ripped {
		case "TRUE":
			row.Ripped = true
		case "FALSE", "":
		case "PARTIAL":
			if row.RippedSeasons, err = parseSeasons(get("ripped_seasons")); err != nil {
				return nil, fmt.Errorf("%s: ripped_seasons: %w", row, err)
			}
			if len(row.RippedSeasons) == 0 && row.FollowUp == "" {
				return nil, fmt.Errorf("%s: PARTIAL needs ripped_seasons", row)
			}
		default:
			return nil, fmt.Errorf("%s: ripped is %q, not TRUE, FALSE, or PARTIAL", row, ripped)
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// parseSeasons reads "1,5-13" as the seasons it covers.
func parseSeasons(s string) ([]int, error) {
	var out []int
	if s == "" {
		return nil, nil
	}
	for part := range strings.SplitSeq(s, ",") {
		first, last, ok := strings.Cut(strings.TrimSpace(part), "-")
		if !ok {
			last = first
		}
		from, err := strconv.Atoi(first)
		if err != nil {
			return nil, fmt.Errorf("%q isn't a season or range", part)
		}
		to, err := strconv.Atoi(last)
		if err != nil || from < 1 || to < from || to > 200 {
			return nil, fmt.Errorf("%q isn't a season or range", part)
		}
		for n := from; n <= to; n++ {
			out = append(out, n)
		}
	}
	return out, nil
}

// Sheet adds reviewed spreadsheet rows to the catalog.
type Sheet struct {
	DB      *sql.DB
	Catalog *catalog.Service
	Kinds   map[string]Kind
	Lookups map[string]catalog.Lookup
}

// SheetTitle is a title an import adds copies to.
type SheetTitle struct {
	Kind   string
	Title  string
	Year   string
	New    bool // not in the collection before
	Copies int  // copies added
}

// SheetSkip is a row that wasn't imported, and why.
type SheetSkip struct {
	Row    SheetRow
	Reason string
}

// SheetResult is what an import did, or would do for a preview.
type SheetResult struct {
	Titles    []SheetTitle // titles gaining copies, in sheet order
	Skipped   []SheetSkip
	NewItems  int
	NewCopies int
	HadCopies int // already in the collection
}

// sheetGroup is every row for one title.
type sheetGroup struct {
	kind  string
	match catalog.Match
	rows  []SheetRow
}

// Import adds each row's copies to the collection, creating titles that
// aren't in it. Every row must be of its kind. Copies it already has, by
// format and season, count toward the sheet's, so importing again only adds what's
// missing. Rows whose provider doesn't answer are skipped, to import again
// later. Any error leaves the catalog as it was, and so does a preview,
// with apply false.
func (s *Sheet) Import(ctx context.Context, collectionID int64, rows []SheetRow, apply bool) (SheetResult, error) {
	var res SheetResult
	collection, err := s.Catalog.Collection(ctx, collectionID)
	if err != nil {
		return res, fmt.Errorf("collection %d: %w", collectionID, err)
	}
	if err := checkKinds(collection, rows); err != nil {
		return res, err
	}
	// Fetch everything first, so the transaction doesn't wait on a provider.
	groups, skipped, err := s.group(ctx, rows)
	if err != nil {
		return res, err
	}
	res.Skipped = skipped

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return res, fmt.Errorf("begin sheet import: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	svc := s.Catalog.WithTx(tx)
	byTitle, err := titleIndex(ctx, svc, collectionID)
	if err != nil {
		return res, err
	}
	for _, g := range groups {
		if err := s.addGroup(ctx, tx, svc, byTitle, collectionID, g, &res); err != nil {
			return SheetResult{}, err
		}
	}
	if !apply {
		return res, nil
	}
	if err := tx.Commit(); err != nil {
		return SheetResult{}, fmt.Errorf("commit sheet import: %w", err)
	}
	return res, nil
}

// checkKinds refuses rows of any kind but the collection's.
func checkKinds(c catalog.Collection, rows []SheetRow) error {
	var others []string
	for _, row := range rows {
		if row.Kind != c.Kind {
			others = append(others, cmp.Or(row.Kind, "(blank)"))
		}
	}
	if len(others) == 0 {
		return nil
	}
	slices.Sort(others)
	return fmt.Errorf("%s holds only %s rows, and this sheet also has: %s. Split it by kind.", //nolint:staticcheck // shown to a person as is
		c.Name, c.Kind, strings.Join(slices.Compact(others), ", "))
}

// group fetches each row's match and collects the rows by title. It
// reports every bad link at once.
func (s *Sheet) group(ctx context.Context, rows []SheetRow) ([]*sheetGroup, []SheetSkip, error) {
	var (
		groups  []*sheetGroup
		skipped []SheetSkip
		problem error
	)
	byLink := map[string]*sheetGroup{}
	unanswered := map[string]int{} // rows in a row, by kind
	for _, row := range rows {
		lookup, ok := s.Lookups[row.Kind]
		switch {
		case row.FollowUp != "":
			skipped = append(skipped, SheetSkip{row, row.FollowUp})
			continue
		case !ok:
			skipped = append(skipped, SheetSkip{row, fmt.Sprintf("can't import kind %q", row.Kind)})
			continue
		case row.Link == "":
			skipped = append(skipped, SheetSkip{row, "no link"})
			continue
		}
		g, ok := byLink[row.Link]
		if !ok {
			if unanswered[row.Kind] >= maxUnanswered {
				skipped = append(skipped, SheetSkip{row, "not looked up, since the ones before got no answer; import again later"})
				continue
			}
			m, err := fetch(ctx, lookup, row.Link)
			if ctx.Err() != nil {
				return nil, nil, ctx.Err()
			}
			if badLink(err) {
				problem = errors.Join(problem, fmt.Errorf("%s: %s: %w", row, row.Link, err))
				continue
			}
			if err != nil {
				unanswered[row.Kind]++
				skipped = append(skipped, SheetSkip{row, fmt.Sprintf("no answer; import again later: %v", err)})
				continue
			}
			unanswered[row.Kind] = 0
			g = &sheetGroup{kind: row.Kind, match: m}
			byLink[row.Link] = g
			groups = append(groups, g)
		}
		g.rows = append(g.rows, row)
	}
	return groups, skipped, problem
}

// badLink reports whether err is an answer: the link leads nowhere.
func badLink(err error) bool {
	return errors.Is(err, catalog.ErrNotFound) || errors.Is(err, catalog.ErrWrongRef)
}

// fetch gets a match, trying again when the provider fails rather than
// answers.
func fetch(ctx context.Context, l catalog.Lookup, link string) (catalog.Match, error) {
	for attempt := 1; ; attempt++ {
		m, err := l.Fetch(ctx, link)
		if err == nil || badLink(err) || attempt == fetchAttempts {
			return m, err
		}
		wait := time.Duration(attempt) * 2 * time.Second
		var limited *provider.RateLimitedError
		if errors.As(err, &limited) {
			wait = max(wait, min(limited.RetryAfter, time.Minute))
		}
		if !sleep(ctx, wait) {
			return catalog.Match{}, ctx.Err()
		}
	}
}

// sleep waits for d; it reports false when ctx is done first.
func sleep(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// normalize reduces a title or artist for comparison: lowercase, "&" as
// "and", no leading article, and only letters and digits, single-spaced.
func normalize(s string) string {
	s = strings.ReplaceAll(s, "&", " and ")
	s = strings.ToLower(catalog.SortTitle(s))
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}), " ")
}

func titleKey(kind, title, year, artist string) string {
	return strings.Join([]string{kind, normalize(title), year, normalize(artist)}, "|")
}

// titleIndex finds a collection's items by kind, title, year, and any artist, to spot
// ones added by hand without a match.
func titleIndex(ctx context.Context, svc *catalog.Service, collectionID int64) (map[string]catalog.Item, error) {
	views, err := svc.Search(ctx, catalog.SearchQuery{CollectionID: collectionID})
	if err != nil {
		return nil, err
	}
	index := make(map[string]catalog.Item, len(views))
	for _, v := range views {
		if v.Item.Year == nil {
			continue
		}
		var d struct {
			Artist string `json:"artist"`
		}
		_ = json.Unmarshal(v.Item.Details, &d)
		year := strconv.FormatInt(*v.Item.Year, 10)
		index[titleKey(v.Item.Kind, v.Item.Title, year, d.Artist)] = v.Item
	}
	return index, nil
}

// addGroup adds one title's missing copies, and the title if it's new.
func (s *Sheet) addGroup(ctx context.Context, tx *sql.Tx, svc *catalog.Service, byTitle map[string]catalog.Item, collectionID int64, g *sheetGroup, res *SheetResult) error {
	kind, ok := s.Kinds[g.kind]
	if !ok {
		return fmt.Errorf("import kind %q has no form", g.kind)
	}
	title, year := g.match.Values.Get("title"), g.match.Values.Get("year")
	item, found, err := findItem(ctx, tx, svc, byTitle, collectionID, g)
	if err != nil {
		return fmt.Errorf("%s: %w", g.rows[0], err)
	}
	have := map[string]int{}
	if found {
		view, err := svc.GetItem(ctx, item.ID)
		if err != nil {
			return fmt.Errorf("%s: %w", g.rows[0], err)
		}
		for _, c := range view.Copies {
			have[copyKey(c.Format, c.Details)]++
		}
	} else {
		in, err := itemInput(kind, collectionID, g)
		if err != nil {
			return fmt.Errorf("%s: %w", g.rows[0], err)
		}
		if item, err = svc.CreateItem(ctx, in, nil, nil); err != nil {
			return fmt.Errorf("%s: %w", g.rows[0], err)
		}
		res.NewItems++
	}

	added := 0
	for _, row := range g.rows {
		copies, err := rowCopies(kind, item, g.match, row)
		if err != nil {
			return fmt.Errorf("%s: %w", row, err)
		}
		for _, c := range copies {
			if key := copyKey(c.Format, c.Details); have[key] > 0 {
				have[key]--
				res.HadCopies++
				continue
			}
			if _, err := svc.AddCopy(ctx, item.ID, c); err != nil {
				return fmt.Errorf("%s: %w", row, err)
			}
			added++
		}
	}
	res.NewCopies += added
	if added > 0 || !found {
		res.Titles = append(res.Titles, SheetTitle{
			Kind: g.kind, Title: title, Year: year, New: !found, Copies: added,
		})
	}
	return nil
}

// findItem finds the collection's item holding g's match, or one added by
// hand with the same title, year, and any artist, which then takes the match.
func findItem(ctx context.Context, tx *sql.Tx, svc *catalog.Service, byTitle map[string]catalog.Item, collectionID int64, g *sheetGroup) (catalog.Item, bool, error) {
	item, err := svc.ItemByExternalID(ctx, collectionID, g.match.Provider, g.match.ID)
	if err == nil || !errors.Is(err, catalog.ErrNotFound) {
		return item, err == nil, err
	}
	v := g.match.Values
	item, ok := byTitle[titleKey(g.kind, v.Get("title"), v.Get("year"), v.Get("artist"))]
	if !ok {
		return catalog.Item{}, false, nil
	}
	refs, err := svc.ExternalRefs(ctx, item.ID)
	if err != nil || len(refs) > 0 {
		return catalog.Item{}, false, err // A namesake with its own match.
	}
	err = db.New(tx).AddExternalID(ctx, db.AddExternalIDParams{
		ItemID: item.ID, CollectionID: collectionID, Provider: g.match.Provider, ExternalID: g.match.ID,
	})
	if err != nil {
		return catalog.Item{}, false, fmt.Errorf("add external id: %w", err)
	}
	return item, true, nil
}

func itemInput(kind Kind, collectionID int64, g *sheetGroup) (catalog.ItemInput, error) {
	details, err := kind.ParseDetails(g.match.Values)
	if err != nil {
		return catalog.ItemInput{}, err
	}
	in := catalog.ItemInput{
		CollectionID: collectionID, Title: g.match.Values.Get("title"), Details: details,
		External: &catalog.ExternalRef{Provider: g.match.Provider, ID: g.match.ID},
	}
	if y, err := strconv.ParseInt(g.match.Values.Get("year"), 10, 64); err == nil {
		in.Year = &y
	}
	return in, nil
}

// rowCopies is the copies a row stands for: one, or one per season.
func rowCopies(kind Kind, item catalog.Item, m catalog.Match, row SheetRow) ([]catalog.CopyInput, error) {
	seasons := []int{0}
	if row.Kind == "tv" {
		seasons = row.Seasons
		if len(seasons) == 0 {
			count, err := strconv.Atoi(m.Values.Get("season_count"))
			if err != nil || count < 1 {
				return nil, errors.New("the provider lists no seasons; fill in the seasons column")
			}
			for n := range count {
				seasons = append(seasons, n+1)
			}
		}
	}
	copies := make([]catalog.CopyInput, 0, len(seasons))
	for _, n := range seasons {
		form := url.Values{}
		if n > 0 {
			form.Set("season", strconv.Itoa(n))
		}
		if row.ripped(n) {
			form.Set("ripped", "on")
		}
		details, err := kind.ParseCopy(item, form)
		if err != nil {
			return nil, err
		}
		copies = append(copies, catalog.CopyInput{
			Format: row.Format, Notes: row.Notes, Details: details,
		})
	}
	return copies, nil
}

// copyKey tells copies of a title apart by format and season.
func copyKey(format string, details json.RawMessage) string {
	var d struct {
		Season int `json:"season"`
	}
	_ = json.Unmarshal(details, &d)
	return fmt.Sprintf("%s|%d", format, d.Season)
}
