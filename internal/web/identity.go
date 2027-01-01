package web

import (
	"cmp"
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

// viewer is the signed-in user.
type viewer struct {
	User        catalog.User
	Collections []catalog.Collection // every visible one, by name
}

// mine lists the collections they can change.
func (v viewer) mine() []catalog.Collection {
	var out []catalog.Collection
	for _, c := range v.Collections {
		if c.CanEdit {
			out = append(out, c)
		}
	}
	return out
}

// shared lists the collections they can only look at.
func (v viewer) shared() []catalog.Collection {
	var out []catalog.Collection
	for _, c := range v.Collections {
		if !c.CanEdit {
			out = append(out, c)
		}
	}
	return out
}

// editable finds one of the collections they can change.
func (v viewer) editable(id int64) (catalog.Collection, bool) {
	c, ok := v.visible(id)
	return c, ok && c.CanEdit
}

// visible finds one of the collections they're in.
func (v viewer) visible(id int64) (catalog.Collection, bool) {
	for _, c := range v.Collections {
		if c.ID == id {
			return c, true
		}
	}
	return catalog.Collection{}, false
}

// name is the user's name, or the part of their email before the @.
func (v viewer) name() string {
	local, _, _ := strings.Cut(v.User.Email, "@")
	return cmp.Or(strings.TrimSpace(v.User.Name), strings.TrimSpace(local), "Signed in")
}

type viewerKey struct{}

func viewerFrom(ctx context.Context) viewer {
	v, _ := ctx.Value(viewerKey{}).(viewer)
	return v
}

// catalog is the catalog as the viewer may see and change it.
func (s *server) catalog(r *http.Request) *catalog.Service {
	return s.cfg.Catalog.For(viewerFrom(r.Context()).User.ID)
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
		v.Collections, err = s.cfg.Catalog.For(user.ID).Collections(r.Context())
		if err != nil {
			s.fail(w, r, err)
			return
		}

		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), viewerKey{}, v)))
	})
}
