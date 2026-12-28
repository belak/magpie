package disc

import (
	"encoding/json"
	"net/url"

	"github.com/a-h/templ"

	"github.com/belak/magpie/internal/catalog"
	"github.com/belak/magpie/internal/ui"
)

//go:generate templ generate

// ParseCopy reads the ripped checkbox.
func ParseCopy(form url.Values) (json.RawMessage, error) {
	return json.Marshal(CopyDetails{Ripped: form.Get("ripped") != ""})
}

func (Copies) CopyFields(_ catalog.Item, raw json.RawMessage, _ url.Values, errMsg string) templ.Component {
	var d CopyDetails
	_ = json.Unmarshal(raw, &d)
	return copyFields(d.Ripped, errMsg)
}

func (Copies) ParseCopy(_ catalog.Item, form url.Values) (json.RawMessage, error) {
	return ParseCopy(form)
}

func (Copies) WantFields(_ catalog.Item, _ json.RawMessage, _ url.Values, errMsg string) templ.Component {
	return ui.FieldError(errMsg)
}

func (Copies) ParseWants(catalog.Item, url.Values) ([]json.RawMessage, error) {
	return []json.RawMessage{json.RawMessage(`{}`)}, nil
}

// NoDetails implements the details parts of catalog.Kind and the web
// KindForm for kinds whose items carry no extra fields. Embed it in a kind.
type NoDetails struct{}

func (NoDetails) ValidateDetails(raw json.RawMessage) (json.RawMessage, error) {
	return ValidateEmpty(raw)
}

func (NoDetails) SearchText(json.RawMessage) []string { return nil }

func (NoDetails) Byline(json.RawMessage) string { return "" }

func (NoDetails) DetailsFields(_ json.RawMessage, _ url.Values, errMsg string) templ.Component {
	return ui.FieldError(errMsg)
}

func (NoDetails) ParseDetails(url.Values) (json.RawMessage, error) {
	return json.RawMessage(`{}`), nil
}
