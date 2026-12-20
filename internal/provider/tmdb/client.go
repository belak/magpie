// Package tmdb is a small client for The Movie Database API: searching
// movies and TV, and fetching one of each.
package tmdb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/belak/magpie/internal/provider"
)

// ErrNotFound is returned when TMDB has no record for an ID.
var ErrNotFound = errors.New("tmdb: not found")

// Client talks to TMDB with a v4 read access token, at most four
// requests a second, far under TMDB's limit.
type Client struct {
	baseURL string
	token   string
	http    *http.Client
	pacer   *provider.Pacer
}

// New returns a client for the public TMDB API.
func New(token string) *Client {
	return &Client{
		baseURL: "https://api.themoviedb.org/3",
		token:   token,
		http:    &http.Client{Timeout: 10 * time.Second},
		pacer:   &provider.Pacer{Interval: 250 * time.Millisecond},
	}
}

// WithInterval sets the minimum time between requests.
func (c *Client) WithInterval(d time.Duration) *Client {
	c.pacer = &provider.Pacer{Interval: d}
	return c
}

// WithBaseURL points the client somewhere else, for tests.
func (c *Client) WithBaseURL(u string) *Client {
	c.baseURL = u
	return c
}

// Movie is a TMDB movie.
type Movie struct {
	ID            int    `json:"id"`
	Title         string `json:"title"`
	OriginalTitle string `json:"original_title"`
	ReleaseDate   string `json:"release_date"`
}

// TV is a TMDB show. NumberOfSeasons is only set by TV, not by search.
type TV struct {
	ID              int    `json:"id"`
	Name            string `json:"name"`
	OriginalName    string `json:"original_name"`
	FirstAirDate    string `json:"first_air_date"`
	NumberOfSeasons int    `json:"number_of_seasons"`
}

type page[T any] struct {
	Results []T `json:"results"`
}

// SearchMovies searches movie titles.
func (c *Client) SearchMovies(ctx context.Context, query string) ([]Movie, error) {
	var p page[Movie]
	if err := c.get(ctx, "/search/movie", url.Values{"query": {query}}, &p); err != nil {
		return nil, err
	}
	return p.Results, nil
}

// SearchTV searches show names.
func (c *Client) SearchTV(ctx context.Context, query string) ([]TV, error) {
	var p page[TV]
	if err := c.get(ctx, "/search/tv", url.Values{"query": {query}}, &p); err != nil {
		return nil, err
	}
	return p.Results, nil
}

// Movie fetches one movie.
func (c *Client) Movie(ctx context.Context, id int) (Movie, error) {
	var m Movie
	err := c.get(ctx, "/movie/"+strconv.Itoa(id), nil, &m)
	return m, err
}

// TV fetches one show, including its season count.
func (c *Client) TV(ctx context.Context, id int) (TV, error) {
	var t TV
	err := c.get(ctx, "/tv/"+strconv.Itoa(id), nil, &t)
	return t, err
}

func (c *Client) get(ctx context.Context, path string, query url.Values, out any) error {
	u := c.baseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	if err := c.pacer.Wait(ctx); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return fmt.Errorf("tmdb: build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("tmdb: %s: %w", path, err)
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusNotFound:
		return ErrNotFound
	case resp.StatusCode == http.StatusTooManyRequests:
		return provider.RateLimited("tmdb", resp.Header, time.Now())
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("tmdb: %s: %s", path, resp.Status)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("tmdb: decode %s: %w", path, err)
	}
	return nil
}
