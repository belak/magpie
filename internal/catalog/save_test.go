package catalog_test

import (
	"encoding/json"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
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
		t.Run(tt.copy, func(t *testing.T) {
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
