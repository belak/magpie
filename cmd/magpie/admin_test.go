package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"
	"github.com/peterbourgon/ff/v4"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/movie"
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

func TestAdminHouseholdMembership(t *testing.T) {
	path := filepath.Join(t.TempDir(), "magpie.db")
	ctx := t.Context()
	database, err := store.Open(ctx, path)
	assert.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	svc := catalog.NewService(database, nil)
	u, err := svc.EnsureUser(ctx, "sub-alex", "alex@example.com", "Alex")
	assert.NoError(t, err)
	uid := strconv.FormatInt(u.ID, 10)

	out, err := runAdmin(t, "users", path)
	assert.NoError(t, err)
	assert.Contains(t, out, uid+"\tpending\t\"Alex\"\t\"alex@example.com\"\t\"sub-alex\"")
	for _, name := range []string{"North Shelf", "South Shelf"} {
		out, err := runAdmin(t, "create-household", path, name)
		assert.NoError(t, err)
		assert.Contains(t, out, fmt.Sprintf("\t%q\n", name))
	}
	houses, err := svc.Households(ctx)
	assert.NoError(t, err)
	assert.Equal(t, 2, len(houses))
	north := strconv.FormatInt(houses[0].ID, 10)
	south := strconv.FormatInt(houses[1].ID, 10)

	out, err = runAdmin(t, "households", path)
	assert.NoError(t, err)
	assert.Equal(t, north+"\t\"North Shelf\"\n"+south+"\t\"South Shelf\"\n", out)
	for _, hid := range []string{north, south} {
		_, err = runAdmin(t, "assign", path, uid, hid)
		assert.NoError(t, err)
		out, err = runAdmin(t, "users", path)
		assert.NoError(t, err)
		assert.Contains(t, out, uid+"\t"+hid+"\t")
	}

	invalid := []struct{ user, household, message string }{
		{"alex@example.com", north, "invalid user ID"},
		{"999", north, "unknown user"},
		{uid, "0", "invalid household ID"},
		{uid, "999", "unknown household"},
	}
	for _, tt := range invalid {
		t.Run(tt.message, func(t *testing.T) {
			_, err := runAdmin(t, "assign", path, tt.user, tt.household)
			assert.Error(t, err)
			assert.Contains(t, err.Error(), tt.message)
		})
	}
	users, err := svc.Users(ctx)
	assert.NoError(t, err)
	assert.Equal(t, 1, len(users))
	assert.Equal(t, &houses[1].ID, users[0].HouseholdID)
}

func TestAdminCatalogMaintenance(t *testing.T) {
	path := filepath.Join(t.TempDir(), "magpie.db")
	ctx := t.Context()
	database, err := store.Open(ctx, path)
	assert.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	svc := catalog.NewService(database, catalog.NewRegistry(movie.New()))
	north, err := svc.CreateHousehold(ctx, "North Shelf")
	assert.NoError(t, err)
	south, err := svc.CreateHousehold(ctx, "South Shelf")
	assert.NoError(t, err)
	item, err := svc.CreateItem(ctx, catalog.ItemInput{Kind: "movie", Title: "The Firm"},
		[]catalog.CopyInput{{
			HouseholdID: north.ID, Format: "DVD", Notes: "Box set",
			Details: json.RawMessage(`{"ripped":true}`),
		}}, []catalog.WantInput{{HouseholdID: north.ID}, {HouseholdID: south.ID}})
	assert.NoError(t, err)
	before, err := svc.GetItem(ctx, item.ID)
	assert.NoError(t, err)
	copy := before.Copies[0]
	cid := strconv.FormatInt(copy.ID, 10)
	sid := strconv.FormatInt(south.ID, 10)

	owned := func(household catalog.Household) []catalog.ItemView {
		t.Helper()
		items, err := svc.Search(ctx, catalog.SearchQuery{
			HouseholdID: household.ID, Show: catalog.ShowOwned,
		})
		assert.NoError(t, err)
		return items
	}
	assert.Equal(t, 1, len(owned(north)))
	assert.Equal(t, 0, len(owned(south)))
	_, err = runAdmin(t, "transfer-copy", path, "999", sid)
	assert.IsError(t, err, catalog.ErrNotFound)
	_, err = runAdmin(t, "transfer-copy", path, cid, "999")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "unknown household")
	_, err = runAdmin(t, "transfer-copy", path, cid, sid)
	assert.NoError(t, err)

	copy.HouseholdID = south.ID
	after, err := svc.GetCopy(ctx, copy.ID)
	assert.NoError(t, err)
	assert.Equal(t, copy, after)
	assert.Equal(t, 0, len(owned(north)))
	assert.Equal(t, 1, len(owned(south)))

	itemID := strconv.FormatInt(item.ID, 10)
	for _, confirmation := range [][]string{nil, {"yes"}} {
		_, err := runAdmin(t, append([]string{"delete-item", path, itemID}, confirmation...)...)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "DELETE")
		_, err = svc.GetItem(ctx, item.ID)
		assert.NoError(t, err)
	}
	_, err = runAdmin(t, "delete-item", path, itemID, "DELETE")
	assert.NoError(t, err)
	_, err = svc.GetItem(ctx, item.ID)
	assert.IsError(t, err, catalog.ErrNotFound)
	_, err = svc.GetCopy(ctx, copy.ID)
	assert.IsError(t, err, catalog.ErrNotFound)
	for _, wish := range before.Wants {
		_, err = svc.GetWant(ctx, wish.ID)
		assert.IsError(t, err, catalog.ErrNotFound)
	}
	assert.Equal(t, 0, len(owned(south)))
}

func TestAdminRequiresExistingDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "typo.db")
	for _, args := range [][]string{
		{"users", path},
		{"create-household", path, "North Shelf"},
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

func TestAdminMergeAndSplitHouseholds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "magpie.db")
	ctx := t.Context()
	database, err := store.Open(ctx, path)
	assert.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	svc := catalog.NewService(database, catalog.NewRegistry(movie.New()))
	var users []catalog.User
	var ids []string
	for _, name := range []string{"Alex", "Sam"} {
		u, err := svc.EnsureUser(ctx, "sub-"+name, "", name)
		assert.NoError(t, err)
		h, err := svc.EnsureHousehold(ctx, u.ID)
		assert.NoError(t, err)
		users, ids = append(users, u), append(ids, strconv.FormatInt(h.ID, 10))
		_, err = svc.CreateItem(ctx, catalog.ItemInput{Kind: "movie", Title: name + " movie"},
			[]catalog.CopyInput{{HouseholdID: h.ID, Format: "DVD"}}, []catalog.WantInput{{HouseholdID: h.ID}})
		assert.NoError(t, err)
		// Both queue one shared line, and one of their own.
		for _, key := range []string{"shared", name} {
			_, err = database.ExecContext(ctx, `INSERT INTO import_lines
				(household_id, kind, title, dedup_key, reason) VALUES (?, 'movie', ?, ?, ?)`, h.ID, key, key, name)
			assert.NoError(t, err)
		}
	}
	alex, sam := ids[0], ids[1]

	for _, args := range [][]string{{alex, alex, "MERGE"}, {sam, "999", "MERGE"}, {"999", alex, "MERGE"}, {sam, alex, "yes"}, {sam, alex}} {
		_, err := runAdmin(t, append([]string{"merge-households", path}, args...)...)
		assert.Error(t, err)
	}
	houses, err := svc.Households(ctx)
	assert.NoError(t, err)
	assert.Equal(t, 2, len(houses))

	_, err = runAdmin(t, "merge-households", path, sam, alex, "MERGE")
	assert.NoError(t, err)
	out, err := runAdmin(t, "households", path)
	assert.NoError(t, err)
	assert.Equal(t, alex+"\t\"Alex\"\n", out)
	members, err := svc.Users(ctx)
	assert.NoError(t, err)
	assert.Equal(t, *members[0].HouseholdID, *members[1].HouseholdID)
	out, err = runAdmin(t, "collection", path, alex)
	assert.NoError(t, err)
	for _, want := range []string{
		"copy\t1\t\"Alex movie\"\t\"DVD\"", "copy\t2\t\"Sam movie\"\t\"DVD\"",
		"wish\t1\t\"Alex movie\"", "wish\t2\t\"Sam movie\"",
	} {
		assert.Contains(t, out, want)
	}
	var lines, shared int
	assert.NoError(t, database.QueryRowContext(ctx, `SELECT count(*),
		sum(dedup_key = 'shared' AND reason = 'Alex') FROM import_lines`).Scan(&lines, &shared))
	assert.Equal(t, 3, lines)
	assert.Equal(t, 1, shared)

	// Split Sam back out.
	_, err = runAdmin(t, "rename-household", path, alex, "The Smiths")
	assert.NoError(t, err)
	out, err = runAdmin(t, "create-household", path, "Sam")
	assert.NoError(t, err)
	split, _, _ := strings.Cut(out, "\t")
	for _, args := range [][]string{
		{"assign", path, strconv.FormatInt(users[1].ID, 10), split},
		{"transfer-copy", path, "2", split},
		{"transfer-wish", path, "2", split},
	} {
		_, err := runAdmin(t, args...)
		assert.NoError(t, err)
	}
	out, err = runAdmin(t, "collection", path, split)
	assert.NoError(t, err)
	assert.Contains(t, out, "copy\t2\t")
	assert.Contains(t, out, "wish\t2\t")
	out, err = runAdmin(t, "collection", path, alex)
	assert.NoError(t, err)
	assert.NotContains(t, out, "Sam movie")

	_, err = runAdmin(t, "rename-household", path, split, "The Smiths")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "taken")
	_, err = runAdmin(t, "transfer-wish", path, "999", split)
	assert.IsError(t, err, catalog.ErrNotFound)
}
