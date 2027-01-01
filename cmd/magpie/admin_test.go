package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/alecthomas/assert/v2"
	"github.com/peterbourgon/ff/v4"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/movie"
	"github.com/belak/magpie/internal/kind/tv"
	"github.com/belak/magpie/internal/store"
)

func runAdmin(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	flags := ff.NewFlagSet("magpie")
	cmd := &ff.Command{
		Name:        "magpie",
		Flags:       flags,
		Subcommands: []*ff.Command{newAdminCommand(flags, &out)},
	}
	err := run(t.Context(), cmd, append([]string{"admin"}, args...))
	return out.String(), err
}

func TestAdminRequiresExistingDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "typo.db")
	for _, args := range [][]string{
		{"users", path},
		{"create-collection", path, "Movies", "movie"},
	} {
		_, err := runAdmin(t, args...)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "unable to open database file")
		_, err = os.Stat(path)
		assert.True(t, os.IsNotExist(err))
	}
}

func TestAdminRequiresDatabasePath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "magpie.db")
	t.Setenv("MAGPIE_DB", path)
	_, err := runAdmin(t, "users")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "DB_PATH")
	_, err = os.Stat(path)
	assert.True(t, os.IsNotExist(err))
}

// adminDB is a database with Alex and Sam, users 1 and 2.
func adminDB(t *testing.T) (path string, svc *catalog.Service) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "magpie.db")
	database, err := store.Open(t.Context(), path)
	assert.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	svc = catalog.NewService(database, catalog.NewRegistry(movie.New(), tv.New()))
	for _, name := range []string{"Alex", "Sam"} {
		_, err := svc.EnsureUser(t.Context(), "sub-"+name, name+"@example.com", name)
		assert.NoError(t, err)
	}
	return path, svc
}

// mustAdmin runs a command that should work.
func mustAdmin(t *testing.T, args ...string) string {
	t.Helper()
	out, err := runAdmin(t, args...)
	assert.NoError(t, err, "%v", args)
	return out
}

type badCommand struct {
	args    []string
	message string
}

func assertRefused(t *testing.T, tests []badCommand) {
	t.Helper()
	for _, tt := range tests {
		_, err := runAdmin(t, tt.args...)
		assert.Error(t, err, "%v", tt.args)
		assert.Contains(t, err.Error(), tt.message, "%v", tt.args)
	}
}

func TestAdminCollections(t *testing.T) {
	path, _ := adminDB(t)
	assert.Equal(t, "USER_ID\tNAME\tEMAIL\tSUBJECT\n"+
		"1\t\"Alex\"\t\"Alex@example.com\"\t\"sub-Alex\"\n"+
		"2\t\"Sam\"\t\"Sam@example.com\"\t\"sub-Sam\"\n", mustAdmin(t, "users", path))

	const header = "COLLECTION_ID\tNAME\tKIND\tEDITORS\tVIEWERS\n"
	assert.Equal(t, header, mustAdmin(t, "collections", path))
	assert.Equal(t, "1\t\"Movies\"\n", mustAdmin(t, "create-collection", path, "Movies", "movie"))
	assert.Equal(t, "2\t\"Gadgets\"\n", mustAdmin(t, "create-collection", path, "Gadgets", "other"))
	list := func(movies string) string { return header + "2\t\"Gadgets\"\tother\t-\t-\n" + "1\t" + movies + "\n" }
	assert.Equal(t, list("\"Movies\"\tmovie\t-\t-"), mustAdmin(t, "collections", path))

	assert.Equal(t, "", mustAdmin(t, "rename-collection", path, "1", "Our Movies"))
	assert.Equal(t, list("\"Our Movies\"\tmovie\t-\t-"), mustAdmin(t, "collections", path))
	assert.Equal(t, "", mustAdmin(t, "add-member", path, "1", "2"))
	assert.Equal(t, "", mustAdmin(t, "add-member", path, "1", "1"))
	assert.Equal(t, list("\"Our Movies\"\tmovie\t1,2\t-"), mustAdmin(t, "collections", path))
	assert.Equal(t, "", mustAdmin(t, "add-viewer", path, "1", "1"))
	assert.Equal(t, list("\"Our Movies\"\tmovie\t2\t1"), mustAdmin(t, "collections", path))
	assert.Equal(t, "", mustAdmin(t, "remove-member", path, "1", "1"))
	final := list("\"Our Movies\"\tmovie\t2\t-")
	assert.Equal(t, final, mustAdmin(t, "collections", path))

	assertRefused(t, []badCommand{
		{[]string{"create-collection", path, "Books", "book"}, "kind"},
		{[]string{"create-collection", path, "Books"}, "usage: magpie admin create-collection"},
		{[]string{"rename-collection", path, "x", "Films"}, "invalid collection ID"},
		{[]string{"rename-collection", path, "9", "Films"}, "unknown collection"},
		{[]string{"rename-collection", path, "1", " "}, "a name is required"},
		{[]string{"add-member", path, "0", "1"}, "invalid collection ID"},
		{[]string{"add-member", path, "9", "1"}, "unknown collection"},
		{[]string{"add-member", path, "1", "alex@example.com"}, "invalid user ID"},
		{[]string{"add-member", path, "1", "9"}, "unknown user"},
		{[]string{"add-viewer", path, "1", "9"}, "unknown user"},
		{[]string{"remove-member", path, "x", "2"}, "invalid collection ID"},
		{[]string{"remove-member", path, "9", "2"}, "unknown collection"},
		{[]string{"remove-member", path, "1", "x"}, "invalid user ID"},
		{[]string{"remove-member", path, "1", "1"}, "isn't a member"},
		{[]string{"collection", path, "x"}, "invalid collection ID"},
		{[]string{"collection", path, "9"}, "collection 9"},
	})
	assert.Equal(t, final, mustAdmin(t, "collections", path))
}

