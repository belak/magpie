// Package musicbrainz is a small client for the MusicBrainz web service:
// searching release groups (albums) and fetching one.
package musicbrainz

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// ErrNotFound is returned when MusicBrainz has no record for an ID.
var ErrNotFound = errors.New("musicbrainz: not found")

// Client talks to MusicBrainz, identifying itself with userAgent and
// waiting interval between requests, as MusicBrainz asks of clients.
type Client struct {
	baseURL   string
	userAgent string
	http      *http.Client

	mu       sync.Mutex
	interval time.Duration
	last     time.Time
}

// New returns a client for the public MusicBrainz API.
func New(userAgent string) *Client {
	return &Client{
		baseURL:   "https://musicbrainz.org/ws/2",
		userAgent: userAgent,
		http:      &http.Client{Timeout: 10 * time.Second},
		interval:  time.Second,
	}
}

// WithBaseURL points the client somewhere else, for tests.
func (c *Client) WithBaseURL(u string) *Client {
	c.baseURL = u
	return c
}

// WithInterval sets the minimum time between requests.
func (c *Client) WithInterval(d time.Duration) *Client {
	c.interval = d
	return c
}

// ReleaseGroup is an album: every pressing of it shares one release group.
type ReleaseGroup struct {
	ID               string
	Title            string
	FirstReleaseDate string
	PrimaryType      string
	Artist           string // credited names joined with their join phrases
}

type rawGroup struct {
	ID               string `json:"id"`
	Title            string `json:"title"`
	FirstReleaseDate string `json:"first-release-date"`
	PrimaryType      string `json:"primary-type"`
	ArtistCredit     []struct {
		Name       string `json:"name"`
		JoinPhrase string `json:"joinphrase"`
	} `json:"artist-credit"`
}

func (g rawGroup) group() ReleaseGroup {
	var artist strings.Builder
	for _, credit := range g.ArtistCredit {
		artist.WriteString(credit.Name + credit.JoinPhrase)
	}
	return ReleaseGroup{
		ID: g.ID, Title: g.Title, FirstReleaseDate: g.FirstReleaseDate,
		PrimaryType: g.PrimaryType, Artist: artist.String(),
	}
}

// SearchReleaseGroups searches album titles. The text is escaped, so it's
// matched as words rather than Lucene syntax.
func (c *Client) SearchReleaseGroups(ctx context.Context, query string) ([]ReleaseGroup, error) {
	var out struct {
		Groups []rawGroup `json:"release-groups"`
	}
	q := url.Values{"query": {EscapeQuery(query)}, "limit": {"8"}}
	if err := c.get(ctx, "/release-group", q, &out); err != nil {
		return nil, err
	}
	groups := make([]ReleaseGroup, len(out.Groups))
	for i, g := range out.Groups {
		groups[i] = g.group()
	}
	return groups, nil
}

// ReleaseGroup fetches one album.
func (c *Client) ReleaseGroup(ctx context.Context, id string) (ReleaseGroup, error) {
	var g rawGroup
	err := c.get(ctx, "/release-group/"+url.PathEscape(id), url.Values{"inc": {"artists"}}, &g)
	return g.group(), err
}

// ReleaseGroupOfRelease fetches the album a specific pressing belongs to.
func (c *Client) ReleaseGroupOfRelease(ctx context.Context, releaseID string) (ReleaseGroup, error) {
	var out struct {
		Group rawGroup `json:"release-group"`
	}
	q := url.Values{"inc": {"release-groups artists"}}
	err := c.get(ctx, "/release/"+url.PathEscape(releaseID), q, &out)
	return out.Group.group(), err
}

// luceneSpecial is every character with meaning in a MusicBrainz search.
const luceneSpecial = `+-&|!(){}[]^"~*?:\/`

// EscapeQuery backslash-escapes Lucene syntax in search text, and
// lowercases the words AND, OR, and NOT, which Lucene reads as operators.
func EscapeQuery(s string) string {
	var b strings.Builder
	for _, r := range s {
		if strings.ContainsRune(luceneSpecial, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	words := strings.Split(b.String(), " ")
	for i, w := range words {
		if w == "AND" || w == "OR" || w == "NOT" {
			words[i] = strings.ToLower(w)
		}
	}
	return strings.Join(words, " ")
}

// wait blocks until interval has passed since the last request.
func (c *Client) wait(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if delay := time.Until(c.last.Add(c.interval)); delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}
	c.last = time.Now()
	return nil
}

func (c *Client) get(ctx context.Context, path string, query url.Values, out any) error {
	if err := c.wait(ctx); err != nil {
		return err
	}
	query.Set("fmt", "json")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path+"?"+query.Encode(), nil)
	if err != nil {
		return fmt.Errorf("musicbrainz: build request: %w", err)
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("musicbrainz: %s: %w", path, err)
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusNotFound:
		return ErrNotFound
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("musicbrainz: %s: %s", path, resp.Status)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("musicbrainz: decode %s: %w", path, err)
	}
	return nil
}
