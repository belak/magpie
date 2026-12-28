package web_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
)

func TestMissingSeasonsHasRowPerShow(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	assert.Contains(t, get(srv, "/tools", "sub-kaleb").Body.String(), `href="/missing-seasons"`)
	dan, err := svc.CreateHousehold(t.Context(), "Dan")
	assert.NoError(t, err)
	item := tvItem(t, svc, "[1,2,3,4,5,6]", season(1, 1), season(dan.ID, 2))
	for _, w := range []catalog.WantInput{
		{HouseholdID: 1, Details: json.RawMessage(`{"season":3}`)},
		{HouseholdID: dan.ID},
	} {
		_, err := svc.AddWant(t.Context(), item.ID, w)
		assert.NoError(t, err)
	}
	unowned := tvItem(t, svc, "[1,2]", season(dan.ID, 1))
	complete := tvItem(t, svc, "[1]", season(1, 1))

	body := get(srv, "/missing-seasons", "sub-kaleb").Body.String()
	assert.Contains(t, body, `<a href="/tools" aria-current="location">Tools</a>`)
	assert.Equal(t, 1, strings.Count(body, `<a class="result" href="`+itemSetup(item.ID)+`">`))
	assert.Contains(t, body, "Missing S2, S4-6")
	assert.NotContains(t, body, itemSetup(unowned.ID))
	assert.NotContains(t, body, itemSetup(complete.ID))

	_, err = svc.AddWant(t.Context(), item.ID, catalog.WantInput{HouseholdID: 1})
	assert.NoError(t, err)
	body = get(srv, "/missing-seasons", "sub-kaleb").Body.String()
	assert.Contains(t, body, "No missing seasons for your household.")
}
