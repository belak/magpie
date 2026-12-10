package web

import (
	"context"
	"net/http"
	"strings"

	"github.com/belak/magpie/internal/catalog"
)

// IdentityConfig names the headers oauth2-proxy sets. DevUser, when set,
// stands in for a missing UserHeader during local development.
type IdentityConfig struct {
	UserHeader  string
	EmailHeader string
	NameHeader  string
	DevUser     string
}

// viewer is the signed-in user and their household, if they have one.
type viewer struct {
	User      catalog.User
	Household catalog.Household
}

type viewerKey struct{}

func viewerFrom(ctx context.Context) viewer {
	v, _ := ctx.Value(viewerKey{}).(viewer)
	return v
}

// identity loads the user named by the proxy headers, or rejects the
// request when there are none.
func (s *server) identity(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := s.cfg.Identity
		subject := strings.TrimSpace(r.Header.Get(id.UserHeader))
		email := r.Header.Get(id.EmailHeader)
		name := r.Header.Get(id.NameHeader)
		if subject == "" && id.DevUser != "" {
			subject, name = "dev:"+id.DevUser, id.DevUser
		}
		if subject == "" {
			http.Error(w, "Not signed in.", http.StatusUnauthorized)
			return
		}

		user, err := s.cfg.Catalog.EnsureUser(r.Context(), subject, email, name)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		v := viewer{User: user}
		if user.HouseholdID != nil {
			households, err := s.cfg.Catalog.Households(r.Context())
			if err != nil {
				s.fail(w, r, err)
				return
			}
			for _, h := range households {
				if h.ID == *user.HouseholdID {
					v.Household = h
				}
			}
		}

		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), viewerKey{}, v)))
	})
}

// requireHousehold sends users without a household to pick one.
func (s *server) requireHousehold(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if viewerFrom(r.Context()).Household.ID == 0 && r.URL.Path != "/household" {
			http.Redirect(w, r, "/household", http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	})
}
