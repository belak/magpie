package web

import (
	"errors"
	"strconv"
	"strings"

	"github.com/belak/magpie/internal/catalog"
)

// formErrors maps a form field to its validation message.
type formErrors map[string]string

// formErrorsFor turns a validation error into per-field messages. ok is
// false for other errors, which the caller should treat as a failure.
func formErrorsFor(err error) (errs formErrors, ok bool) {
	var verr *catalog.ValidationError
	if !errors.As(err, &verr) {
		return nil, false
	}
	return formErrors{verr.Field: verr.Message}, true
}

// add records a parse error under its field, keeping the first message
// for each field.
func (e formErrors) add(err error) {
	if err == nil {
		return
	}
	field, msg := "", err.Error()
	var verr *catalog.ValidationError
	if errors.As(err, &verr) {
		field, msg = verr.Field, verr.Message
	}
	if _, ok := e[field]; !ok {
		e[field] = msg
	}
}

// errorMessage is err's text for the person, without a validation error's
// field name.
func errorMessage(err error) string {
	var verr *catalog.ValidationError
	if errors.As(err, &verr) {
		return verr.Message
	}
	return err.Error()
}

// otherThan returns messages for fields the form doesn't show, so they can
// go at the top of the form.
func (e formErrors) otherThan(fields ...string) string {
	var msgs []string
	for field, msg := range e {
		known := false
		for _, f := range fields {
			known = known || f == field
		}
		if !known {
			msgs = append(msgs, msg)
		}
	}
	return strings.Join(msgs, " ")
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
