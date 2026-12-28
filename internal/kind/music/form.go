package music

import (
	"encoding/json"
	"net/url"
	"strings"

	"github.com/a-h/templ"
)

//go:generate templ generate

func (*Kind) DetailsFields(raw json.RawMessage, submitted url.Values, errMsg string) templ.Component {
	if submitted != nil {
		return detailsFields(submitted.Get("artist"), errMsg)
	}
	var d Details
	_ = json.Unmarshal(raw, &d)
	return detailsFields(d.Artist, errMsg)
}

func (*Kind) ParseDetails(form url.Values) (json.RawMessage, error) {
	return json.Marshal(Details{Artist: strings.TrimSpace(form.Get("artist"))})
}