func TestAdminMoveItems(t *testing.T) {
	path, svc := adminDB(t)
	for _, c := range [][]string{{"Movies", "movie"}, {"VeggieTales", "movie"}, {"TV", "tv"}} {
		mustAdmin(t, "create-collection", path, c[0], c[1])
	}
	for _, title := range []string{"Rack, Shack & Benny", "Dave and the Giant Pickle", "Heat"} {
		_, err := svc.CreateItem(t.Context(), catalog.ItemInput{CollectionID: 1, Title: title},
			[]catalog.CopyInput{{Format: "VHS"}}, []catalog.WantInput{{Format: "DVD"}})
		assert.NoError(t, err)
	}
	for collection, title := range map[int64]string{3: "Columbo", 1: "Bare"} {
		_, err := svc.CreateItem(t.Context(), catalog.ItemInput{CollectionID: collection, Title: title}, nil, nil)
		assert.NoError(t, err)
	}
	show, err := svc.Search(t.Context(), catalog.SearchQuery{Text: "Columbo"})
	assert.NoError(t, err)
	showID := strconv.FormatInt(show[0].Item.ID, 10)

	out := mustAdmin(t, "collection", path, "1")
	assert.Contains(t, out, "ITEM_ID\tTYPE\tID\tTITLE\tFORMAT\tDETAILS\n")
	assert.Contains(t, out, "3\tcopy\t3\t\"Heat\"\t\"VHS\"\t")
	assert.Contains(t, out, "3\twish\t3\t\"Heat\"\t\"DVD\"\t")
	// A title without either is listed too, so it can be moved or deleted.
	assert.Contains(t, out, "\titem\t-\t\"Bare\"\t")
	assert.NotContains(t, out, "Columbo")

	assert.Equal(t, "2 items moved\n", mustAdmin(t, "move-items", path, "2", "1", "2"))
	assert.Contains(t, mustAdmin(t, "collection", path, "2"), "1\tcopy\t1\t\"Rack, Shack & Benny\"")
	assert.NotContains(t, mustAdmin(t, "collection", path, "1"), "Pickle")

	// One of another kind stops them all.
	assertRefused(t, []badCommand{
		{[]string{"move-items", path, "2", "3", showID}, "kind"},
		{[]string{"move-items", path, "2", "3", "99"}, "item 99"},
		{[]string{"move-items", path, "2", "3", "x"}, "invalid item ID"},
		{[]string{"move-items", path, "99", "3"}, "unknown collection"},
		{[]string{"move-items", path, "x", "3"}, "invalid collection ID"},
		{[]string{"move-items", path, "2"}, "usage: magpie admin move-items"},
	})
	assert.Contains(t, mustAdmin(t, "collection", path, "1"), "Heat")
}

func TestAdminDeleteItem(t *testing.T) {
	path, svc := adminDB(t)
	mustAdmin(t, "create-collection", path, "Movies", "movie")
	_, err := svc.CreateItem(t.Context(), catalog.ItemInput{CollectionID: 1, Title: "The Firm"},
		[]catalog.CopyInput{{Format: "DVD"}}, []catalog.WantInput{{}})
	assert.NoError(t, err)

	assertRefused(t, []badCommand{
		{[]string{"delete-item", path, "1"}, "DELETE"},
		{[]string{"delete-item", path, "1", "yes"}, "DELETE"},
		{[]string{"delete-item", path, "x", "DELETE"}, "invalid item ID"},
		{[]string{"delete-item", path, "9", "DELETE"}, "not found"},
	})
	_, err = svc.GetItem(t.Context(), 1)
	assert.NoError(t, err)
	mustAdmin(t, "delete-item", path, "1", "DELETE")
	for _, get := range []func() error{
		func() error { _, err := svc.GetItem(t.Context(), 1); return err },
		func() error { _, err := svc.GetCopy(t.Context(), 1); return err },
		func() error { _, err := svc.GetWant(t.Context(), 1); return err },
	} {
		assert.IsError(t, get(), catalog.ErrNotFound)
	}
}
