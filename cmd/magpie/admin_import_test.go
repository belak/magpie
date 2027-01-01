package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/store"
)

func TestAdminImport(t *testing.T) {
	dir := t.TempDir()
	path, sheet := filepath.Join(dir, "magpie.db"), filepath.Join(dir, "review.csv")
	database, err := store.Open(t.Context(), path)
	assert.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	mustAdmin(t, "create-collection", path, "Movies", "movie")
	mustAdmin(t, "create-collection", path, "Music", "music")
	assert.NoError(t, os.WriteFile(sheet, []byte(
		"row,kind,title,link,format,ripped,follow_up\n"+
			"7,movie,The Flintstones,https://www.themoviedb.org/movie/888,DVD,TRUE,which film?\n"), 0o600))

	t.Setenv("MAGPIE_TMDB_TOKEN", "")
	_, err = runAdmin(t, "import", path, "1", sheet)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "MAGPIE_TMDB_TOKEN")

	// The only row needs an answer, so nothing is asked of TMDB.
	t.Setenv("MAGPIE_TMDB_TOKEN", "unused")
	out, err := runAdmin(t, "import", path, "1", sheet)
	assert.NoError(t, err)
	assert.Contains(t, out, "skipped\trow 7 \"The Flintstones\"\twhich film?\n")
	assert.Contains(t, out, "0 new titles, 0 copies added, 0 already there, 1 rows skipped")
	assert.Contains(t, out, "Preview only")

	out, err = runAdmin(t, "import", "--apply", path, "1", sheet)
	assert.NoError(t, err)
	assert.NotContains(t, out, "Preview only")

	// Albums are on MusicBrainz, which doesn't need a token.
	t.Setenv("MAGPIE_TMDB_TOKEN", "")
	albums := filepath.Join(dir, "albums.csv")
	assert.NoError(t, os.WriteFile(albums, []byte(
		"kind,title,link,format,ripped,follow_up\n"+
			"music,Greatest Hits,,CD,FALSE,which one?\n"), 0o600))
	out, err = runAdmin(t, "import", path, "2", albums)
	assert.NoError(t, err)
	assert.Contains(t, out, "which one?")
	t.Setenv("MAGPIE_TMDB_TOKEN", "unused")

	_, err = runAdmin(t, "import", path, "99", sheet)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "collection 99")
	_, err = runAdmin(t, "import", path, "x", sheet)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid collection ID")
	_, err = runAdmin(t, "import", path, "2", sheet)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "Music holds only music rows")
	_, err = runAdmin(t, "import", path, "1")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "usage: magpie admin import")
}
