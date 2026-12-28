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

// upgradeCandidate is an item or season your household only has in formats
// worth upgrading. It's suggested unless it's wanted or dismissed.
type upgradeCandidate struct {
	Item      catalog.Item
	Meta      string
	Season    int
	Owned     string
	Formats   []string
	Suggested string
	Wanted    bool
	Dismissed bool
	Reviewed  bool // focus Review, whose form just closed
	Focus     bool // focus the row's main action
}

func (c upgradeCandidate) open() bool { return !c.Wanted && !c.Dismissed }

func (c upgradeCandidate) upgrade() catalog.Upgrade {
	return catalog.Upgrade{ItemID: c.Item.ID, Season: c.Season}
}

func (c upgradeCandidate) rowID() string {
	return fmt.Sprintf("upgrade-%d-%d", c.Item.ID, c.Season)
}

func (c upgradeCandidate) row() toolRow {
	row := toolRow{ID: c.rowID(), Item: c.Item, Meta: c.Meta, Text: c.copyText() + " · Suggested: " + c.Suggested}
	switch {
	case c.Wanted:
		row.Status, row.Focus = "Wishlisted", c.Focus
	case c.Dismissed:
		row.Status = "Dismissed"
	}
	return row
}

func (c upgradeCandidate) context() string {
	if c.Season > 0 {
		return c.Item.Title + ", season " + strconv.Itoa(c.Season)
	}
	return c.Item.Title
}

// path is the review form, or an action at suffix.
func (c upgradeCandidate) path(suffix string) string {
	path := "/upgrades/" + strconv.FormatInt(c.Item.ID, 10) + suffix
	if c.Season > 0 {
		path += "?season=" + strconv.Itoa(c.Season)
	}
	return path
}

// listURL is the list, keeping the candidate's row whatever became of it.
func (c upgradeCandidate) listURL() string {
	q := url.Values{"done": {strconv.FormatInt(c.Item.ID, 10)}}
	if c.Season > 0 {
		q.Set("season", strconv.Itoa(c.Season))
	}
	return "/upgrades?" + q.Encode() + "#" + c.rowID()
}

func (c upgradeCandidate) copyText() string {
	if c.Season > 0 {
		return "Season " + strconv.Itoa(c.Season) + " · You own " + c.Owned
	}
	return "You own " + c.Owned
}

func betterUpgradeFormat(kind catalog.Kind, format string) bool {
	switch format {
	case "", "Other", "Digital":
		return false
	default:
		return !kind.WorthUpgrading(format)
	}
}

// upgradeCandidates includes the wanted and dismissed ones, which lists leave
// out.
func upgradeCandidates(view catalog.ItemView, kind catalog.Kind, householdID int64, dismissed map[catalog.Upgrade]bool) []upgradeCandidate {
	formats := kind.Formats()
	index := slices.IndexFunc(formats, func(f string) bool {
		return betterUpgradeFormat(kind, f)
	})
	if index < 0 {
		return nil
	}
	groups := householdGroups(view, kind, householdID)
	all := wishesForAll(groups)
	var out []upgradeCandidate
	for _, g := range groups {
		if slices.ContainsFunc(g.Copies, func(c catalog.Copy) bool {
			return betterUpgradeFormat(kind, c.Format)
		}) {
			continue
		}
		var owned []string
		for _, c := range g.Copies {
			if kind.WorthUpgrading(c.Format) && !slices.Contains(owned, c.Format) {
				owned = append(owned, c.Format)
			}
		}
		if len(owned) > 0 {
			out = append(out, upgradeCandidate{
				Item: view.Item, Meta: metaLine(view.Item, kind), Season: g.Season,
				Owned: strings.Join(owned, ", "), Formats: formats, Suggested: formats[index],
				Wanted:    all || len(g.Wants) > 0,
				Dismissed: dismissed[catalog.Upgrade{ItemID: view.Item.ID, Season: g.Season}],
			})
		}
	}
	return out
}

const upgradeChangedNotice = "That upgrade is no longer suggested."

type upgradeDraft struct {
	Format string
	Note   string
	Errors formErrors
}

func (s *server) upgradesPage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	householdID := viewerFrom(r.Context()).Household.ID
	dismissed, err := s.cfg.Catalog.DismissedUpgrades(r.Context(), householdID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	done := catalog.Upgrade{ItemID: parseID(q.Get("done")), Season: int(parseID(q.Get("season")))}
	var candidates []upgradeCandidate
	err = s.eachItem(r, catalog.SearchQuery{HouseholdID: householdID, Show: catalog.ShowUpgrade},
		func(view catalog.ItemView, kind catalog.Kind) {
			for _, c := range upgradeCandidates(view, kind, householdID, dismissed) {
				if c.open() || c.upgrade() == done {
					candidates = append(candidates, c)
				}
			}
		})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	notice := ""
	if q.Has("changed") {
		notice = upgradeChangedNotice
	}
	s.render(w, r, http.StatusOK, s.page(r, "Find upgrades", upgradeList(candidates, notice)))
}

