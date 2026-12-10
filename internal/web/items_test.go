package web_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
)

func TestSearchShowsSummary(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	dan, err := svc.CreateHousehold(t.Context(), "Dan")
	assert.NoError(t, err)
	_, err = svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: "007: Skyfall"},
		&catalog.CopyInput{HouseholdID: 1, Format: "Blu-ray", Details: json.RawMessage(`{"ripped":true}`)}, nil)
	assert.NoError(t, err)
	_, err = svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: "Rocky IV"},
		&catalog.CopyInput{HouseholdID: dan.ID, Format: "DVD"}, nil)
	assert.NoError(t, err)

	body := get(srv, "/?q=skyfall", "sub-kaleb").Body.String()
	assert.Contains(t, body, "007: Skyfall")
	assert.Contains(t, body, "Yours: Blu-ray · ripped")
	assert.NotContains(t, body, "Rocky IV")
	assert.Contains(t, body, "<html")

	rec := getHTMX(srv, "/?q=skyfall", "sub-kaleb")
	assert.NotContains(t, rec.Body.String(), "<html")
	assert.Contains(t, rec.Body.String(), "007: Skyfall")

	assert.Contains(t, get(srv, "/?q=rocky", "sub-kaleb").Body.String(), "Dan: DVD")
	assert.Contains(t, get(srv, fmt.Sprintf("/?household=%d", dan.ID), "sub-kaleb").Body.String(), "Rocky IV")
}

func TestSearchShowsNotOwned(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	_, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: "Beverly Hills Cop"}, nil, nil)
	assert.NoError(t, err)
	assert.Contains(t, get(srv, "/?q=beverly", "sub-kaleb").Body.String(), "Not owned")
}

func TestItemPage(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{
		Kind: "tv", Title: "Downton Abbey", Details: json.RawMessage(`{"seasons":[1,2,3,4,5,6]}`),
	}, &catalog.CopyInput{HouseholdID: 1, Format: "DVD", Details: json.RawMessage(`{"season":4,"ripped":true}`)},
		[]catalog.WantInput{{HouseholdID: 1, Details: json.RawMessage(`{"season":4}`)}})
	assert.NoError(t, err)

	rec := get(srv, fmt.Sprintf("/items/%d", item.ID), "sub-kaleb")
	assert.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, "Downton Abbey")
	assert.Contains(t, body, "DVD S4")
}

func TestItemPageNotFound(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	assert.Equal(t, http.StatusNotFound, get(srv, "/items/999", "sub-kaleb").Code)
	assert.Equal(t, http.StatusNotFound, get(srv, "/items/abc", "sub-kaleb").Code)
}

func TestSearchNothingFound(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	body := get(srv, "/?q=the+rockford+files", "sub-kaleb").Body.String()
	assert.Contains(t, body, "Nothing matches.")
	assert.Contains(t, body, `href="/items/new?title=the+rockford+files&amp;to=collection"`)
	assert.Contains(t, body, `href="/items/new?title=the+rockford+files&amp;to=wishlist"`)
	assert.Contains(t, body, ">Add to collection<")
	assert.Contains(t, body, ">Add to wishlist<")
}

func TestSearchFilterNothingHere(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	body := get(srv, "/?kind=music", "sub-kaleb").Body.String()
	assert.Contains(t, body, "Nothing here.")
	assert.NotContains(t, body, "Add to wishlist")
}

func TestSearchShowsByline(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	year := int64(1997)
	_, err := svc.CreateItem(t.Context(), catalog.ItemInput{
		Kind: "music", Title: "Romanza", Year: &year, Details: json.RawMessage(`{"artist":"Andrea Bocelli"}`),
	}, nil, nil)
	assert.NoError(t, err)
	assert.Contains(t, get(srv, "/", "sub-kaleb").Body.String(), "1997 · Music · Andrea Bocelli")
}

func TestSearchCount(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	for _, title := range []string{"Rocky IV", "The Firm"} {
		_, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: title}, nil, nil)
		assert.NoError(t, err)
	}
	assert.Contains(t, get(srv, "/", "sub-kaleb").Body.String(), "2 items")
	assert.Contains(t, get(srv, "/?q=rocky", "sub-kaleb").Body.String(), "1 item<")
}
