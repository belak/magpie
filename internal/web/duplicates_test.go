package web_test

import (
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
)

func TestDuplicatesSplitsByFormat(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	assert.Contains(t, get(srv, "/tools", "sub-kaleb").Body.String(), `href="/duplicates"><strong>Duplicate copies</strong>`)
	dan, err := svc.CreateHousehold(t.Context(), "Dan")
	assert.NoError(t, err)
	movie := func(title string, copies ...catalog.CopyInput) {
		t.Helper()
		_, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: title}, copies, nil)
		assert.NoError(t, err)
	}
	dvd := catalog.CopyInput{HouseholdID: 1, Format: "DVD"}
	bluray := catalog.CopyInput{HouseholdID: 1, Format: "Blu-ray"}
	movie("Rocky", dvd, bluray, dvd)
	movie("Tron", catalog.CopyInput{HouseholdID: 1}, catalog.CopyInput{HouseholdID: 1})
	movie("Alien", dvd, bluray)
	movie("Heat", dvd, catalog.CopyInput{HouseholdID: dan.ID, Format: "DVD"})
	tvItem(t, svc, "[1,2]", season(1, 1), season(1, 2), season(1, 2))

	body := get(srv, "/duplicates", "sub-kaleb").Body.String()
	assert.Contains(t, body, `<a href="/tools" aria-current="location">Tools</a>`)
	assert.Contains(t, body, "<h1>Duplicate copies</h1>")
	same, different, ok := strings.Cut(body, "Different formats")
	assert.True(t, ok)
	assert.Contains(t, same, "2 × DVD, Blu-ray")
	assert.Contains(t, same, "2 × no format")
	assert.Contains(t, same, "Season 2 · 2 × Blu-ray")
	assert.NotContains(t, body, "Season 1")
	assert.Contains(t, different, "Alien")
	assert.Contains(t, different, "DVD, Blu-ray")
	assert.NotContains(t, different, "Rocky")
	assert.NotContains(t, body, "Heat")
}

func TestDuplicatesEmpty(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	body := get(srv, "/duplicates", "sub-kaleb").Body.String()
	assert.Contains(t, body, "No duplicates in the same format.")
	assert.Contains(t, body, "No duplicates in different formats.")
}
