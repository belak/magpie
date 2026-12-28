package main

import (
	"context"
	"fmt"
	"sync"

	"github.com/belak/x/httpx"
	"github.com/belak/x/slogx"
	"github.com/belak/x/versionx"
	"github.com/peterbourgon/ff/v4"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/importer"
	"github.com/belak/magpie/internal/kind/movie"
	"github.com/belak/magpie/internal/kind/music"
	"github.com/belak/magpie/internal/kind/other"
	"github.com/belak/magpie/internal/kind/tv"
	"github.com/belak/magpie/internal/provider/musicbrainz"
	"github.com/belak/magpie/internal/provider/tmdb"
	"github.com/belak/magpie/internal/store"
	"github.com/belak/magpie/internal/web"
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

			m, t, mu := movie.New(), tv.New(), music.New()
			kinds := catalog.NewRegistry(m, t, mu, other.New())

			ver := versionx.Get(version)
			lookups := map[string]catalog.Lookup{
				mu.Name(): music.NewLookup(musicbrainz.New(userAgent())),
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

			svc := catalog.NewService(database, kinds)
			if n, err := svc.IndexMissing(ctx); err != nil {
				return fmt.Errorf("index items for search: %w", err)
			} else if n > 0 {
				logger.Info("indexed items for search", slogx.Int("items", n))
			}

			// Movies and music can be imported, when they have a lookup.
			importLookups := map[string]catalog.Lookup{}
			for _, name := range []string{m.Name(), mu.Name()} {
				if l, ok := lookups[name]; ok {
					importLookups[name] = l
				}
			}
			imports := importer.New(importer.Config{
				DB: database, Catalog: svc,
				Kinds:   map[string]importer.Kind{m.Name(): m, mu.Name(): mu},
				Lookups: importLookups,
				Logger:  logger,
			})
			var matchers sync.WaitGroup
			matchers.Go(func() { imports.Run(ctx) })
			// Stop the matchers and wait for them before the database
			// closes, including when startup fails below.
			defer func() {
				cancel()
				matchers.Wait()
			}()

			handler, err := web.New(web.Config{
				Catalog: svc,
				Kinds:   kinds,
				Identity: web.IdentityConfig{
					UserHeader:  *userHeader,
					EmailHeader: *emailHeader,
					NameHeader:  *nameHeader,
					DevUser:     *devUser,
				},
				Lookups: lookups,
				Import:  imports,
				Version: ver,
				Logger:  logger,
			})
			if err != nil {
				return err
			}

			logger.Info("listening", slogx.String("addr", *listen))
			return httpx.ListenAndServe(ctx, *listen, handler, logger)
		},
	}
}
