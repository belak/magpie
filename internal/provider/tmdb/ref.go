package tmdb

import (
	"net/url"
	"strconv"
	"strings"
)

// ParseRef reads a TMDB link (themoviedb.org/tv/1399-game-of-thrones) or a
// "tmdb:1399" reference. kind is "movie", "tv", or "" for the prefix form.
// Bare numbers aren't refs: plenty of titles are numbers.
func ParseRef(s string) (kind string, id int, ok bool) {
	s = strings.TrimSpace(s)
	if rest, found := strings.CutPrefix(s, "tmdb:"); found {
		id, err := strconv.Atoi(rest)
		return "", id, err == nil && id > 0
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || strings.TrimPrefix(u.Hostname(), "www.") != "themoviedb.org" {
		return "", 0, false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 || (parts[0] != "movie" && parts[0] != "tv") {
		return "", 0, false
	}
	digits, _, _ := strings.Cut(parts[1], "-")
	id, err = strconv.Atoi(digits)
	if err != nil || id <= 0 {
		return "", 0, false
	}
	return parts[0], id, true
}
