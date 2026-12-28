package web_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
)

// noFormats checks that a page doesn't mention formats or ripping.
func noFormats(t *testing.T, body string) {
	t.Helper()
	for _, text := range []string{"ormat", "ipped", "—"} {
		assert.NotContains(t, body, text)
	}
}

func TestOtherHasNoFormat(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, kaleb, "Kaleb & Sereina")
	const setup = "/items/new/setup?kind=other&title=Projector"
	noFormats(t, get(srv, setup, kaleb).Body.String())

	next, _ := save(t, srv, setup, "wish", nil)
	body := get(srv, next, kaleb).Body.String()
	assert.Contains(t, body, "<strong>Projector</strong>.")
	assert.Contains(t, body, "On your wishlist")
	assert.NotContains(t, body, "any format")

	noFormats(t, get(srv, "/items/1", kaleb).Body.String())
	noFormats(t, getHTMX(srv, "/items/1/copies/new", kaleb).Body.String())
	noFormats(t, getHTMX(srv, "/items/1/wishlist/new", kaleb).Body.String())
	noFormats(t, get(srv, "/wishlist", kaleb).Body.String())

	next, _ = save(t, srv, itemSetup(1), "copy", url.Values{"note": {"In the attic"}})
	body = get(srv, next, kaleb).Body.String()
	assert.Contains(t, body, "Took it off your wishlist.")
	assert.Contains(t, body, "Yours: 1 copy<")

	body = get(srv, "/items/1", kaleb).Body.String()
	noFormats(t, body)
	assert.Contains(t, body, "<th>Note</th>")
	assert.Contains(t, body, "<td>In the attic</td>")
	copies := onlyItem(t, svc).Copies
	assert.Equal(t, 1, len(copies))
	assert.Contains(t, get(srv, "/copies/"+itoa(copies[0].ID)+"/delete", kaleb).Body.String(), "<li>In the attic (yours)</li>")
}

func TestOtherIsNotRipped(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, kaleb, "Kaleb & Sereina")
	_, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "other", Title: "Projector"},
		[]catalog.CopyInput{{HouseholdID: 1}, {HouseholdID: 1}}, nil)
	assert.NoError(t, err)

	body := get(srv, "/rip-needed", kaleb).Body.String()
	assert.NotContains(t, body, "Projector")
	assert.NotContains(t, body, "kind=other")
	assert.Contains(t, get(srv, "/rip-needed?kind=other", kaleb).Body.String(), `<span aria-current="true">All</span>`)
	path := "/rip-needed/" + itoa(onlyItem(t, svc).Copies[0].ID)
	assert.Equal(t, http.StatusNotFound, get(srv, path, kaleb).Code)
	assert.Equal(t, http.StatusNotFound, postForm(srv, path+"/ripped", kaleb, url.Values{"ripped": {"on"}}).Code)
	assert.Contains(t, get(srv, "/duplicates", kaleb).Body.String(), "Projector")
}
