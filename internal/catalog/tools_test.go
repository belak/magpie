package catalog_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
)

// tools is a service acting as Alex, a member of every collection but
// "Theirs", which has a movie with copies that would be in every tool.
type tools struct {
	operator, alex *catalog.Service
	cols           map[string]catalog.Collection
	theirs         catalog.Item
}

func newTools(t *testing.T) tools {
	t.Helper()
	svc, cols := newService(t)
	var mine []catalog.Collection
	for _, c := range cols {
		mine = append(mine, c)
	}
	theirs, err := svc.CreateItem(t.Context(), catalog.ItemInput{
		CollectionID: addCollection(t, svc, "Theirs", "movie").ID, Title: "Theirs",
	}, []catalog.CopyInput{{Format: "DVD"}, {Format: "DVD"}}, nil)
	assert.NoError(t, err)
	return tools{operator: svc, alex: svc.For(addUser(t, svc, "alex", mine...).ID), cols: cols, theirs: theirs}
}

// item adds an item with a copy for each of "DVD" or, in a show, "DVD 2".
func (f tools) item(t *testing.T, kind, title string, copies ...string) catalog.ItemView {
	t.Helper()
	in := catalog.ItemInput{CollectionID: f.cols[kind].ID, Title: title}
	if kind == "tv" {
		in.Details = json.RawMessage(`{"seasons":[1,2,3]}`)
	}
	var cs []catalog.CopyInput
	for _, c := range copies {
		format, n, seasonal := strings.Cut(c, " ")
		ci := catalog.CopyInput{Format: format}
		if seasonal {
			ci.Details = season(n)
		}
		cs = append(cs, ci)
	}
	item, err := f.alex.CreateItem(t.Context(), in, cs, nil)
	assert.NoError(t, err)
	return getItem(t, f.alex, item.ID)
}

func (f tools) wish(t *testing.T, itemID int64, in catalog.WantInput) {
	t.Helper()
	_, err := f.alex.AddWant(t.Context(), itemID, in)
	assert.NoError(t, err)
}

func TestCopiesToRip(t *testing.T) {
	f := newTools(t)
	movie := f.item(t, "movie", "Alien", "DVD", "Blu-ray")
	show := f.item(t, "tv", "Columbo", "DVD 2")
	f.item(t, "other", "Lamp", "")
	ripped := movie.Copies[0]
	assert.NoError(t, f.alex.SetRipped(t.Context(), ripped.ID, true))

	ids := func(collectionID, keep int64) []int64 {
		t.Helper()
		copies, err := f.alex.CopiesToRip(t.Context(), collectionID, keep)
		assert.NoError(t, err)
		out := []int64{}
		for _, c := range copies {
			out = append(out, c.Copy.ID)
		}
		return out
	}
	blu, dvd := movie.Copies[1].ID, show.Copies[0].ID
	assert.Equal(t, []int64{blu, dvd}, ids(0, 0))
	assert.Equal(t, []int64{ripped.ID, blu, dvd}, ids(0, ripped.ID))
	assert.Equal(t, []int64{dvd}, ids(f.cols["tv"].ID, 0))
	assert.Equal(t, []int64{}, ids(f.theirs.CollectionID, 0))

	// An operator has no collections of their own, so gets everyone's.
	all, err := f.operator.CopiesToRip(t.Context(), 0, 0)
	assert.NoError(t, err)
	assert.Equal(t, 4, len(all))
}

func TestOwnedCopy(t *testing.T) {
	f := newTools(t)
	show := f.item(t, "tv", "Columbo", "DVD 1", "DVD 2")
	got, err := f.alex.OwnedCopy(t.Context(), show.Copies[1].ID)
	assert.NoError(t, err)
	assert.Equal(t, catalog.OwnedCopy{Item: show.Item, Season: 2, Copy: show.Copies[1]}, got)
	lamp := f.item(t, "other", "Lamp", "")
	for _, id := range []int64{999, lamp.Copies[0].ID} {
		_, err = f.alex.OwnedCopy(t.Context(), id)
		assert.IsError(t, err, catalog.ErrNotFound)
	}
}

func TestMissingSeasons(t *testing.T) {
	f := newTools(t)
	f.item(t, "movie", "Alien", "DVD")
	f.item(t, "tv", "None owned")
	whole := f.item(t, "tv", "Whole show wanted", "DVD 1")
	f.wish(t, whole.Item.ID, catalog.WantInput{})
	part := f.item(t, "tv", "Columbo", "DVD 1")
	f.wish(t, part.Item.ID, catalog.WantInput{Details: season("3")})

	got, err := f.alex.MissingSeasons(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, []catalog.MissingSeasons{{Item: part.Item, Seasons: []int{2}}}, got)
}

