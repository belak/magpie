package store_test

import (
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/store"
	"github.com/belak/magpie/internal/store/db"
)

func TestOpenMigrates(t *testing.T) {
	database := store.OpenTest(t)
	q := db.New(database)
	h, err := q.CreateHousehold(t.Context(), "Kaleb & Sereina")
	assert.NoError(t, err)
	assert.Equal(t, "Kaleb & Sereina", h.Name)
}

func TestForeignKeysEnforced(t *testing.T) {
	database := store.OpenTest(t)
	_, err := db.New(database).CreateCopy(t.Context(), db.CreateCopyParams{
		ItemID: 999, HouseholdID: 999, Details: "{}",
	})
	assert.Error(t, err)
}
