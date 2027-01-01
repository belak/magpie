package web

import (
	"net/http"

	"github.com/belak/magpie/internal/catalog"
)

const (
	missingSeasonsTitle = "Missing seasons"
	missingSeasonsPath  = "/missing-seasons"
)

// missingShow is a show you own part of, with the seasons it
// has no copy of and hasn't wishlisted.
type missingShow struct {
	Item    catalog.Item
	Meta    string
	Seasons []int
}

func (s *server) missingSeasonsPage(w http.ResponseWriter, r *http.Request) {
	missing, err := s.catalog(r).MissingSeasons(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	shows := make([]missingShow, len(missing))
	for i, m := range missing {
		shows[i] = missingShow{Item: m.Item, Meta: s.itemMeta(m.Item), Seasons: m.Seasons}
	}
	s.render(w, r, http.StatusOK, s.page(r, missingSeasonsTitle, missingSeasonList(shows)))
}