// loadUpgrade finds the candidate a request names by item and season,
// responding itself if there isn't one.
func (s *server) loadUpgrade(w http.ResponseWriter, r *http.Request) (itemPageData, upgradeCandidate, bool) {
	w.Header().Set("Vary", "HX-Request, HX-History-Restore-Request")
	d, ok := s.loadItem(w, r)
	if !ok {
		return itemPageData{}, upgradeCandidate{}, false
	}
	season := 0
	if raw := r.URL.Query().Get("season"); raw != "" {
		var err error
		season, err = strconv.Atoi(raw)
		if err != nil || season < 1 {
			http.NotFound(w, r)
			return itemPageData{}, upgradeCandidate{}, false
		}
	}
	dismissed, err := s.cfg.Catalog.DismissedUpgrades(r.Context(), d.Household.ID)
	if err != nil {
		s.fail(w, r, err)
		return itemPageData{}, upgradeCandidate{}, false
	}
	candidates := upgradeCandidates(d.View, d.Kind, d.Household.ID, dismissed)
	i := slices.IndexFunc(candidates, func(c upgradeCandidate) bool { return c.Season == season })
	if i < 0 {
		gone := upgradeCandidate{Item: d.View.Item, Meta: metaLine(d.View.Item, d.Kind), Season: season}
		row := gone.row()
		row.Text, row.Status, row.Focus = "", "No longer suggested", true
		s.respondRow(w, r, toolRowView(row), "/upgrades?changed=1")
		return itemPageData{}, upgradeCandidate{}, false
	}
	return d, candidates[i], true
}

// respondUpgrade shows a candidate's row after something happened to it.
func (s *server) respondUpgrade(w http.ResponseWriter, r *http.Request, c upgradeCandidate) {
	s.respondRow(w, r, upgradeRow(c), c.listURL())
}

func (s *server) reviewUpgrade(w http.ResponseWriter, r *http.Request) {
	d, candidate, ok := s.loadUpgrade(w, r)
	if !ok {
		return
	}
	if !candidate.open() {
		candidate.Focus = true
		s.respondUpgrade(w, r, candidate)
		return
	}
	if r.Method == http.MethodGet {
		if isFragment(r) && r.URL.Query().Has("close") {
			candidate.Reviewed = true
			s.respondUpgrade(w, r, candidate)
			return
		}
		s.renderUpgradeReview(w, r, candidate, upgradeDraft{Format: candidate.Suggested})
		return
	}

	fields := url.Values{}
	if candidate.Season > 0 {
		fields.Set("want_seasons", strconv.Itoa(candidate.Season))
	}
	details, err := d.Form.ParseWants(d.View.Item, fields)
	if err == nil && len(details) != 1 {
		err = fmt.Errorf("wish for season %d: got %d entries", candidate.Season, len(details))
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	draft := upgradeDraft{Format: r.PostFormValue("want_format"), Note: r.PostFormValue("want_note")}
	if _, err := s.cfg.Catalog.AddWant(r.Context(), d.View.Item.ID, catalog.WantInput{
		HouseholdID: d.Household.ID, Format: draft.Format, Note: draft.Note, Details: details[0],
	}); err != nil {
		if errs, ok := formErrorsFor(err); ok {
			draft.Errors = errs
			s.renderUpgradeReview(w, r, candidate, draft)
			return
		}
		s.fail(w, r, err)
		return
	}
	candidate.Wanted, candidate.Focus = true, true
	s.respondUpgrade(w, r, candidate)
}

// dismissUpgrade stops suggesting an upgrade, or suggests it again for Undo.
func (s *server) dismissUpgrade(w http.ResponseWriter, r *http.Request) {
	d, candidate, ok := s.loadUpgrade(w, r)
	if !ok {
		return
	}
	candidate.Dismissed = r.PostFormValue("dismissed") != ""
	change := s.cfg.Catalog.RestoreUpgrade
	if candidate.Dismissed {
		change = s.cfg.Catalog.DismissUpgrade
	}
	if err := change(r.Context(), d.Household.ID, candidate.Item.ID, candidate.Season); err != nil {
		s.fail(w, r, err)
		return
	}
	candidate.Focus = true
	s.respondUpgrade(w, r, candidate)
}

func (s *server) renderUpgradeReview(w http.ResponseWriter, r *http.Request, candidate upgradeCandidate, draft upgradeDraft) {
	if isFragment(r) {
		s.render(w, r, http.StatusOK, inlineUpgradeReview(candidate, draft))
		return
	}
	status := http.StatusOK
	if len(draft.Errors) > 0 {
		status = http.StatusUnprocessableEntity
	}
	s.render(w, r, status, s.page(r, "Review upgrade", upgradeReview(candidate, draft)))
}
