package other_test

import (
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/kind/other"
)

func TestOtherFormats(t *testing.T) {
	assert.Equal(t, []string{
		"Blu-ray", "4K", "DVD", "VHS", "Digital", "Other", "CD", "Vinyl", "Cassette",
	}, other.New().Formats())
}
