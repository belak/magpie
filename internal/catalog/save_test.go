package catalog_test

import (
	"encoding/json"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/movie"
	"github.com/belak/magpie/internal/kind/music"
	"github.com/belak/magpie/internal/store/storetest"
)

func season(n string) json.RawMessage { return json.RawMessage(`{"season":` + n + `}`) }

// wishes lists the formats still wanted on an item, for one household.
func wishes(t *testing.T, svc *catalog.Service, itemID, householdID int64) []string {
	t.Helper()
	view, err := svc.GetItem(t.Context(), itemID)
	assert.NoError(t, err)
	out := []string{}
	for _, w := range view.Wants {
		if w.HouseholdID == householdID {
			out = append(out, w.Format)
		}
	}
	return out
}

func TestSaveClearsFulfilledWishes(t *testing.T) {
	for _, tt := range []struct {
		copy string
		left []string
	}{
		{"Blu-ray", []string{"DVD"}},
		{"DVD", []string{"Blu-ray"}},
		{"4K", []string{"Blu-ray", "DVD"}},
		{"", []string{"Blu-ray", "DVD"}},
	} {
		t.Run("copy "+tt.copy, func(t *testing.T) {
			svc, h := newService(t)
			other, err := svc.CreateHousehold(t.Context(), "Cedar")
			assert.NoError(t, err)
			item := addMovie(t, svc, "Gladiator")
			for _, id := range []int64{h.ID, other.ID} {
				for _, f := range []string{"Blu-ray", "DVD", ""} {
					_, err := svc.AddWant(t.Context(), item.ID, catalog.WantInput{HouseholdID: id, Format: f})
					assert.NoError(t, err)
				}
			}
			saved, err := svc.Save(t.Context(), catalog.SaveInput{
				ItemID: item.ID, Copies: []catalog.CopyInput{{HouseholdID: h.ID, Format: tt.copy}},
			})
			assert.NoError(t, err)
			assert.False(t, saved.Created)
			assert.Equal(t, 1, len(saved.Copies))
			assert.Equal(t, 3-len(tt.left), len(saved.Cleared))
			assert.Equal(t, tt.left, wishes(t, svc, item.ID, h.ID))
			assert.Equal(t, 3, len(wishes(t, svc, item.ID, other.ID)))
		})
	}
}

func TestSaveKeepsWishesEnteredWithCopy(t *testing.T) {
	svc, h := newService(t)
	saved, err := svc.Save(t.Context(), catalog.SaveInput{
		Item:   catalog.ItemInput{Kind: "movie", Title: "Gladiator"},
		Copies: []catalog.CopyInput{{HouseholdID: h.ID, Format: "DVD"}},
		Wants:  []catalog.WantInput{{HouseholdID: h.ID}},
	})
	assert.NoError(t, err)
	assert.True(t, saved.Created)
	assert.Equal(t, 1, len(saved.Wants))
	assert.Equal(t, 0, len(saved.Cleared))
	assert.Equal(t, []string{""}, wishes(t, svc, saved.Item.ID, h.ID))

	// Wishing for it again saves nothing new.
	again, err := svc.Save(t.Context(), catalog.SaveInput{
		ItemID: saved.Item.ID, Wants: []catalog.WantInput{{HouseholdID: h.ID}},
	})
	assert.NoError(t, err)
	assert.Equal(t, 0, len(again.Wants))
}

func TestSaveMissingItem(t *testing.T) {
	svc, h := newService(t)
	_, err := svc.Save(t.Context(), catalog.SaveInput{
		ItemID: 99, Copies: []catalog.CopyInput{{HouseholdID: h.ID}},
	})
	assert.IsError(t, err, catalog.ErrNotFound)
}

