package web

import (
	"errors"

	"github.com/belak/x/slogx"

	"github.com/belak/magpie/internal/catalog"
)

const enterByHand = "Enter it by hand instead."

// lookupMessage explains a failed lookup. instead is what to do when the
// provider didn't answer. ok is false for other errors, which the caller
// should treat as a failure.
func (s *server) lookupMessage(l catalog.Lookup, kind catalog.Kind, err error, instead string) (msg string, ok bool) {
	if errors.Is(err, catalog.ErrWrongRef) {
		return "That link isn't for a " + kind.Label() + " item.", true
	}
	if errors.Is(err, catalog.ErrNotFound) {
		return l.ProviderLabel() + " has nothing for that link.", true
	}
	down, ok := errors.AsType[*catalog.ProviderError](err)
	if !ok {
		return "", false
	}
	s.cfg.Logger.Warn("lookup failed", slogx.String("provider", l.Provider()), slogx.Err(down.Err))
	return down.Provider + " didn't answer. " + instead, true
}