func TestDuplicates(t *testing.T) {
	f := newTools(t)
	same := f.item(t, "movie", "Alien", "DVD", "DVD")
	different := f.item(t, "movie", "Brazil", "DVD", "Blu-ray")
	show := f.item(t, "tv", "Columbo", "DVD 1", "DVD 2", "VHS 2", "DVD 2")
	f.item(t, "tv", "Dallas", "DVD 1", "DVD 2")

	got, err := f.alex.Duplicates(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, []catalog.Duplicate{
		{Item: same.Item, Copies: same.Copies, SameFormat: true},
		{Item: different.Item, Copies: different.Copies},
		{Item: show.Item, Season: 2, Copies: show.Copies[1:], SameFormat: true},
	}, got)
}

func TestUpgrades(t *testing.T) {
	f := newTools(t)
	dvd := f.item(t, "movie", "Alien", "DVD", "VHS", "DVD")
	f.item(t, "movie", "Brazil", "DVD", "Blu-ray")
	show := f.item(t, "tv", "Columbo", "DVD 1", "DVD 2", "Blu-ray 2")

	got, err := f.alex.Upgrades(t.Context())
	assert.NoError(t, err)
	assert.Equal(t, []catalog.UpgradeSuggestion{
		{Item: dvd.Item, Owned: []string{"DVD", "VHS"}, Suggested: "Blu-ray"},
		{Item: show.Item, Season: 1, Owned: []string{"DVD"}, Suggested: "Blu-ray"},
	}, got)

	one, err := f.alex.UpgradeSuggestion(t.Context(), catalog.Upgrade{ItemID: show.Item.ID, Season: 1})
	assert.NoError(t, err)
	assert.Equal(t, got[1], one)
	_, err = f.alex.UpgradeSuggestion(t.Context(), catalog.Upgrade{ItemID: show.Item.ID, Season: 2})
	assert.IsError(t, err, catalog.ErrNotSuggested)
}

func TestUpgradesWantedAndDismissed(t *testing.T) {
	f := newTools(t)
	show := f.item(t, "tv", "Columbo", "DVD 1", "DVD 2", "DVD 3")
	f.wish(t, show.Item.ID, catalog.WantInput{Details: season("1")})
	assert.NoError(t, f.alex.DismissUpgrade(t.Context(), show.Item.ID, 2))
	flags := func() (out []string) {
		t.Helper()
		got, err := f.alex.Upgrades(t.Context())
		assert.NoError(t, err)
		for _, u := range got {
			s := "open"
			if u.Wanted {
				s = "wanted"
			}
			if u.Dismissed {
				s += " dismissed"
			}
			out = append(out, s)
		}
		return out
	}
	assert.Equal(t, []string{"wanted", "open dismissed", "open"}, flags())
	f.wish(t, show.Item.ID, catalog.WantInput{}) // the whole show
	assert.Equal(t, []string{"wanted", "wanted dismissed", "wanted"}, flags())
}

func TestWishForUpgrade(t *testing.T) {
	f := newTools(t)
	show := f.item(t, "tv", "Columbo", "DVD 1", "DVD 2")
	want, err := f.alex.WishForUpgrade(t.Context(), catalog.Upgrade{ItemID: show.Item.ID, Season: 2}, "4K", "Used is fine")
	assert.NoError(t, err)
	assert.Equal(t, []catalog.Want{want}, getItem(t, f.alex, show.Item.ID).Wants)
	assert.Equal(t, `{"season":2}`, string(want.Details))
	assert.Equal(t, "4K", want.Format)
	assert.Equal(t, "Used is fine", want.Note)

	_, err = f.alex.WishForUpgrade(t.Context(), catalog.Upgrade{ItemID: show.Item.ID, Season: 1}, "CD", "")
	assert.Equal(t, "format", fieldOf(t, err))
}

func TestWishForUpgradeGone(t *testing.T) {
	for name, change := range map[string]func(t *testing.T, f tools, itemID int64) error{
		"wanted": func(t *testing.T, f tools, itemID int64) error {
			_, err := f.alex.AddWant(t.Context(), itemID, catalog.WantInput{Format: "4K"})
			return err
		},
		"upgraded": func(t *testing.T, f tools, itemID int64) error {
			_, err := f.alex.AddCopy(t.Context(), itemID, catalog.CopyInput{Format: "Blu-ray"})
			return err
		},
		"dismissed": func(t *testing.T, f tools, itemID int64) error {
			return f.alex.DismissUpgrade(t.Context(), itemID, 0)
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newTools(t)
			item := f.item(t, "movie", "Alien", "DVD").Item
			assert.NoError(t, change(t, f, item.ID))
			before := getItem(t, f.alex, item.ID)
			_, err := f.alex.WishForUpgrade(t.Context(), catalog.Upgrade{ItemID: item.ID}, "Blu-ray", "")
			assert.IsError(t, err, catalog.ErrNotSuggested)
			assert.Equal(t, before, getItem(t, f.alex, item.ID))
		})
	}
}

func TestWishForUpgradeNotMember(t *testing.T) {
	f := newTools(t)
	_, err := f.alex.WishForUpgrade(t.Context(), catalog.Upgrade{ItemID: f.theirs.ID}, "Blu-ray", "")
	assert.IsError(t, err, catalog.ErrNotFound)
	assert.Zero(t, getItem(t, f.operator, f.theirs.ID).Wants)
}