func TestAddCopyClearsSeasonWishes(t *testing.T) {
	svc, h := newService(t)
	show := func(details string) catalog.Item {
		item, err := svc.CreateItem(t.Context(), catalog.ItemInput{
			Kind: "tv", Title: "Downton Abbey", Details: json.RawMessage(details),
		}, nil, []catalog.WantInput{
			{HouseholdID: h.ID, Format: "DVD", Details: season("1")},
			{HouseholdID: h.ID, Format: "DVD", Details: season("2")},
			{HouseholdID: h.ID, Format: "Blu-ray"}, // the whole show
		})
		assert.NoError(t, err)
		return item
	}
	add := func(item catalog.Item, n, format string) {
		_, err := svc.AddCopy(t.Context(), item.ID, catalog.CopyInput{HouseholdID: h.ID, Format: format, Details: season(n)})
		assert.NoError(t, err)
	}

	item := show(`{"seasons":[1,2]}`)
	add(item, "1", "DVD")
	assert.Equal(t, []string{"DVD", "Blu-ray"}, wishes(t, svc, item.ID, h.ID))
	add(item, "1", "Blu-ray")
	assert.Equal(t, []string{"DVD", "Blu-ray"}, wishes(t, svc, item.ID, h.ID))
	add(item, "2", "Blu-ray")
	assert.Equal(t, []string{"DVD"}, wishes(t, svc, item.ID, h.ID))

	// Without a season list there's no telling when the show is complete.
	unlisted := show(`{}`)
	add(unlisted, "1", "Blu-ray")
	assert.Equal(t, []string{"DVD", "DVD", "Blu-ray"}, wishes(t, svc, unlisted.ID, h.ID))
}

func saveMovie(t *testing.T, svc *catalog.Service, in catalog.SaveInput) catalog.Saved {
	t.Helper()
	if in.ItemID == 0 {
		in.Item = catalog.ItemInput{Kind: "movie", Title: "Gladiator"}
	}
	saved, err := svc.Save(t.Context(), in)
	assert.NoError(t, err)
	return saved
}

func TestUndo(t *testing.T) {
	svc, h := newService(t)
	copies := []catalog.CopyInput{{HouseholdID: h.ID, Format: "Blu-ray"}}

	// A title the save created goes too, along with its search text.
	saved := saveMovie(t, svc, catalog.SaveInput{Copies: copies})
	assert.NoError(t, svc.Undo(t.Context(), h.ID, saved))
	_, err := svc.GetItem(t.Context(), saved.Item.ID)
	assert.IsError(t, err, catalog.ErrNotFound)
	assert.Equal(t, []string{}, search(t, svc, "gladiator"))
	assert.IsError(t, svc.Undo(t.Context(), h.ID, saved), catalog.ErrNotFound)

	// Otherwise the item is as it was, with its wish back.
	item := addMovie(t, svc, "Gladiator")
	wish := catalog.WantInput{HouseholdID: h.ID, Format: "Blu-ray", Note: "Steelbook"}
	_, err = svc.AddWant(t.Context(), item.ID, wish)
	assert.NoError(t, err)
	saved = saveMovie(t, svc, catalog.SaveInput{ItemID: item.ID, Copies: copies})
	assert.Equal(t, 1, len(saved.Cleared))
	assert.NoError(t, svc.Undo(t.Context(), h.ID, saved))
	view, err := svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)
	assert.Equal(t, 0, len(view.Copies))
	assert.Equal(t, 1, len(view.Wants))
	assert.Equal(t, "Steelbook", view.Wants[0].Note)
}

func TestUndoKeepsWhatOthersAdded(t *testing.T) {
	svc, h := newService(t)
	other, err := svc.CreateHousehold(t.Context(), "Cedar")
	assert.NoError(t, err)
	saved := saveMovie(t, svc, catalog.SaveInput{Copies: []catalog.CopyInput{{HouseholdID: h.ID, Format: "DVD"}}})

	// Another household can't undo it.
	assert.NoError(t, svc.Undo(t.Context(), other.ID, saved))
	view, err := svc.GetItem(t.Context(), saved.Item.ID)
	assert.NoError(t, err)
	assert.Equal(t, 1, len(view.Copies))

	_, err = svc.AddWant(t.Context(), saved.Item.ID, catalog.WantInput{HouseholdID: other.ID})
	assert.NoError(t, err)
	// A copy deleted in the meantime is no trouble.
	assert.NoError(t, svc.DeleteCopy(t.Context(), saved.Copies[0].ID, h.ID))
	assert.NoError(t, svc.Undo(t.Context(), h.ID, saved))
	view, err = svc.GetItem(t.Context(), saved.Item.ID)
	assert.NoError(t, err)
	assert.Equal(t, 0, len(view.Copies))
	assert.Equal(t, 1, len(view.Wants))
}

