package catalog_test

import (
	"fmt"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
)

func browse(t *testing.T, svc *catalog.Service, q catalog.SearchQuery) catalog.Results {
	t.Helper()
	res, err := svc.Browse(t.Context(), q)
	assert.NoError(t, err)
	return res
}

func viewTitles(views []catalog.ItemView) []string {
	out := []string{}
	for _, v := range views {
		out = append(out, v.Item.Title)
	}
	return out
}

// addMovies adds n titles that all match "movie".
func addMovies(t *testing.T, svc *catalog.Service, n int) {
	t.Helper()
	for i := range n {
		addMovie(t, svc, fmt.Sprintf("Movie %d", i+1))
	}
}

func TestBrowseOrder(t *testing.T) {
	svc, _ := newService(t)
	for _, title := range []string{"Alien 10", "The Alien Nation", "Aliens", "Alien 3", "Alien"} {
		addMovie(t, svc, title)
	}
	assert.Equal(t, []string{"Alien", "Alien 3", "Alien 10", "The Alien Nation", "Aliens"},
		viewTitles(browse(t, svc, catalog.SearchQuery{Text: " alien "}).Items))
}

func TestBrowsePages(t *testing.T) {
	svc, _ := newService(t)
	addMovies(t, svc, 60)
	res := browse(t, svc, catalog.SearchQuery{})
	assert.Equal(t, catalog.PageSize, len(res.Items))
	assert.Equal(t, 60, res.Total)
	assert.True(t, res.More)
	assert.Equal(t, "Movie 50", res.Items[49].Item.Title)

	res = browse(t, svc, catalog.SearchQuery{Limit: 100})
	assert.Equal(t, 60, len(res.Items))
	assert.Equal(t, 60, res.Total)
	assert.False(t, res.More)

	res = browse(t, svc, catalog.SearchQuery{Text: "movie"})
	assert.Equal(t, catalog.PageSize, len(res.Items))
	assert.True(t, res.More)
}

func TestBrowseHidden(t *testing.T) {
	svc, _ := newService(t)
	addMovies(t, svc, 3)
	owned := addMovie(t, svc, "Movie Night")
	_, err := svc.AddCopy(t.Context(), owned.ID, catalog.CopyInput{})
	assert.NoError(t, err)
	q := catalog.SearchQuery{Text: "movie", Show: catalog.ShowOwned}
	res := browse(t, svc, q)
	assert.Equal(t, []string{"Movie Night"}, viewTitles(res.Items))
	assert.Equal(t, []string{"Movie 1", "Movie 2", "Movie 3"}, viewTitles(res.Hidden))
	assert.False(t, res.MoreHidden)

	addMovies(t, svc, 9)
	res = browse(t, svc, q)
	assert.Equal(t, 10, len(res.Hidden))
	assert.True(t, res.MoreHidden)
}

func TestBrowseNothingHidden(t *testing.T) {
	a := newAccess(t)
	alex := a.svc.For(a.alex.ID)
	for name, q := range map[string]catalog.SearchQuery{
		"text without filters": {Text: "gladiator"},
		"filters without text": {Show: catalog.ShowUnowned, Mine: true},
		"nothing left out":     {Text: "gladiator", Mine: true, CollectionID: a.movies.ID, Show: catalog.ShowOwned},
	} {
		res := browse(t, alex, q)
		assert.Equal(t, 1, len(res.Items), name)
		assert.Zero(t, res.Hidden, name)
	}
}
