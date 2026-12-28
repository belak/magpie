package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/alecthomas/assert/v2"
	"github.com/peterbourgon/ff/v4"

	"github.com/belak/magpie/internal/catalog"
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

func TestAdminRequiresDatabasePath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "magpie.db")
	t.Setenv("MAGPIE_DB", path)
	_, err := runAdmin(t, "users")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "DB_PATH")
	_, err = os.Stat(path)
	assert.True(t, os.IsNotExist(err))
}