func TestUndoLeavesEarlierWish(t *testing.T) {
	svc, h := newService(t)
	wants := []catalog.WantInput{{HouseholdID: h.ID, Format: "DVD"}}
	first := saveMovie(t, svc, catalog.SaveInput{Wants: wants})
	again := saveMovie(t, svc, catalog.SaveInput{ItemID: first.Item.ID, Wants: wants})
	assert.NoError(t, svc.Undo(t.Context(), h.ID, again))
	assert.Equal(t, []string{"DVD"}, wishes(t, svc, first.Item.ID, h.ID))
}

func TestStartFormat(t *testing.T) {
	database := storetest.Open(t)
	svc := catalog.NewService(database, catalog.NewRegistry(movie.New(), music.New()))
	h, err := svc.CreateHousehold(t.Context(), "Kaleb")
	assert.NoError(t, err)
	other, err := svc.CreateHousehold(t.Context(), "Cedar")
	assert.NoError(t, err)
	check := func(want string, from catalog.FormatSource, itemID int64) {
		t.Helper()
		format, source, err := svc.StartFormat(t.Context(), h.ID, "movie", itemID)
		assert.NoError(t, err)
		assert.Equal(t, want, format)
		assert.Equal(t, from, source)
	}
	check("", catalog.FormatUnset, 0)

	saved := saveMovie(t, svc, catalog.SaveInput{Copies: []catalog.CopyInput{{HouseholdID: h.ID, Format: "DVD"}}})
	_, err = database.ExecContext(t.Context(), "UPDATE copies SET created_at = '2026-01-01 00:00:00'")
	assert.NoError(t, err)
	saveMovie(t, svc, catalog.SaveInput{Copies: []catalog.CopyInput{{HouseholdID: other.ID, Format: "VHS"}}})
	_, err = svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "music", Title: "Romanza"},
		[]catalog.CopyInput{{HouseholdID: h.ID, Format: "CD"}}, nil)
	assert.NoError(t, err)
	check("DVD", catalog.FormatLastUsed, 0)

	_, err = svc.AddWant(t.Context(), saved.Item.ID, catalog.WantInput{HouseholdID: h.ID, Format: "4K"})
	assert.NoError(t, err)
	check("4K", catalog.FormatLastUsed, 0)
	_, err = database.ExecContext(t.Context(), "UPDATE wants SET created_at = '2025-01-01 00:00:00'")
	assert.NoError(t, err)
	check("DVD", catalog.FormatLastUsed, 0)
	check("4K", catalog.FormatWished, saved.Item.ID)
}

func TestItemsByExternalIDs(t *testing.T) {
	svc, h := newService(t)
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{
		Kind: "movie", Title: "The Matrix", External: &catalog.ExternalRef{Provider: "tmdb", ID: "movie/603"},
	}, []catalog.CopyInput{{HouseholdID: h.ID, Format: "DVD"}}, nil)
	assert.NoError(t, err)
	got, err := svc.ItemsByExternalIDs(t.Context(), "tmdb", []string{"movie/603", "movie/1"})
	assert.NoError(t, err)
	assert.Equal(t, 1, len(got))
	assert.Equal(t, item.ID, got["movie/603"].Item.ID)
	assert.Equal(t, 1, len(got["movie/603"].Copies))
}

