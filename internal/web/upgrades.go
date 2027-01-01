package web

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/belak/magpie/internal/catalog"
)

// upgradeCandidate is an upgrade's row. It's suggested unless it's wanted or
// dismissed.
type upgradeCandidate struct {
	catalog.UpgradeSuggestion
	Meta     string
	Formats  []string // to choose from
	Reviewed bool     // focus Review, whose form just closed
	Focus    bool     // focus the row's main action
}

func (s *server) newUpgradeCandidate(u catalog.UpgradeSuggestion) upgradeCandidate {
	c := upgradeCandidate{UpgradeSuggestion: u, Meta: s.itemMeta(u.Item)}
	if kind, ok := s.cfg.Kinds.Get(u.Item.Kind); ok {
		c.Formats = kind.Formats()
	}
	return c
}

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
	owned := "You own " + strings.Join(c.Owned, ", ")
	if c.Season > 0 {
		return "Season " + strconv.Itoa(c.Season) + " · " + owned
	}
	return owned
}

const upgradeChangedNotice = "That upgrade is no longer suggested."

type upgradeDraft struct {
	Format string
	Note   string
	Errors formErrors
}

func (s *server) upgradesPage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	upgrades, err := s.catalog(r).Upgrades(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	done := catalog.Upgrade{ItemID: parseID(q.Get("done")), Season: int(parseID(q.Get("season")))}
	var candidates []upgradeCandidate
	for _, u := range upgrades {
		if c := s.newUpgradeCandidate(u); c.Open() || c.upgrade() == done {
			candidates = append(candidates, c)
		}
	}
	notice := ""
	if q.Has("changed") {
		notice = upgradeChangedNotice
	}
	s.render(w, r, http.StatusOK, s.page(r, "Find upgrades", upgradeList(candidates, notice)))
}

// loadUpgrade finds the candidate a request names by item and season,
// responding itself if there isn't one.
func (s *server) loadUpgrade(w http.ResponseWriter, r *http.Request) (upgradeCandidate, bool) {
	w.Header().Set("Vary", "HX-Request, HX-History-Restore-Request")
	d, ok := s.loadMemberItem(w, r)
	if !ok {
		return upgradeCandidate{}, false
	}
	season := 0
	if raw := r.URL.Query().Get("season"); raw != "" {
		var err error
		season, err = strconv.Atoi(raw)
		if err != nil || season < 1 {
			http.NotFound(w, r)
			return upgradeCandidate{}, false
		}
	}
	u, err := s.catalog(r).UpgradeSuggestion(r.Context(), catalog.Upgrade{ItemID: d.View.Item.ID, Season: season})
	if errors.Is(err, catalog.ErrNotSuggested) {
		gone := s.newUpgradeCandidate(catalog.UpgradeSuggestion{Item: d.View.Item, Season: season})
		row := gone.row()
		row.Text, row.Status, row.Focus = "", "No longer suggested", true
		s.respondRow(w, r, toolRowView(row), "/upgrades?changed=1")
		return upgradeCandidate{}, false
	}
	if err != nil {
		s.fail(w, r, err)
		return upgradeCandidate{}, false
	}
	return s.newUpgradeCandidate(u), true
}

// respondUpgrade shows a candidate's row after something happened to it.
func (s *server) respondUpgrade(w http.ResponseWriter, r *http.Request, c upgradeCandidate) {
	s.respondRow(w, r, upgradeRow(c), c.listURL())
}

func (s *server) reviewUpgrade(w http.ResponseWriter, r *http.Request) {
	candidate, ok := s.loadUpgrade(w, r)
	if !ok {
		return
	}
	if !candidate.Open() {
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

	draft := upgradeDraft{Format: r.PostFormValue("want_format"), Note: r.PostFormValue("want_note")}
	_, err := s.catalog(r).WishForUpgrade(r.Context(), candidate.upgrade(), draft.Format, draft.Note)
	if errors.Is(err, catalog.ErrNotSuggested) {
		// It changed since it was loaded, so show what it is now.
		if candidate, ok = s.loadUpgrade(w, r); ok {
			candidate.Focus = true
			s.respondUpgrade(w, r, candidate)
		}
		return
	}
	if err != nil {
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
	candidate, ok := s.loadUpgrade(w, r)
	if !ok {
		return
	}
	candidate.Dismissed = r.PostFormValue("dismissed") != ""
	change := s.catalog(r).RestoreUpgrade
	if candidate.Dismissed {
		change = s.catalog(r).DismissUpgrade
	}
	if err := change(r.Context(), candidate.Item.ID, candidate.Season); err != nil {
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
