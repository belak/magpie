package web

import "net/http"

func (s *server) householdPage(w http.ResponseWriter, r *http.Request) {
	v := viewerFrom(r.Context())
	if v.Household.ID != 0 {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	s.render(w, r, http.StatusOK, s.page(r, "Membership pending", householdPage(v.User.ID)))
}
