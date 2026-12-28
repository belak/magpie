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
	"github.com/belak/magpie/internal/importer"
)

//go:embed static
var staticFiles embed.FS

// Config is everything the web layer needs.
type Config struct {
	Catalog  *catalog.Service
	Kinds    *catalog.Registry         // every kind must implement KindForm
	Lookups  map[string]catalog.Lookup // keyed by kind name; missing means no lookup
	Import   *importer.Importer        // nil turns the import pages off
	Identity IdentityConfig
	Version  string
	Logger   *slog.Logger
}

type server struct {
	cfg   Config
	forms map[string]KindForm // keyed by kind name

	receipts receipts // recent saves from the setup page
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
		r.Handle("GET /upgrades", s.upgradesPage)
		r.Handle("GET /upgrades/{id}", s.reviewUpgrade)
		r.Handle("POST /upgrades/{id}", s.reviewUpgrade)
		r.Handle("GET /missing-seasons", s.missingSeasonsPage)
		r.Handle("GET /missing-seasons/{id}/{action}", s.addMissingSeason)
		r.Handle("POST /missing-seasons/{id}/{action}", s.addMissingSeason)
		r.Handle("GET /duplicates", s.duplicatesPage)
		r.Handle("GET /items/new", s.newItemPage)
		r.Handle("POST /items/new", s.applyItemMatch)
		r.Handle("GET /items/new/setup", s.setupPage)
		r.Handle("POST /items/new/setup", s.saveSetup)
		r.Handle("POST /items/new/undo", s.undoSave)
		r.Handle("POST /items/new/keep", s.keepWishes)
		r.Handle("POST /items/new/collection", s.draftCollection)
		r.Handle("POST /items", s.createItem)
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
		r.Handle("GET /import", s.importPage)
		r.Handle("POST /import", s.importPaste)
		r.Handle("GET /import/status", s.importStatus)
		r.Handle("POST /import/confirm", s.importConfirm)
		r.Handle("POST /import/clear-finished", s.importClearFinished)
		r.Handle("GET /import/clear", s.importClear)
		r.Handle("POST /import/clear", s.importClear)
		r.Handle("POST /import/{id}/confirm", s.importConfirmOne)
		r.Handle("POST /import/{id}/skip", s.importSkip)
	})

	return http.NewCrossOriginProtection().Handler(r), nil
}

func (s *server) toolsPage(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, s.page(r, "Tools", toolsPage(len(s.importKinds()) > 0)))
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

func isHTMX(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true"
}
