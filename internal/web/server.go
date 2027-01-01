// Package web serves magpie's pages.
package web

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"

	"github.com/a-h/templ"
	"github.com/belak/x/fsx"
	"github.com/belak/x/httpx"
	"github.com/belak/x/slogx"

	"github.com/belak/magpie/internal/catalog"
)

//go:embed static
var staticFiles embed.FS

// Config is everything the web layer needs.
type Config struct {
	Catalog  *catalog.Service
	Kinds    *catalog.Registry // every kind must implement KindForm
	Identity IdentityConfig
	Version  string
	Logger   *slog.Logger
}

type server struct {
	cfg   Config
	forms map[string]KindForm // keyed by kind name
}

// New builds the HTTP handler for the whole app. It fails if a registered
// kind doesn't implement KindForm.
func New(cfg Config) (http.Handler, error) {
	s := &server{cfg: cfg, forms: make(map[string]KindForm)}
	for _, k := range cfg.Kinds.All() {
		form, ok := k.(KindForm)
		if !ok {
			return nil, fmt.Errorf("kind %q has no form fields", k.Name())
		}
		s.forms[k.Name()] = form
	}

	static, _ := fs.Sub(staticFiles, "static")

	r := httpx.NewRouter()
	r.Use(
		httpx.WithRequestID,
		httpx.Logging(cfg.Logger),
		httpx.Recovery(cfg.Logger, nil),
		httpx.SecurityHeaders,
	)
	r.Handle("GET /static/", http.StripPrefix("/static/",
		http.FileServer(http.FS(fsx.NoListFS{FS: static}))).ServeHTTP)

	r.Group(func(r *httpx.Router) {
		r.Use(s.identity, parseForm)
		r.Handle("GET /{$}", s.home)
		r.Handle("GET /tools", s.toolsPage)
		r.Handle("GET /rip-needed", s.ripNeededPage)
		r.Handle("GET /rip-needed/{id}", s.editRipCopy)
		r.Handle("POST /rip-needed/{id}", s.editRipCopy)
		r.Handle("POST /rip-needed/{id}/ripped", s.markRipped)
		r.Handle("GET /upgrades", s.upgradesPage)
		r.Handle("GET /upgrades/{id}", s.reviewUpgrade)
		r.Handle("POST /upgrades/{id}", s.reviewUpgrade)
		r.Handle("POST /upgrades/{id}/dismiss", s.dismissUpgrade)
		r.Handle("GET /missing-seasons", s.missingSeasonsPage)
		r.Handle("GET /duplicates", s.duplicatesPage)
		r.Handle("GET /collections", s.collectionsPage)
		r.Handle("POST /collections", s.createCollection)
		r.Handle("GET /collections/new", s.newCollectionPage)
		r.Handle("GET /collections/{id}/edit", s.editCollectionPage)
		r.Handle("POST /collections/{id}", s.updateCollection)
		r.Handle("GET /collections/{id}/members", s.membersPage)
		r.Handle("POST /collections/{id}/members", s.setMember)
		r.Handle("GET /collections/{id}/members/{user}/remove", s.removeMember)
		r.Handle("POST /collections/{id}/members/{user}/remove", s.removeMember)
		r.Handle("GET /collections/{id}/delete", s.deleteCollection)
		r.Handle("POST /collections/{id}/delete", s.deleteCollection)
		r.Handle("GET /items/new", s.matchPage)
		r.Handle("GET /items/new/setup", s.setupPage)
		r.Handle("POST /items/new/setup", s.saveSetup)
		r.Handle("POST /items/new/undo", s.undoSave)
		r.Handle("POST /items/new/keep", s.keepWishes)
		r.Handle("GET /items/{id}", s.itemPage)
		r.Handle("GET /items/{id}/edit", s.editItemPage)
		r.Handle("POST /items/{id}", s.updateItem)
		r.Handle("GET /items/{id}/delete", s.deleteItem)
		r.Handle("POST /items/{id}/delete", s.deleteItem)
		r.Handle("GET /items/{id}/copies/new", s.addCopyPage)
		r.Handle("POST /items/{id}/copies", s.addCopy)
		r.Handle("GET /items/{id}/wishlist/new", s.addWishPage)
		r.Handle("POST /items/{id}/wishlist", s.addWish)
		r.Handle("GET /wishlist", s.wishlistPage)
		r.Handle("GET /wishlist/{id}/edit", s.editWishPage)
		r.Handle("POST /wishlist/{id}", s.updateWish)
		r.Handle("GET /wishlist/{id}/delete", s.deleteWish)
		r.Handle("POST /wishlist/{id}/delete", s.deleteWish)
		r.Handle("GET /copies/{id}/edit", s.editCopyPage)
		r.Handle("POST /copies/{id}", s.updateCopy)
		r.Handle("GET /copies/{id}/delete", s.deleteCopy)
		r.Handle("POST /copies/{id}/delete", s.deleteCopy)
	})

	return http.NewCrossOriginProtection().Handler(r), nil
}

func (s *server) toolsPage(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, s.page(r, "Tools", toolsPage()))
}

// page wraps body in the layout for the current viewer.
func (s *server) page(r *http.Request, title string, body templ.Component) templ.Component {
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		return Layout(title, r.URL.Path, viewerFrom(r.Context()), s.cfg.Version).Render(templ.WithChildren(ctx, body), w)
	})
}

func (s *server) render(w http.ResponseWriter, r *http.Request, status int, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := c.Render(r.Context(), w); err != nil {
		s.cfg.Logger.Error("render page", slogx.Err(err))
	}
}

// fail maps service errors to responses: not found is 404, anything else
// is logged and becomes a 500.
func (s *server) fail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, catalog.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	s.cfg.Logger.Error("request failed", slogx.Err(err), slogx.String("path", r.URL.Path))
	http.Error(w, "Something went wrong.", http.StatusInternalServerError)
}

// parseForm parses request bodies up front so handlers and kinds can read
// r.PostForm directly.
func parseForm(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Bad form.", http.StatusBadRequest)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// isFragment reports whether htmx wants part of a page, not a full one. Going
// back in the browser always gets a full one.
func isFragment(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true" && r.Header.Get("HX-History-Restore-Request") != "true"
}

// varyByFragment keeps a cache from mixing up a page and its parts.
func varyByFragment(w http.ResponseWriter) {
	w.Header()["Vary"] = []string{"HX-Request", "HX-History-Restore-Request"}
}

// respond renders part for htmx, or the whole page. page is only called when
// it's needed. htmx ignores a 422, so a part is always a 200, and status is
// for whole pages.
func (s *server) respond(w http.ResponseWriter, r *http.Request, status int, part templ.Component, page func() templ.Component) {
	varyByFragment(w)
	if isFragment(r) {
		s.render(w, r, http.StatusOK, part)
		return
	}
	s.render(w, r, status, page())
}

// saved renders part for htmx, or redirects to next.
func (s *server) saved(w http.ResponseWriter, r *http.Request, part templ.Component, next string) {
	varyByFragment(w)
	if isFragment(r) {
		s.render(w, r, http.StatusOK, part)
		return
	}
	http.Redirect(w, r, next, http.StatusSeeOther)
}
