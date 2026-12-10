package main

import (
	"context"

	"github.com/belak/x/httpx"
	"github.com/belak/x/slogx"
	"github.com/belak/x/versionx"
	"github.com/peterbourgon/ff/v4"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/movie"
	"github.com/belak/magpie/internal/kind/music"
	"github.com/belak/magpie/internal/kind/other"
	"github.com/belak/magpie/internal/kind/tv"
	"github.com/belak/magpie/internal/provider/musicbrainz"
	"github.com/belak/magpie/internal/provider/tmdb"
	"github.com/belak/magpie/internal/store"
	"github.com/belak/magpie/internal/web"
)

// Every kind provides form fields for the web layer.
var (
	_ web.KindForm = (*movie.Kind)(nil)
	_ web.KindForm = (*tv.Kind)(nil)
	_ web.KindForm = (*music.Kind)(nil)
	_ web.KindForm = (*other.Kind)(nil)
)

func newServeCommand(rootFlags *ff.FlagSet, root *rootConfig) *ff.Command {
	flags := ff.NewFlagSet("serve").SetParent(rootFlags)

	var (
		listen      = flags.StringLong("listen", "127.0.0.1:8080", "address to listen on")
		dbPath      = flags.StringLong("db", "magpie.db", "path to the SQLite database")
		userHeader  = flags.StringLong("user-header", "X-Forwarded-User", "header holding the user's OIDC subject")
		emailHeader = flags.StringLong("email-header", "X-Forwarded-Email", "header holding the user's email")
		nameHeader  = flags.StringLong("name-header", "X-Forwarded-Preferred-Username", "header holding the user's name")
		devUser     = flags.StringLong("dev-user", "", "sign everyone in as this user when no user header is set (development only)")
		tmdbToken   = flags.StringLong("tmdb-token", "", "TMDB API read access token; set MAGPIE_TMDB_TOKEN rather than the flag")
	)

	return &ff.Command{
		Name:      "serve",
		Usage:     "magpie serve [FLAGS]",
		ShortHelp: "run the web server",
		Flags:     flags,
		Exec: func(ctx context.Context, args []string) error {
			logger := slogx.New(root.logFormat, root.logLevel)

			ctx, cancel := httpx.WithSignalShutdown(ctx, logger)
			defer cancel()

			database, err := store.Open(ctx, *dbPath)
			if err != nil {
				return err
			}
			defer database.Close()

			m, t, mu, o := movie.New(), tv.New(), music.New(), other.New()
			kinds := catalog.NewRegistry(m, t, mu, o)

			ver := versionx.Get(version)
			lookups := map[string]catalog.Lookup{
				mu.Name(): music.NewLookup(musicbrainz.New("Magpie/" + ver + " ( https://github.com/belak/magpie )")),
			}
			if *tmdbToken != "" {
				client := tmdb.New(*tmdbToken)
				lookups[m.Name()] = movie.NewLookup(client)
				lookups[t.Name()] = tv.NewLookup(client)
			}
			for kind, l := range lookups {
				logger.Info("lookup enabled", slogx.String("kind", kind), slogx.String("provider", l.ProviderLabel()))
			}

			if *devUser != "" {
				logger.Warn("dev user enabled; every request without a user header is signed in",
					slogx.String("dev-user", *devUser))
			}

			handler := web.New(web.Config{
				Catalog: catalog.NewService(database, kinds),
				Kinds:   kinds,
				Forms: map[string]web.KindForm{
					m.Name(): m, t.Name(): t, mu.Name(): mu, o.Name(): o,
				},
				Identity: web.IdentityConfig{
					UserHeader:  *userHeader,
					EmailHeader: *emailHeader,
					NameHeader:  *nameHeader,
					DevUser:     *devUser,
				},
				Lookups: lookups,
				Version: ver,
				Logger:  logger,
			})

			logger.Info("listening", slogx.String("addr", *listen))
			return httpx.ListenAndServe(ctx, *listen, handler, logger)
		},
	}
}
