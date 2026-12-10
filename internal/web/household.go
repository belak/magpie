package web

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/belak/magpie/internal/catalog"
)

func (s *server) householdPage(w http.ResponseWriter, r *http.Request) {
	s.renderHousehold(w, r, http.StatusOK, "", "")
}

func (s *server) renderHousehold(w http.ResponseWriter, r *http.Request, status int, name, errMsg string) {
	households, err := s.cfg.Catalog.Households(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, status, s.page(r, "Household", householdPage(households, name, errMsg)))
}

// householdSubmit joins an existing household (household_id) or creates
// one (name).
func (s *server) householdSubmit(w http.ResponseWriter, r *http.Request) {
	user := viewerFrom(r.Context()).User
	name := r.PostFormValue("name")

	var householdID int64
	if raw := r.PostFormValue("household_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			http.Error(w, "Bad household.", http.StatusBadRequest)
			return
		}
		householdID = id
	} else {
		h, err := s.cfg.Catalog.CreateHousehold(r.Context(), name)
		var verr *catalog.ValidationError
		if errors.As(err, &verr) {
			s.renderHousehold(w, r, http.StatusUnprocessableEntity, name, verr.Message)
			return
		}
		if err != nil {
			s.fail(w, r, err)
			return
		}
		householdID = h.ID
	}

	err := s.cfg.Catalog.SetUserHousehold(r.Context(), user.ID, householdID)
	var verr *catalog.ValidationError
	if errors.As(err, &verr) {
		s.renderHousehold(w, r, http.StatusUnprocessableEntity, name, verr.Message)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
