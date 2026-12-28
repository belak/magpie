package web

import (
	"encoding/json"
	"net/url"

	"github.com/a-h/templ"

	"github.com/belak/magpie/internal/catalog"
)

// KindForm renders and parses a kind's form fields. Kind packages
// implement it without importing web. Parse errors are
// *catalog.ValidationError; errMsg is shown beside the kind's fields.
// CopyFields and WantFields render their children, the format field, after
// the season and before anything else.
type KindForm interface {
	DetailsFields(details json.RawMessage, submitted url.Values, errMsg string) templ.Component
	ParseDetails(form url.Values) (json.RawMessage, error)
	CopyFields(item catalog.Item, details json.RawMessage, invalid url.Values, errMsg string) templ.Component
	ParseCopy(item catalog.Item, form url.Values) (json.RawMessage, error)
	WantFields(item catalog.Item, details json.RawMessage, invalid url.Values, errMsg string) templ.Component
	ParseWants(item catalog.Item, form url.Values) ([]json.RawMessage, error)
}
