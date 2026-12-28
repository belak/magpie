package natsort_test

import (
	"slices"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/belak/magpie/internal/natsort"
)

func TestCompareOrders(t *testing.T) {
	// Each list is in order, with every title before all those after it.
	for _, want := range [][]string{
		{"Volume 1: Z", "Volume 2: A", "Volume 10: A", "Volume 11"},
		{"Star Wars", "Star Wars 1", "Star Wars 3", "Star Wars 3.5", "Star Wars 4", "Star Wars 10"},
		{"9", "10 Things I Hate About You", "101 Dalmatians", "1917", "Aladdin"},
		{"Part 1 Disc 2", "Part 1 Disc 10", "Part 2 Disc 1"},
		{"99999999999999999999998", "99999999999999999999999", "100000000000000000000000"},
	} {
		for i, a := range want {
			for _, b := range want[i+1:] {
				assert.True(t, natsort.Compare(a, b) < 0, "%q should sort before %q", a, b)
				assert.True(t, natsort.Compare(b, a) > 0, "%q should sort after %q", b, a)
			}
		}
	}
}

func TestCompareEqual(t *testing.T) {
	for _, pair := range [][2]string{
		{"", ""},
		{"Star Wars 2", "star wars 02"},
		{"Agent 007", "agent 7"},
		{"Vol 0", "vol 000"},
	} {
		assert.Equal(t, 0, natsort.Compare(pair[0], pair[1]), "%q", pair)
		assert.Equal(t, 0, natsort.Compare(pair[1], pair[0]), "%q", pair)
	}
}

func TestCompareSorts(t *testing.T) {
	got := []string{"b 10", "B 9", "a", "b", "A 2", "a 1"}
	slices.SortFunc(got, natsort.Compare)
	assert.Equal(t, []string{"a", "a 1", "A 2", "b", "B 9", "b 10"}, got)
}
