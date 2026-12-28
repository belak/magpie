package web

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/a-h/templ"

	"github.com/belak/magpie/internal/catalog"
)

type upgradeCandidate struct {
	Item      catalog.Item
	Meta      string
	Season    int
	Owned     string
	Suggested string
}

func (c upgradeCandidate) path() templ.SafeURL {
	path := "/upgrades/" + strconv.FormatInt(c.Item.ID, 10)
	if c.Season > 0 {
		path += "?season=" + strconv.Itoa(c.Season)
	}
	return templ.SafeURL(path)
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

func upgradeCandidates(view catalog.ItemView, kind catalog.Kind, householdID int64) []upgradeCandidate {
	formats := kind.Formats()
	index := slices.IndexFunc(formats, func(f string) bool {
		return betterUpgradeFormat(kind, f)
	})
	if index < 0 {
		return nil
	}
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
	groups := kind.Groups(view.Item, copies, wants)
	// A whole-item wishlist entry also covers every season.
	if slices.ContainsFunc(groups, func(g catalog.Group) bool {
		return g.Season == 0 && len(g.Wants) > 0
	}) {
		return nil
	}

	var out []upgradeCandidate
	for _, g := range groups {
		if len(g.Wants) > 0 || slices.ContainsFunc(g.Copies, func(c catalog.Copy) bool {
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
				Owned: strings.Join(owned, ", "), Suggested: formats[index],
			})
		}
	}
	return out
}

const (
	upgradeAddedNotice   = "Added to your wishlist."
	upgradeChangedNotice = "That upgrade is no longer suggested."
)

type upgradeListState struct {
	Review templ.SafeURL
	Focus  templ.SafeURL
	Notice string
}

func (s *server) upgradesPage(w http.ResponseWriter, r *http.Request) {
	var state upgradeListState
	switch {
	case r.URL.Query().Has("added"):
		state.Notice = upgradeAddedNotice
	case r.URL.Query().Has("changed"):
		state.Notice = upgradeChangedNotice
	}
	s.renderUpgrades(w, r, state)
}

func (s *server) renderUpgrades(w http.ResponseWriter, r *http.Request, state upgradeListState) {
	household := viewerFrom(r.Context()).Household
	views, err := s.cfg.Catalog.Search(r.Context(), catalog.SearchQuery{
		HouseholdID: household.ID, Show: catalog.ShowUpgrade,
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var candidates []upgradeCandidate
	for _, view := range views {
		if kind, ok := s.cfg.Kinds.Get(view.Item.Kind); ok {
			candidates = append(candidates, upgradeCandidates(view, kind, household.ID)...)
		}
	}
	w.Header().Set("Vary", "HX-Request, HX-History-Restore-Request")
	if isHTMX(r) && r.Header.Get("HX-History-Restore-Request") != "true" {
		s.render(w, r, http.StatusOK, upgradeSuggestions(candidates, state))
		return
	}
	s.render(w, r, http.StatusOK, s.page(r, "Find upgrades", upgradeList(candidates, state)))
}

func (s *server) reviewUpgrade(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Vary", "HX-Request, HX-History-Restore-Request")
	d, ok := s.loadItem(w, r)
	if !ok {
		return
	}
	season := 0
	if raw := r.URL.Query().Get("season"); raw != "" {
		var err error
		season, err = strconv.Atoi(raw)
		if err != nil || season < 1 {
			http.NotFound(w, r)
			return
		}
	}
	candidates := upgradeCandidates(d.View, d.Kind, d.ViewerID)
	index := slices.IndexFunc(candidates, func(c upgradeCandidate) bool { return c.Season == season })
	if index < 0 {
		s.finishUpgrade(w, r, false)
		return
	}
	candidate := candidates[index]
	if r.Method == http.MethodGet {
		if isHTMX(r) && r.Header.Get("HX-History-Restore-Request") != "true" {
			state := upgradeListState{Review: candidate.path()}
			if r.URL.Query().Has("close") {
				state = upgradeListState{Focus: candidate.path()}
			}
			s.renderUpgrades(w, r, state)
			return
		}
		household := viewerFrom(r.Context()).Household.Name
		s.render(w, r, http.StatusOK, s.page(r, "Review upgrade", upgradeReview(household, candidate)))
		return
	}

	fields := url.Values{}
	if season > 0 {
		fields.Set("want_seasons", strconv.Itoa(season))
	}
	details, err := d.Form.ParseWants(d.View.Item, fields)
	if err != nil || len(details) != 1 {
		s.finishUpgrade(w, r, false)
		return
	}
	if _, err := s.cfg.Catalog.AddWant(r.Context(), d.View.Item.ID, catalog.WantInput{
		HouseholdID: d.ViewerID,
		Note:        r.PostFormValue("want_note"),
		Details:     details[0],
	}); err != nil {
		s.fail(w, r, err)
		return
	}
	s.finishUpgrade(w, r, true)
}

func (s *server) finishUpgrade(w http.ResponseWriter, r *http.Request, saved bool) {
	location, notice := "/upgrades?changed=1", upgradeChangedNotice
	if saved {
		location, notice = "/upgrades?added=1", upgradeAddedNotice
	}
	if isHTMX(r) && r.Header.Get("HX-History-Restore-Request") != "true" {
		s.renderUpgrades(w, r, upgradeListState{Notice: notice})
		return
	}
	http.Redirect(w, r, location, http.StatusSeeOther)
}
