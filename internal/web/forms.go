package web

import (
	"errors"
	"strconv"
	"strings"

	"github.com/belak/magpie/internal/catalog"
)

var fieldLabels = map[string]string{
	"title":     "Title",
	"year":      "Year",
	"kind":      "Kind",
	"format":    "Format",
	"household": "Owner",
	"details":   "Details",
	"name":      "Name",
}

// errorMessage turns a validation error into text for the top of a form.
// It returns "" for other errors, which the caller should treat as a
// failure.
func errorMessage(err error) string {
	var verr *catalog.ValidationError
	if !errors.As(err, &verr) {
		return ""
	}
	if label, ok := fieldLabels[verr.Field]; ok {
		return label + ": " + verr.Message
	}
	return verr.Message
}

// parseYear reads an optional year field.
func parseYear(raw string) (*int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	year, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return nil, &catalog.ValidationError{Field: "year", Message: "use a four-digit year"}
	}
	return &year, nil
}

func parseID(raw string) int64 {
	id, _ := strconv.ParseInt(raw, 10, 64)
	return id
}
