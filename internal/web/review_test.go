package web_test

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
)

func TestInlineCopyEditCanDelete(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	item, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: "The Firm"},
		&catalog.CopyInput{HouseholdID: 1, Format: "DVD"}, nil)
	assert.NoError(t, err)
	view, err := svc.GetItem(t.Context(), item.ID)
	assert.NoError(t, err)

	body := getHTMX(srv, fmt.Sprintf("/copies/%d/edit", view.Copies[0].ID), "sub-kaleb").Body.String()
	assert.Contains(t, body, fmt.Sprintf(`action="/copies/%d/delete"`, view.Copies[0].ID))
}

func TestFilteredListIsNotCappedAt50(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	for i := range 55 {
		_, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: fmt.Sprintf("Movie %02d", i)},
			&catalog.CopyInput{HouseholdID: 1}, nil)
		assert.NoError(t, err)
	}
	body := get(srv, "/?household=1", "sub-kaleb").Body.String()
	assert.Contains(t, body, "Movie 54")
	assert.NotContains(t, body, "Showing the first")

	body = get(srv, "/?q=movie", "sub-kaleb").Body.String()
	assert.Contains(t, body, "Showing the first 50")
	assert.NotContains(t, body, "Movie 54")
}

func TestEmptySearchListsEverything(t *testing.T) {
	srv, svc := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	for i := range 1005 {
		_, err := svc.CreateItem(t.Context(), catalog.ItemInput{Kind: "movie", Title: fmt.Sprintf("Movie %04d", i)}, nil, nil)
		assert.NoError(t, err)
	}
	body := get(srv, "/", "sub-kaleb").Body.String()
	assert.Contains(t, body, "Movie 0000")
	assert.Contains(t, body, "Movie 1004")
	assert.NotContains(t, body, "Showing the first")
}

func TestSearchDoesNotPushHistory(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	body := get(srv, "/", "sub-kaleb").Body.String()
	assert.Contains(t, body, `hx-replace-url="true"`)
	assert.NotContains(t, body, "hx-push-url")
}

func TestHistoryRestoreGetsFullPage(t *testing.T) {
	srv, _ := newTestServerWithHousehold(t, "sub-kaleb", "Kaleb & Sereina")
	req := httptest.NewRequest("GET", "/?q=x", nil)
	req.Header.Set("HX-Request", "true")
	req.Header.Set("HX-History-Restore-Request", "true")
	rec := do(srv, req, "sub-kaleb")
	assert.True(t, strings.Contains(rec.Body.String(), "<html"))
	assert.Equal(t, "HX-Request", rec.Header().Get("Vary"))
}
