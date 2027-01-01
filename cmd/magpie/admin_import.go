package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/peterbourgon/ff/v4"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/importer"
	"github.com/belak/magpie/internal/kind/movie"
	"github.com/belak/magpie/internal/kind/music"
	"github.com/belak/magpie/internal/kind/tv"
	"github.com/belak/magpie/internal/provider/musicbrainz"
	"github.com/belak/magpie/internal/provider/tmdb"
	"github.com/belak/magpie/internal/store"
)

// newImportCommand adds a reviewed spreadsheet of titles.
func newImportCommand(adminFlags *ff.FlagSet, out io.Writer) *ff.Command {
	const usage = "magpie admin import [--apply] DB_PATH COLLECTION_ID CSV_PATH"
	flags := ff.NewFlagSet("import").SetParent(adminFlags)
	var (
		apply     = flags.BoolLong("apply", "save the import rather than previewing it")
		tmdbToken = flags.StringLong("tmdb-token", "", "TMDB API read access token; set MAGPIE_TMDB_TOKEN rather than the flag")
	)
	return &ff.Command{
		Name:      "import",
		Usage:     usage,
		ShortHelp: "add a spreadsheet of movies, shows, and albums with links to a collection",
		Flags:     flags,
		Exec: func(ctx context.Context, args []string) error {
			if len(args) != 3 {
				return fmt.Errorf("usage: %s", usage)
			}
			collectionID, err := adminID("collection", args[1])
			if err != nil {
				return err
			}
			rows, err := readSheet(args[2])
			if err != nil {
				return err
			}
			m, t, mu := movie.New(), tv.New(), music.New()
			needsToken := func(r importer.SheetRow) bool { return r.Kind == m.Name() || r.Kind == t.Name() }
			if *tmdbToken == "" && slices.ContainsFunc(rows, needsToken) {
				return errors.New("set MAGPIE_TMDB_TOKEN to look up movies and shows")
			}
			database, err := store.OpenExisting(ctx, args[0])
			if err != nil {
				return err
			}
			defer database.Close()

			client := tmdb.New(*tmdbToken)
			sheet := &importer.Sheet{
				DB:      database,
				Catalog: catalog.NewService(database, catalog.NewRegistry(m, t, mu)),
				Kinds:   map[string]importer.Kind{m.Name(): m, t.Name(): t, mu.Name(): mu},
				Lookups: map[string]catalog.Lookup{
					m.Name(): movie.NewLookup(client), t.Name(): tv.NewLookup(client),
					mu.Name(): music.NewLookup(musicbrainz.New(userAgent())),
				},
			}
			res, err := sheet.Import(ctx, collectionID, rows, *apply)
			if err != nil {
				return err
			}
			return printSheetResult(out, res, *apply)
		},
	}
}

func readSheet(path string) ([]importer.SheetRow, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open sheet: %w", err)
	}
	defer f.Close()
	return importer.ParseSheet(f)
}

func printSheetResult(out io.Writer, res importer.SheetResult, applied bool) error {
	for _, t := range res.Titles {
		state := "existing"
		if t.New {
			state = "new"
		}
		if _, err := fmt.Fprintf(out, "%s\t%s\t%s (%s)\t%d copies\n", state, t.Kind, t.Title, t.Year, t.Copies); err != nil {
			return err
		}
	}
	for _, s := range res.Skipped {
		if _, err := fmt.Fprintf(out, "skipped\t%s\t%s\n", s.Row, s.Reason); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(out, "%d new titles, %d copies added, %d already there, %d rows skipped\n",
		res.NewItems, res.NewCopies, res.HadCopies, len(res.Skipped))
	if err != nil || applied {
		return err
	}
	_, err = fmt.Fprintln(out, "Preview only; nothing was saved. Run it again with --apply to save it.")
	return err
}
