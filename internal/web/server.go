// Package web serves magpie's pages.
package web

import (
	"context"
	"embed"
	"errors"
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
	Kinds    *catalog.Registry
	Forms    map[string]KindForm // keyed by kind name
	Identity IdentityConfig
	Version  string
	Logger   *slog.Logger
}

type server struct {
	cfg Config
}

// New builds the HTTP handler for the whole app.
func New(cfg Config) http.Handler {
	s := &server{cfg: cfg}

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
		r.Use(s.identity, s.requireHousehold)
		r.Handle("GET /{$}", s.home)
		r.Handle("GET /household", s.householdPage)
		r.Handle("POST /household", s.householdSubmit)
	})

	return http.NewCrossOriginProtection().Handler(r)
}

func (s *server) home(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, s.page(r, "Magpie", homePlaceholder()))
}

// page wraps body in the layout for the current viewer.
func (s *server) page(r *http.Request, title string, body templ.Component) templ.Component {
	return templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		return Layout(title, viewerFrom(r.Context()), s.cfg.Version).Render(templ.WithChildren(ctx, body), w)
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

func isHTMX(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true"
}