func TestStartFormatSameShow(t *testing.T) {
	svc, h := newService(t)
	other, err := svc.CreateHousehold(t.Context(), "Cedar")
	assert.NoError(t, err)
	show, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "tv", Title: "Columbo"},
		[]catalog.CopyInput{
			{HouseholdID: h.ID, Format: "VHS", Details: season("1")},
			{HouseholdID: h.ID, Format: "DVD", Details: season("2")},
			{HouseholdID: h.ID, Details: season("3")}, // names no format
			{HouseholdID: other.ID, Format: "4K", Details: season("4")},
		}, nil)
	assert.NoError(t, err)
	_, err = svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "tv", Title: "House"},
		[]catalog.CopyInput{{HouseholdID: h.ID, Format: "Digital", Details: season("1")}}, nil)
	assert.NoError(t, err)

	check := func(want string, from catalog.FormatSource) {
		t.Helper()
		format, source, err := svc.StartFormat(t.Context(), h.ID, "tv", show.ID)
		assert.NoError(t, err)
		assert.Equal(t, want, format)
		assert.Equal(t, from, source)
	}
	check("DVD", catalog.FormatSameShow)
	_, err = svc.AddWant(t.Context(), show.ID, catalog.WantInput{HouseholdID: h.ID, Format: "Blu-ray", Details: season("5")})
	assert.NoError(t, err)
	check("Blu-ray", catalog.FormatWished)
}

func TestDeleteUnusedItem(t *testing.T) {
	svc, h := newService(t)
	item := addMovie(t, svc, "Gladiator")
	want, err := svc.AddWant(t.Context(), item.ID, catalog.WantInput{HouseholdID: h.ID})
	assert.NoError(t, err)
	assert.IsError(t, svc.DeleteUnusedItem(t.Context(), item.ID), catalog.ErrInUse)
	assert.NoError(t, svc.DeleteWant(t.Context(), want.ID, h.ID))

	added, err := svc.AddCopy(t.Context(), item.ID, catalog.CopyInput{HouseholdID: h.ID})
	assert.NoError(t, err)
	assert.IsError(t, svc.DeleteUnusedItem(t.Context(), item.ID), catalog.ErrInUse)
	assert.NoError(t, svc.DeleteCopy(t.Context(), added.ID, h.ID))

	assert.NoError(t, svc.DeleteUnusedItem(t.Context(), item.ID))
	assert.IsError(t, svc.DeleteUnusedItem(t.Context(), item.ID), catalog.ErrNotFound)
	found, err := svc.Search(t.Context(), catalog.SearchQuery{Text: "gladiator"})
	assert.NoError(t, err)
	assert.Equal(t, 0, len(found))
}

func TestSetRippedRequiresHousehold(t *testing.T) {
	svc, h := newService(t)
	other, err := svc.CreateHousehold(t.Context(), "Cedar")
	assert.NoError(t, err)
	item := addMovie(t, svc, "Gladiator")
	c, err := svc.AddCopy(t.Context(), item.ID, catalog.CopyInput{HouseholdID: h.ID, Format: "DVD", Notes: "Box set"})
	assert.NoError(t, err)
	assert.IsError(t, svc.SetRipped(t.Context(), c.ID, other.ID, true), catalog.ErrNotFound)
	assert.NoError(t, svc.SetRipped(t.Context(), c.ID, h.ID, true))
	got, err := svc.GetCopy(t.Context(), c.ID)
	assert.NoError(t, err)
	c.Details = json.RawMessage(`{"ripped":true}`)
	assert.Equal(t, c, got)
}

func TestMergeHouseholdsMovesDismissedUpgrades(t *testing.T) {
	svc, h := newService(t)
	other, err := svc.CreateHousehold(t.Context(), "Cedar")
	assert.NoError(t, err)
	both, theirs := addMovie(t, svc, "Gladiator"), addMovie(t, svc, "Alien")
	assert.NoError(t, svc.DismissUpgrade(t.Context(), h.ID, both.ID, 0))
	assert.NoError(t, svc.DismissUpgrade(t.Context(), other.ID, both.ID, 0))
	assert.NoError(t, svc.DismissUpgrade(t.Context(), other.ID, theirs.ID, 2))
	assert.NoError(t, svc.MergeHouseholds(t.Context(), other.ID, h.ID))
	got, err := svc.DismissedUpgrades(t.Context(), h.ID)
	assert.NoError(t, err)
	assert.Equal(t, map[catalog.Upgrade]bool{{ItemID: both.ID}: true, {ItemID: theirs.ID, Season: 2}: true}, got)

	// Deleting the title drops them.
	assert.NoError(t, svc.DeleteItem(t.Context(), theirs.ID))
	got, err = svc.DismissedUpgrades(t.Context(), h.ID)
	assert.NoError(t, err)
	assert.Equal(t, 1, len(got))
}
