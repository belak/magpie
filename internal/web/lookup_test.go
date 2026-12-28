package web_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/tv"
	"github.com/belak/magpie/internal/provider/tmdb"
)

type fakeTMDB struct{ err error }

var rockford = tmdb.TV{ID: 2390, Name: "The Rockford Files", FirstAirDate: "1974-09-13", NumberOfSeasons: 6}

// columbo has no year or season count, as a sparse TMDB entry might not.
var columbo = tmdb.TV{ID: 1955, Name: "Columbo"}

var amazingRace = tmdb.TV{ID: 38, Name: "The Amazing Race", FirstAirDate: "2001-09-05", NumberOfSeasons: 38}

func (f fakeTMDB) SearchTV(context.Context, string) ([]tmdb.TV, error) {
	return []tmdb.TV{rockford}, f.err
}
func (f fakeTMDB) TV(_ context.Context, id int) (tmdb.TV, error) {
	if f.err != nil {
		return tmdb.TV{}, f.err
	}
	for _, show := range []tmdb.TV{rockford, columbo, amazingRace} {
		if show.ID == id {
			return show, nil
		}
	}
	return tmdb.TV{}, tmdb.ErrNotFound
}

func lookupServer(t *testing.T, client fakeTMDB) (http.Handler, *catalog.Service) {
	t.Helper()
	srv, svc := newTestServerWithLookups(t, map[string]catalog.Lookup{"tv": tv.NewLookup(client)})
	h, err := svc.CreateHousehold(t.Context(), "Kaleb & Sereina")
	assert.NoError(t, err)
	u, err := svc.EnsureUser(t.Context(), "sub-kaleb", "", "")
	assert.NoError(t, err)
	assert.NoError(t, svc.SetUserHousehold(t.Context(), u.ID, h.ID))
	return srv, svc
}

func TestLookupPastedLink(t *testing.T) {
	srv, _ := lookupServer(t, fakeTMDB{})
	body := get(srv, "/items/new?kind=tv&lookup="+url.QueryEscape("https://www.themoviedb.org/tv/2390-the-rockford-files"), "sub-kaleb").Body.String()
	assert.Contains(t, body, "pick=tmdb%3Atv%2F2390")

	body = get(srv, "/items/new?kind=tv&lookup="+url.QueryEscape("https://www.themoviedb.org/movie/603"), "sub-kaleb").Body.String()
	assert.Contains(t, body, "That link isn&#39;t for a TV item.")
	body = get(srv, "/items/new?kind=tv&lookup=tmdb:1", "sub-kaleb").Body.String()
	assert.Contains(t, body, "TMDB has nothing for that link.")
}

func TestLookupProviderError(t *testing.T) {
	srv, _ := lookupServer(t, fakeTMDB{err: errors.New("boom")})
	rec := get(srv, "/items/new?kind=tv&lookup=rockford", "sub-kaleb")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "TMDB didn&#39;t answer.")
	assert.Contains(t, rec.Body.String(), "Enter by hand")

	rec = get(srv, pickRockford, "sub-kaleb")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "TMDB didn&#39;t answer.")
}

func TestLookupWrongProviderLink(t *testing.T) {
	srv, _ := lookupServer(t, fakeTMDB{})
	body := get(srv, "/items/new?kind=tv&lookup="+url.QueryEscape("https://musicbrainz.org/release-group/5c8a6b6e-1111-4c47-8f2b-0a1b2c3d4e5f"), "sub-kaleb").Body.String()
	assert.Contains(t, body, "That link isn&#39;t for a TV item.")
	assert.NotContains(t, body, "The Rockford Files")
}

func TestItemPageLinksToProvider(t *testing.T) {
	srv, svc := lookupServer(t, fakeTMDB{})
	for _, tt := range []struct {
		name string
		in   catalog.ItemInput
		want bool
	}{
		{"matched", catalog.ItemInput{
			Kind: "tv", Title: "The Rockford Files",
			External: &catalog.ExternalRef{Provider: "tmdb", ID: "tv/2390"},
		}, true},
		{"entered by hand", catalog.ItemInput{Kind: "tv", Title: "Columbo"}, false},
		{"provider not configured", catalog.ItemInput{
			Kind: "movie", Title: "The Firm",
			External: &catalog.ExternalRef{Provider: "tmdb", ID: "movie/37233"},
		}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			item, err := svc.CreateItem(t.Context(), tt.in, nil, nil)
			assert.NoError(t, err)
			body := get(srv, fmt.Sprintf("/items/%d", item.ID), "sub-kaleb").Body.String()
			assert.Contains(t, body, "<h1>"+tt.in.Title+"</h1>")
			if tt.want {
				assert.Contains(t, body, `<a class="provider" href="https://www.themoviedb.org/tv/2390"`)
			} else {
				assert.NotContains(t, body, `class="provider"`)
			}
		})
	}
}
