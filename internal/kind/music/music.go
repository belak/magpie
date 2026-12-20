// Package music is the music kind: albums, with an artist.
package music

import (
	"encoding/json"
	"strings"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/kind/disc"
)

// Details is the kind JSON of a music item.
type Details struct {
	Artist string `json:"artist"`
}

type Kind struct {
	disc.Copies
}

var _ catalog.Kind = (*Kind)(nil)

func New() *Kind { return &Kind{Copies: disc.Copies{Upgrades: disc.AudioUpgrades}} }

func (*Kind) Name() string      { return "music" }
func (*Kind) Label() string     { return "Music" }
func (*Kind) Formats() []string { return disc.AudioFormats }

func (*Kind) ValidateDetails(raw json.RawMessage) (json.RawMessage, error) {
	var d Details
	if err := catalog.DecodeStrict(raw, &d); err != nil {
		return nil, err
	}
	d.Artist = strings.TrimSpace(d.Artist)
	return json.Marshal(d)
}

// Byline is the artist.
func (*Kind) Byline(details json.RawMessage) string {
	var d Details
	_ = json.Unmarshal(details, &d)
	return d.Artist
}

func (*Kind) SearchText(details json.RawMessage) []string {
	var d Details
	if json.Unmarshal(details, &d) != nil || d.Artist == "" {
		return nil
	}
	return []string{d.Artist}
}
