package musicbrainz

import (
	"net/url"
	"regexp"
	"strings"
)

var mbid = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// ParseRef reads a MusicBrainz link (musicbrainz.org/release-group/<id> or
// /release/<id>) or a bare or "musicbrainz:"-prefixed ID, taken to be a
// release group. entity is
// "release-group" or "release"; id is lowercased.
func ParseRef(s string) (entity, id string, ok bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "musicbrainz:")
	if mbid.MatchString(s) {
		return "release-group", s, true
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || strings.TrimPrefix(u.Hostname(), "www.") != "musicbrainz.org" {
		return "", "", false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 2 || (parts[0] != "release-group" && parts[0] != "release") || !mbid.MatchString(parts[1]) {
		return "", "", false
	}
	return parts[0], parts[1], true
}
